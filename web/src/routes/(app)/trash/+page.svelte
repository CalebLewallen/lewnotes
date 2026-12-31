<script lang="ts">
	import FileIcon from '@lucide/svelte/icons/file';
	import FileTextIcon from '@lucide/svelte/icons/file-text';
	import FolderIcon from '@lucide/svelte/icons/folder';
	import PresentationIcon from '@lucide/svelte/icons/presentation';
	import { onMount } from 'svelte';

	import { api, ApiError, type TrashItem } from '#lib/api';
	import { live } from '#lib/live.svelte.js';
	import { toast } from '#lib/toast';
	import * as Alert from '$lib/components/ui/alert/index.js';
	import { Badge } from '$lib/components/ui/badge/index.js';
	import { Button, buttonVariants } from '$lib/components/ui/button/index.js';
	import * as Dialog from '$lib/components/ui/dialog/index.js';
	import * as Empty from '$lib/components/ui/empty/index.js';
	import * as Field from '$lib/components/ui/field/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import * as Item from '$lib/components/ui/item/index.js';

	let items = $state<TrashItem[]>([]);
	let total = $state(0);
	let loading = $state(true);
	let error = $state('');
	let requestSeq = 0;
	let seenRevision = 0;

	let restoreOpen = $state(false);
	let restoreTarget = $state<TrashItem | null>(null);
	let restorePath = $state('');
	let restoreError = $state('');
	let restoreBusy = $state(false);

	let purgeOpen = $state(false);
	let purgeTarget = $state<TrashItem | null>(null);
	let purgeError = $state('');
	let purgeBusy = $state(false);

	const busy = $derived(restoreBusy || purgeBusy);

	onMount(() => {
		void load();
	});

	$effect(() => {
		const revision = live.revision;
		if (!revision || revision === seenRevision) return;
		seenRevision = revision;
		const event = live.last;
		if (!event) return;
		const relevant =
			event.type === 'resync' ||
			event.type === 'tree.changed' ||
			event.type === 'trash.changed' ||
			event.type === 'index.scan.finished' ||
			event.type.startsWith('note.') ||
			event.type.startsWith('whiteboard.') ||
			event.type.startsWith('todo.') ||
			event.type.startsWith('attachment.');
		if (!relevant) return;
		const timer = setTimeout(() => void load(), 150);
		return () => clearTimeout(timer);
	});

	async function load(): Promise<void> {
		const ticket = ++requestSeq;
		loading = true;
		error = '';
		try {
			const result = await api.listTrash(fetch);
			if (ticket !== requestSeq) return;
			items = result.items;
			total = result.total;
		} catch (e) {
			if (ticket !== requestSeq) return;
			error = e instanceof ApiError ? e.message : 'Could not load the trash.';
		} finally {
			if (ticket === requestSeq) loading = false;
		}
	}

	function titleFor(item: TrashItem): string {
		return item.original_path || item.name;
	}

	function deletedAt(value: string): string {
		const date = new Date(value);
		return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
	}

	function formatSize(bytes: number): string {
		if (bytes < 1024) return `${bytes} B`;
		if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
		return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
	}

	function fallbackRestorePath(item: TrashItem): string {
		if (item.original_path) return item.original_path;
		return item.name.replace(/^\d{8}-\d{6}-/, '');
	}

	function openRestore(item: TrashItem): void {
		restoreTarget = item;
		restorePath = fallbackRestorePath(item);
		restoreError = '';
		restoreBusy = false;
		restoreOpen = true;
	}

	async function submitRestore(event: SubmitEvent): Promise<void> {
		event.preventDefault();
		const target = restoreTarget;
		const destination = restorePath.trim();
		if (!target || restoreBusy) return;
		if (!destination) {
			restoreError = 'Enter a path inside the vault.';
			return;
		}
		restoreBusy = true;
		restoreError = '';
		try {
			const result = await api.restoreTrash(fetch, target.name, target.etag, destination);
			restoreOpen = false;
			restoreTarget = null;
			toast(`Restored to ${result.path}.`);
			await load();
		} catch (e) {
			restoreError = e instanceof ApiError ? e.message : 'Could not restore it.';
		} finally {
			restoreBusy = false;
		}
	}

	function openPurge(item: TrashItem): void {
		purgeTarget = item;
		purgeError = '';
		purgeBusy = false;
		purgeOpen = true;
	}

	async function confirmPurge(): Promise<void> {
		const target = purgeTarget;
		if (!target || purgeBusy) return;
		purgeBusy = true;
		purgeError = '';
		try {
			await api.purgeTrash(fetch, target.name, target.etag);
			purgeOpen = false;
			purgeTarget = null;
			toast(`Permanently deleted ${titleFor(target)}.`);
			await load();
		} catch (e) {
			purgeError = e instanceof ApiError ? e.message : 'Could not purge it.';
		} finally {
			purgeBusy = false;
		}
	}
</script>

<svelte:head><title>Trash · lewnotes</title></svelte:head>

<header class="mb-8 flex flex-wrap items-end justify-between gap-3">
	<div>
		<p class="text-muted-foreground text-xs tracking-[0.18em] uppercase">vault</p>
		<h1 class="mt-1 text-3xl font-semibold tracking-tight">Trash</h1>
	</div>
	<p class="text-muted-foreground text-sm">{total} item{total === 1 ? '' : 's'}</p>
</header>

<p class="text-muted-foreground mb-6 text-sm">
	Deleted notes, whiteboards, attachments, and folders stay here until you restore or purge them.
</p>

{#if error}
	<Alert.Root variant="destructive" class="mb-6">
		<Alert.Title>Trash problem</Alert.Title>
		<Alert.Description>{error}</Alert.Description>
		<div class="mt-3">
			<Button variant="outline" size="sm" onclick={load}>Try again</Button>
		</div>
	</Alert.Root>
{/if}

{#if loading && items.length === 0}
	<p class="text-muted-foreground text-sm">Loading trash…</p>
{:else if items.length === 0}
	<Empty.Root class="border-border bg-card/40 border">
		<Empty.Header>
			<Empty.Title>Trash is empty</Empty.Title>
			<Empty.Description>
				Deleted notes, whiteboards, attachments, and folders appear here so you can restore them or
				purge them permanently.
			</Empty.Description>
		</Empty.Header>
	</Empty.Root>
{:else}
	<Item.Group class="border-border gap-0 overflow-hidden rounded-lg border">
		{#each items as item (item.name)}
			<Item.Root
				variant="default"
				class="border-border rounded-none border-x-0 border-t-0 last:border-b-0"
			>
				<Item.Content>
					<div class="flex items-start gap-3">
						<div class="text-muted-foreground mt-0.5 shrink-0">
							{#if item.kind === 'folder'}
								<FolderIcon class="size-4" />
							{:else if item.kind === 'note'}
								<FileTextIcon class="size-4" />
							{:else if item.kind === 'whiteboard'}
								<PresentationIcon class="size-4" />
							{:else}
								<FileIcon class="size-4" />
							{/if}
						</div>
						<div class="min-w-0 flex-1">
							<div class="flex flex-wrap items-baseline gap-2">
								<Item.Title class="truncate">{titleFor(item)}</Item.Title>
								<Badge variant="secondary" class="text-[10px]">{item.kind}</Badge>
							</div>
							<p class="text-muted-foreground mt-1 truncate font-mono text-[11px]">
								{item.trash_path}
							</p>
							<p class="text-muted-foreground mt-1 text-[11px]">
								Deleted {deletedAt(item.deleted_at)} · {formatSize(item.size)}
							</p>
						</div>
						<div class="flex shrink-0 items-center gap-2">
							<Button
								variant="outline"
								size="sm"
								disabled={busy}
								aria-label={`Restore ${titleFor(item)}`}
								onclick={() => openRestore(item)}
							>
								Restore
							</Button>
							<Button
								variant="destructive"
								size="sm"
								disabled={busy}
								aria-label={`Purge ${titleFor(item)}`}
								onclick={() => openPurge(item)}
							>
								Purge
							</Button>
						</div>
					</div>
				</Item.Content>
			</Item.Root>
		{/each}
	</Item.Group>
{/if}

<Dialog.Root bind:open={restoreOpen}>
	<Dialog.Content class="sm:max-w-md">
		<form class="space-y-4" onsubmit={submitRestore}>
			<Dialog.Header>
				<Dialog.Title>Restore from trash?</Dialog.Title>
				<Dialog.Description>
					“{restoreTarget ? titleFor(restoreTarget) : ''}” will be moved back into the vault.
				</Dialog.Description>
			</Dialog.Header>
			<Field.Group>
				<Field.Field>
					<Field.Label for="restore-path">Restore to path</Field.Label>
					<Input
						id="restore-path"
						bind:value={restorePath}
						disabled={restoreBusy}
						placeholder="inbox/Kitchen.md"
						spellcheck="false"
						autocomplete="off"
					/>
					<Field.Description>The path must not already exist in the vault.</Field.Description>
				</Field.Field>
			</Field.Group>
			{#if restoreError}
				<p class="text-destructive text-sm" role="alert">{restoreError}</p>
			{/if}
			<Dialog.Footer>
				<Dialog.Close class={buttonVariants({ variant: 'outline' })}>Cancel</Dialog.Close>
				<Button type="submit" disabled={restoreBusy || !restorePath.trim()}>
					{restoreBusy ? 'Restoring…' : 'Restore'}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

<Dialog.Root bind:open={purgeOpen}>
	<Dialog.Content class="sm:max-w-md">
		<Dialog.Header>
			<Dialog.Title>Purge from trash?</Dialog.Title>
			<Dialog.Description>
				“{purgeTarget ? titleFor(purgeTarget) : ''}” will be permanently deleted. This cannot be undone.
			</Dialog.Description>
		</Dialog.Header>
		{#if purgeError}
			<p class="text-destructive text-sm" role="alert">{purgeError}</p>
		{/if}
		<Dialog.Footer>
			<Dialog.Close class={buttonVariants({ variant: 'outline' })}>Cancel</Dialog.Close>
			<Button variant="destructive" disabled={purgeBusy} onclick={confirmPurge}>
				{purgeBusy ? 'Purging…' : 'Purge permanently'}
			</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
