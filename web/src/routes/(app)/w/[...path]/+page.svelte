<script lang="ts">
	import { beforeNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onMount, tick, untrack } from 'svelte';

	import { api, ApiError, whiteboardHref, type Whiteboard, type WhiteboardScene } from '#lib/api';
	import { mountExcalidraw, type MountedExcalidraw } from '#lib/excalidraw';
	import { live } from '#lib/live.svelte.js';
	import { whiteboardPathForName } from '#lib/paths';
	import { toast } from '#lib/toast';
	import * as Alert from '$lib/components/ui/alert/index.js';
	import { Badge } from '$lib/components/ui/badge/index.js';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();

	const initialBoard = untrack(() => data.board);

	let path = $state(initialBoard.path);
	let etag = $state(initialBoard.etag);
	let dataPath = initialBoard.path;
	let container = $state<HTMLDivElement>();
	let ready = $state(false);
	let mounting = $state(true);
	let dirty = $state(false);
	let saving = $state(false);
	let error = $state('');
	let deleted = $state(false);
	let conflict = $state<{ server: Whiteboard; local: WhiteboardScene } | null>(null);
	let remote = $state<Whiteboard | null>(null);
	let renaming = $state(false);
	let renameDraft = $state('');
	let renameBusy = $state(false);
	let renameInput = $state<HTMLInputElement | null>(null);

	let editor: MountedExcalidraw | null = null;
	let baseline = '';
	let latestScene: WhiteboardScene = initialBoard.scene;
	let latestSerialized = '';
	let saveTimer: ReturnType<typeof setTimeout> | null = null;
	let savePromise: Promise<boolean> | null = null;
	let mountGeneration = 0;
	let seenRevision = 0;
	let destroyed = false;
	let allowLeave = false;

	const title = $derived(path.split('/').at(-1)?.replace(/\.excalidraw$/i, '') || 'Whiteboard');
	const status = $derived(
		mounting
			? 'Loading…'
			: deleted
				? 'Deleted'
				: conflict
					? 'Conflict'
					: saving
						? 'Saving…'
						: dirty
							? 'Unsaved changes'
							: 'Saved'
	);

	$effect(() => {
		const next = data.board;
		if (next.path === dataPath) return;
		dataPath = next.path;
		void applyServerBoard(next);
	});

	$effect(() => {
		const revision = live.revision;
		if (!revision || revision === seenRevision) return;
		seenRevision = revision;
		const event = live.last;
		if (!event || deleted) return;
		if (event.origin === 'web' && saving) return;
		if (event.type === 'resync') {
			void refreshFromServer();
			return;
		}
		if (event.type === 'tree.changed' && event.path === path && event.new_path) {
			if (renameBusy) return;
			void goto(whiteboardHref(event.new_path), { replaceState: true });
			return;
		}
		if (event.type === 'whiteboard.updated' && event.path === path) {
			if (event.etag && event.etag === etag) return;
			void refreshFromServer();
		}
	});

	onMount(() => {
		if (container) void mountEditor(initialBoard.scene);
		const beforeUnload = (event: BeforeUnloadEvent) => {
			if (!dirty) return;
			event.preventDefault();
			event.returnValue = '';
		};
		window.addEventListener('beforeunload', beforeUnload);
		return () => {
			destroyed = true;
			mountGeneration++;
			window.removeEventListener('beforeunload', beforeUnload);
			clearSaveTimer();
			editor?.destroy();
			editor = null;
		};
	});

	function clearSaveTimer() {
		if (saveTimer) {
			clearTimeout(saveTimer);
			saveTimer = null;
		}
	}

	function scheduleSave() {
		clearSaveTimer();
		saveTimer = setTimeout(() => {
			saveTimer = null;
			void save();
		}, 1500);
	}

	async function mountEditor(scene: WhiteboardScene) {
		if (!container) return;
		const generation = ++mountGeneration;
		clearSaveTimer();
		editor?.destroy();
		editor = null;
		ready = false;
		mounting = true;
		dirty = false;
		error = '';
		try {
			const instance = await mountExcalidraw({
				container,
				initialScene: scene,
				onChange: (nextScene, serialized) => {
					if (destroyed || generation !== mountGeneration || !ready) return;
					latestScene = nextScene;
					latestSerialized = serialized;
					const changed = serialized !== baseline;
					dirty = changed;
					if (changed) scheduleSave();
					else clearSaveTimer();
				}
			});
			if (destroyed || generation !== mountGeneration) {
				instance.destroy();
				return;
			}
			editor = instance;
			baseline = instance.serialize();
			latestSerialized = baseline;
			latestScene = instance.getScene();
			ready = true;
			mounting = false;
			dirty = false;
		} catch (e) {
			if (generation !== mountGeneration) return;
			mounting = false;
			error = e instanceof Error ? e.message : 'Could not load the whiteboard editor.';
		}
	}

	async function applyServerBoard(next: Whiteboard) {
		conflict = null;
		remote = null;
		deleted = false;
		path = next.path;
		etag = next.etag;
		await mountEditor(next.scene);
	}

	async function save(): Promise<boolean> {
		if (deleted || conflict || !ready || !editor) return false;
		if (savePromise) return savePromise;
		if (latestSerialized === baseline) {
			dirty = false;
			return true;
		}
		clearSaveTimer();
		const targetScene = latestScene;
		const targetSerialized = latestSerialized;
		const base = etag;
		saving = true;
		error = '';
		savePromise = (async () => {
			try {
				const updated = await api.updateWhiteboard(fetch, path, targetScene, base);
				etag = updated.etag;
				baseline = targetSerialized;
				remote = null;
				const stillDirty = latestSerialized !== baseline;
				dirty = stillDirty;
				if (stillDirty) scheduleSave();
				else clearSaveTimer();
				return true;
			} catch (e) {
				if (e instanceof ApiError && e.status === 412) {
					try {
						const server = await api.getWhiteboard(fetch, path);
						etag = server.etag;
						conflict = { server, local: latestScene };
					} catch (fetchError) {
						if (fetchError instanceof ApiError && fetchError.status === 404) deleted = true;
						else error = 'The whiteboard changed, but the server version could not be loaded.';
					}
				} else if (e instanceof ApiError && e.status === 404) {
					deleted = true;
				} else {
					error = e instanceof ApiError ? e.message : 'Save failed.';
				}
				return false;
			}
		})();
		try {
			return await savePromise;
		} finally {
			savePromise = null;
			saving = false;
		}
	}

	async function saveNow() {
		const ok = await save();
		if (ok && !dirty) toast('Saved.');
	}

	async function overwrite() {
		if (!conflict || saving) return;
		saving = true;
		error = '';
		const targetScene = latestScene;
		const targetSerialized = latestSerialized;
		try {
			const updated = await api.updateWhiteboard(fetch, path, targetScene, conflict.server.etag);
			etag = updated.etag;
			baseline = targetSerialized;
			conflict = null;
			remote = null;
			dirty = latestSerialized !== baseline;
			if (dirty) scheduleSave();
			toast('Overwrote the server version.');
		} catch (e) {
			if (e instanceof ApiError && e.status === 412) {
				try {
					conflict = { server: await api.getWhiteboard(fetch, path), local: latestScene };
					error = 'The whiteboard changed again. Review the new server version.';
				} catch {
					error = 'The whiteboard changed again, but the server version could not be reloaded.';
				}
			} else if (e instanceof ApiError && e.status === 404) {
				deleted = true;
			} else {
				error = e instanceof ApiError ? e.message : 'Overwrite failed.';
			}
		} finally {
			saving = false;
		}
	}

	async function reloadServer() {
		if (!conflict) return;
		if (dirty && !window.confirm('Discard your unsaved changes and load the server version?')) return;
		const server = conflict.server;
		await applyServerBoard(server);
		toast('Loaded the server version.');
	}

	function reviewRemote() {
		if (!remote) return;
		conflict = { server: remote, local: latestScene };
		remote = null;
	}

	async function reloadRemote() {
		if (!remote) return;
		if (dirty && !window.confirm('Discard your unsaved changes and load the server version?')) return;
		const server = remote;
		await applyServerBoard(server);
	}

	async function refreshFromServer() {
		try {
			const next = await api.getWhiteboard(fetch, path);
			if (next.etag === etag) return;
			if (dirty) {
				remote = next;
				return;
			}
			await applyServerBoard(next);
		} catch (e) {
			if (e instanceof ApiError && e.status === 404) deleted = true;
		}
	}

	function startRename() {
		if (deleted || conflict || renaming) return;
		renameDraft = title;
		renaming = true;
		void tick().then(() => {
			renameInput?.focus();
			renameInput?.select();
		});
	}

	function cancelRename() {
		if (renameBusy) return;
		renaming = false;
		renameDraft = '';
	}

	async function commitRename() {
		if (!renaming || renameBusy) return;
		const name = renameDraft.trim();
		if (!name) {
			renaming = false;
			renameDraft = '';
			return;
		}
		const newPath = whiteboardPathForName(name, path);
		if (newPath === path) {
			renaming = false;
			renameDraft = '';
			return;
		}
		renameBusy = true;
		error = '';
		try {
			if (dirty) {
				const ok = await save();
				if (!ok || dirty || conflict) {
					error = 'Save failed. Rename canceled.';
					return;
				}
			}
			const result = await api.moveWhiteboard(fetch, path, newPath, true);
			path = result.whiteboard.path;
			dataPath = result.whiteboard.path;
			etag = result.whiteboard.etag;
			const links = result.links_rewritten
				? ` ${result.links_rewritten} note${result.links_rewritten === 1 ? '' : 's'} had links rewritten.`
				: '';
			toast(`Renamed to ${result.whiteboard.path}.${links}`);
			await goto(whiteboardHref(result.whiteboard.path), { replaceState: true });
		} catch (e) {
			error = e instanceof ApiError ? e.message : 'Rename failed.';
		} finally {
			renameBusy = false;
			renaming = false;
			renameDraft = '';
		}
	}

	beforeNavigate((navigation) => {
		if (!dirty || allowLeave || !navigation.to) return;
		if (navigation.to.url.pathname === page.url.pathname) return;
		if (navigation.to.url.pathname === '/login' || navigation.to.url.pathname === '/setup') return;
		const target = navigation.to.url.href;
		navigation.cancel();
		void (async () => {
			const ok = await save();
			if (!ok || dirty || conflict) {
				toast('Save failed. Staying on this whiteboard.', 'error');
				return;
			}
			allowLeave = true;
			await goto(target);
		})();
	});
</script>

<svelte:head><title>{title} · lewnotes</title></svelte:head>

<article class="flex min-h-0 flex-1 flex-col">
	<div class="border-border bg-background/95 flex flex-wrap items-center justify-between gap-2 border-b px-3 py-2 text-xs backdrop-blur">
		<div class="min-w-0 flex-1">
			<div class="flex min-w-0 items-baseline gap-2">
				{#if renaming}
					<form
						class="min-w-0 flex-1"
						onsubmit={(event) => {
							event.preventDefault();
							void commitRename();
						}}
					>
						<Input
							bind:ref={renameInput}
							class="h-7 max-w-xs text-base font-semibold tracking-tight"
							aria-label="Whiteboard name"
							bind:value={renameDraft}
							disabled={renameBusy}
							onblur={() => void commitRename()}
							onkeydown={(event) => {
								if (event.key === 'Escape') {
									event.preventDefault();
									cancelRename();
								}
							}}
							spellcheck="false"
							autocomplete="off"
						/>
					</form>
				{:else}
					<h1
						class="truncate text-base font-semibold tracking-tight"
						title="Double-click to rename"
						ondblclick={startRename}>{title}</h1
					>
				{/if}
				<span class="text-muted-foreground min-w-0 truncate font-mono text-[11px]">{path}</span>
			</div>
		</div>
		<div class="flex shrink-0 items-center gap-2">
			<Badge
				variant={dirty || conflict || deleted ? 'outline' : 'secondary'}
				class="font-normal"
			>
				{status}
			</Badge>
			<Button
				variant="outline"
				size="sm"
				disabled={!dirty || saving || !!conflict || deleted || mounting}
				onclick={() => void saveNow()}>Save</Button
			>
		</div>
	</div>

	{#if deleted}
		<Alert.Root class="mx-3 mt-3 border-amber-500/40 bg-amber-50 dark:border-amber-400/40 dark:bg-amber-950/20">
			<Alert.Title class="text-amber-800 dark:text-amber-100">This whiteboard is no longer in the vault.</Alert.Title>
			<Alert.Description class="text-amber-700/90 dark:text-amber-200/80">
				It was moved or deleted elsewhere. The last loaded drawing remains below for reference.
			</Alert.Description>
			<Button href="/notes" variant="outline" size="sm" class="mt-3 w-fit">Back to notes</Button>
		</Alert.Root>
	{/if}

	{#if remote && dirty}
		<Alert.Root class="mx-3 mt-3 border-amber-500/40 bg-amber-50 dark:border-amber-400/40 dark:bg-amber-950/20" role="status">
			<Alert.Title class="text-amber-800 dark:text-amber-100">This whiteboard changed on the server.</Alert.Title>
			<Alert.Description class="text-amber-700/90 dark:text-amber-200/80">
				Your edits are still here. Review the change or reload the server version.
			</Alert.Description>
			<div class="mt-3 flex flex-wrap gap-2">
				<Button variant="outline" size="sm" onclick={reviewRemote}>Review difference</Button>
				<Button variant="outline" size="sm" onclick={() => void reloadRemote()}>
					Reload server version
				</Button>
			</div>
		</Alert.Root>
	{/if}

	{#if conflict}
		<Alert.Root class="mx-3 mt-3 border-amber-500/40 bg-amber-50 dark:border-amber-400/40 dark:bg-amber-950/20" role="alert">
			<Alert.Title class="text-amber-800 dark:text-amber-100">This whiteboard changed on the server.</Alert.Title>
			<Alert.Description class="text-amber-700/90 dark:text-amber-200/80">
				Your drawing is still here. Reload the server version to discard your edits, or overwrite it
				with yours.
			</Alert.Description>
			<div class="mt-3 flex flex-wrap gap-2">
				<Button variant="outline" size="sm" disabled={saving} onclick={() => void reloadServer()}>
					Reload server version
				</Button>
				<Button variant="outline" size="sm" disabled={saving} onclick={() => void overwrite()}>
					Overwrite with mine
				</Button>
			</div>
		</Alert.Root>
	{/if}

	{#if error}
		<Alert.Root variant="destructive" class="mx-3 mt-3">
			<Alert.Title>Whiteboard problem</Alert.Title>
			<Alert.Description>{error}</Alert.Description>
			<Button
				variant="ghost"
				size="icon-xs"
				class="absolute top-2 right-2"
				aria-label="Dismiss error"
				onclick={() => (error = '')}
			>
				×
			</Button>
		</Alert.Root>
	{/if}

	<div class="board-editor" bind:this={container}></div>

	<p class="text-muted-foreground border-border border-t px-3 py-1.5 text-[11px]">
		Autosaves 1.5 seconds after a change using If-Match. Conflicts stay here until you reload or
		overwrite; ⌘S / Ctrl-S saves now.
	</p>
</article>
