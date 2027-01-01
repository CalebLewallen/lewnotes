<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onMount } from 'svelte';

	import { api, ApiError, noteHref, type ProjectSummary } from '#lib/api';
	import { live } from '#lib/live.svelte.js';
	import { notePathInDir } from '#lib/paths';
	import { normalizeProjectKey, projectHubBody, projectKeyFromTitle } from '#lib/projects';
	import { toast } from '#lib/toast';
	import * as Alert from '$lib/components/ui/alert/index.js';
	import { Badge } from '$lib/components/ui/badge/index.js';
	import { Button, buttonVariants } from '$lib/components/ui/button/index.js';
	import * as Dialog from '$lib/components/ui/dialog/index.js';
	import * as Empty from '$lib/components/ui/empty/index.js';
	import * as Field from '$lib/components/ui/field/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import * as Item from '$lib/components/ui/item/index.js';
	import { Textarea } from '$lib/components/ui/textarea/index.js';

	let projects = $state<ProjectSummary[]>([]);
	let loading = $state(true);
	let error = $state('');
	let requestSeq = 0;
	let seenRevision = 0;

	let createOpen = $state(false);
	let title = $state('');
	let key = $state('');
	let keyEdited = $state(false);
	let folder = $state('projects');
	let brief = $state('');
	let creating = $state(false);
	let createError = $state('');

	const normalizedKey = $derived(normalizeProjectKey(key));
	const keyValid = $derived(
		Boolean(normalizedKey) && !/[\t\r\n ]/.test(normalizedKey)
	);
	const targetPath = $derived.by(() => {
		const cleanTitle = title.trim();
		if (!cleanTitle) return '';
		return notePathInDir(cleanTitle, inboxFolder(folder));
	});

	onMount(() => {
		void load();
	});

	$effect(() => {
		if (page.url.searchParams.get('new') === null) return;
		openCreate();
		void goto('/projects', { replaceState: true });
	});

	$effect(() => {
		const revision = live.revision;
		if (!revision || revision === seenRevision) return;
		seenRevision = revision;
		const event = live.last;
		if (!event) return;
		const relevant =
			event.type === 'resync' ||
			event.type === 'index.scan.finished' ||
			event.type === 'tree.changed' ||
			event.type.startsWith('note.');
		if (!relevant) return;
		const timer = setTimeout(() => void load(), 150);
		return () => clearTimeout(timer);
	});

	function inboxFolder(raw: string): string {
		const clean = raw.trim().replace(/^\/+|\/+$/g, '');
		if (!clean) return 'inbox';
		if (clean === 'inbox' || clean.startsWith('inbox/')) return clean;
		return `inbox/${clean}`;
	}

	async function load(): Promise<void> {
		const ticket = ++requestSeq;
		loading = true;
		error = '';
		try {
			const next = await api.listProjects(fetch);
			if (ticket !== requestSeq) return;
			projects = next;
		} catch (e) {
			if (ticket !== requestSeq) return;
			error = e instanceof ApiError ? e.message : 'Could not load projects.';
		} finally {
			if (ticket === requestSeq) loading = false;
		}
	}

	function openCreate(): void {
		title = '';
		key = '';
		keyEdited = false;
		folder = 'projects';
		brief = '';
		createError = '';
		creating = false;
		createOpen = true;
	}

	function onTitleInput(value: string): void {
		title = value;
		if (!keyEdited) key = projectKeyFromTitle(value);
	}

	function onKeyInput(value: string): void {
		key = value;
		keyEdited = true;
	}

	async function createProject(event: SubmitEvent): Promise<void> {
		event.preventDefault();
		if (creating) return;
		const cleanTitle = title.trim();
		const cleanKey = normalizeProjectKey(key);
		if (!cleanTitle) {
			createError = 'Enter a project name.';
			return;
		}
		if (!cleanKey || /[\t\r\n ]/.test(cleanKey)) {
			createError = 'Project key must be one token without spaces.';
			return;
		}
		if (!targetPath) {
			createError = 'Enter a valid project name.';
			return;
		}
		creating = true;
		createError = '';
		try {
			const created = await api.createNote(fetch, {
				path: targetPath,
				content: projectHubBody(cleanTitle, cleanKey, brief),
				frontmatter: { title: cleanTitle, project: cleanKey }
			});
			createOpen = false;
			toast(`Created project hub ${created.path} (+${cleanKey}).`);
			await goto(noteHref(created.path));
		} catch (e) {
			createError = e instanceof ApiError ? e.message : 'Could not create the project hub.';
		} finally {
			creating = false;
		}
	}
</script>

<svelte:head><title>Projects · lewnotes</title></svelte:head>

<header class="mb-8 flex flex-wrap items-end justify-between gap-3">
	<div>
		<p class="text-muted-foreground text-xs tracking-[0.18em] uppercase">vault</p>
		<h1 class="mt-1 text-3xl font-semibold tracking-tight">Projects</h1>
	</div>
	<div class="flex items-center gap-3">
		<p class="text-muted-foreground text-sm">
			{projects.length} project{projects.length === 1 ? '' : 's'}
		</p>
		<Button size="sm" onclick={openCreate}>New project hub</Button>
	</div>
</header>

{#if error}
	<Alert.Root variant="destructive" class="mb-6">
		<Alert.Title>Project problem</Alert.Title>
		<Alert.Description>{error}</Alert.Description>
		<div class="mt-3">
			<Button variant="outline" size="sm" onclick={() => void load()}>Try again</Button>
		</div>
	</Alert.Root>
{/if}

{#if loading && projects.length === 0}
	<p class="text-muted-foreground text-sm">Loading projects…</p>
{:else if projects.length === 0}
	<Empty.Root class="border-border bg-card/40 border">
		<Empty.Header>
			<Empty.Title>No project hubs yet</Empty.Title>
			<Empty.Description>
				Create a hub with a brief, decisions, and references. Any note with frontmatter
				<code class="font-mono text-xs">project: &lt;key&gt;</code> appears here, and todo
				<code class="font-mono text-xs">+&lt;key&gt;</code> tokens resolve to it.
			</Empty.Description>
		</Empty.Header>
		<div class="mt-2">
			<Button size="sm" onclick={openCreate}>New project hub</Button>
		</div>
	</Empty.Root>
{:else}
	<Item.Group class="border-border gap-0 overflow-hidden rounded-lg border">
		{#each projects as project (project.key + ':' + (project.id ?? project.path ?? ''))}
			<Item.Root
				variant="default"
				class="border-border rounded-none border-x-0 border-t-0 last:border-b-0"
			>
				<Item.Content>
					<div class="flex flex-wrap items-start justify-between gap-3">
						<div class="min-w-0 flex-1">
							<Item.Title>
								{#if project.path}
									<a class="underline-offset-2 hover:underline" href={noteHref(project.path)}>
										{project.title || project.path}
									</a>
								{:else}
									{project.title || project.key}
								{/if}
							</Item.Title>
							<div class="mt-1.5 flex flex-wrap items-center gap-2 text-[11px]">
								<Badge variant="secondary" class="text-[10px]">+{project.key}</Badge>
								{#if project.path}
									<span class="text-muted-foreground truncate font-mono">{project.path}</span>
								{/if}
								<span class="text-muted-foreground">
									{project.open} open · {project.done} done
								</span>
							</div>
						</div>
						<div class="flex shrink-0 items-center gap-1.5">
							{#if project.path}
								<Button href={noteHref(project.path)} variant="outline" size="sm">
									Open hub
								</Button>
							{/if}
							<Button
								href={`/todos?project=${encodeURIComponent(project.key)}`}
								variant="outline"
								size="sm"
							>
								Tasks
							</Button>
						</div>
					</div>
				</Item.Content>
			</Item.Root>
		{/each}
	</Item.Group>
{/if}

<Dialog.Root bind:open={createOpen}>
	<Dialog.Content class="sm:max-w-lg">
		<form class="space-y-5" onsubmit={createProject}>
			<Dialog.Header>
				<Dialog.Title>New project hub</Dialog.Title>
				<Dialog.Description>
					Creates a note with frontmatter <code class="font-mono text-xs">project: &lt;key&gt;</code>
					inside the inbox.
				</Dialog.Description>
			</Dialog.Header>

			<Field.Group>
				<Field.Field>
					<Field.Label for="project-hub-title">Project name</Field.Label>
					<Input
						id="project-hub-title"
						bind:value={title}
						oninput={(event) => onTitleInput(event.currentTarget.value)}
						disabled={creating}
						required
						placeholder="Kitchen Renovation"
						autocomplete="off"
					/>
				</Field.Field>

				<div class="grid gap-4 sm:grid-cols-2">
					<Field.Field>
						<Field.Label for="project-hub-key">Project key</Field.Label>
						<Input
							id="project-hub-key"
							class="font-mono text-[13px]"
							value={key}
							oninput={(event) => onKeyInput(event.currentTarget.value)}
							disabled={creating}
							required
							placeholder="kitchen-renovation"
							spellcheck="false"
							autocomplete="off"
						/>
						<Field.Description>
							{#if keyValid}Used as <code class="font-mono">+{normalizedKey}</code> in todos.{:else}
								One token, no spaces.
							{/if}
						</Field.Description>
					</Field.Field>

					<Field.Field>
						<Field.Label for="project-hub-folder">Inbox folder</Field.Label>
						<Input
							id="project-hub-folder"
							class="font-mono text-[13px]"
							bind:value={folder}
							disabled={creating}
							placeholder="projects"
							spellcheck="false"
							autocomplete="off"
						/>
						<Field.Description>
							{targetPath || 'inbox/projects/<name>.md'}
						</Field.Description>
					</Field.Field>
				</div>

				<Field.Field>
					<Field.Label for="project-hub-brief">Brief</Field.Label>
					<Textarea
						id="project-hub-brief"
						class="min-h-24 text-[13px]"
						bind:value={brief}
						disabled={creating}
						placeholder="What this project is, why it matters, and what done looks like."
					/>
					<Field.Description>
						Optional. The hub gets Decisions, References, and Tasks sections too.
					</Field.Description>
				</Field.Field>
			</Field.Group>

			{#if createError}
				<p class="text-destructive text-sm" role="alert">{createError}</p>
			{/if}

			<Dialog.Footer>
				<Dialog.Close class={buttonVariants({ variant: 'outline' })}>Cancel</Dialog.Close>
				<Button type="submit" disabled={creating || !title.trim() || !keyValid}>
					{creating ? 'Creating…' : 'Create project hub'}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
