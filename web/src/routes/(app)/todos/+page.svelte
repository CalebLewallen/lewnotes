<script lang="ts">
	import { page } from '$app/state';
	import { onMount, tick } from 'svelte';

	import { api, ApiError, noteHref, type TodoCount, type TodoItem } from '#lib/api';
	import { live } from '#lib/live.svelte.js';
	import {
		buildTodoPatch,
		composeTodoLine,
		isTodoOverdue,
		TODO_PRIORITIES,
		TODO_STATUS_OPTIONS,
		todoDraftFromItem,
		todoHasFilters,
		todoLabel,
		todoPathLabel,
		type TodoDraft
	} from '#lib/todos';
	import * as Alert from '$lib/components/ui/alert/index.js';
	import { Badge } from '$lib/components/ui/badge/index.js';
	import { Button, buttonVariants } from '$lib/components/ui/button/index.js';
	import * as Dialog from '$lib/components/ui/dialog/index.js';
	import * as Empty from '$lib/components/ui/empty/index.js';
	import * as Field from '$lib/components/ui/field/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import * as Item from '$lib/components/ui/item/index.js';
	import { NativeSelect } from '$lib/components/ui/native-select/index.js';

	let todos = $state<TodoItem[]>([]);
	let total = $state(0);
	let loading = $state(true);
	let error = $state('');
	let busyKey = $state<string | null>(null);
	let status = $state('open');
	let project = $state(page.url.searchParams.get('project') ?? '');
	let context = $state('');
	let priority = $state('');
	let dueBefore = $state('');
	let projects = $state<TodoCount[]>([]);
	let contexts = $state<TodoCount[]>([]);

	let addMode = $state<'line' | 'fields'>('line');
	let taskInput = $state<HTMLInputElement | null>(null);
	let newText = $state('');
	let newLabel = $state('');
	let newPriority = $state('');
	let newDue = $state('');
	let newProjects = $state('');
	let newContexts = $state('');
	let newNote = $state('');
	let newFile = $state('todo.md');
	let adding = $state(false);
	let addError = $state('');

	let detailOpen = $state(false);
	let detailTodo = $state<TodoItem | null>(null);
	let detailDraft = $state<TodoDraft>({
		label: '',
		priority: '',
		due: '',
		projects: '',
		contexts: '',
		note: ''
	});
	let detailError = $state('');
	let detailBusy = $state(false);

	let requestSeq = 0;
	let seenRevision = 0;

	const filtered = $derived(
		todoHasFilters({ status, project, context, priority, due_before: dueBefore })
	);
	const canAdd = $derived(
		addMode === 'line' ? Boolean(newText.trim()) : Boolean(newLabel.trim())
	);

	onMount(() => {
		refreshAll();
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
			event.type.startsWith('todo.') ||
			event.type.startsWith('note.');
		if (!relevant) return;
		const timer = setTimeout(() => refreshAll(), 150);
		return () => clearTimeout(timer);
	});

	async function load(): Promise<void> {
		const ticket = ++requestSeq;
		loading = true;
		error = '';
		try {
			const result = await api.listTodos(fetch, {
				status,
				project,
				context,
				priority,
				due_before: dueBefore
			});
			if (ticket !== requestSeq) return;
			todos = result.todos;
			total = result.total;
		} catch (e) {
			if (ticket !== requestSeq) return;
			error = e instanceof ApiError ? e.message : 'Could not load todos.';
		} finally {
			if (ticket === requestSeq) loading = false;
		}
	}

	async function loadVocabulary(): Promise<void> {
		try {
			const [nextProjects, nextContexts] = await Promise.all([
				api.todoProjects(fetch),
				api.todoContexts(fetch)
			]);
			projects = nextProjects;
			contexts = nextContexts;
		} catch {
			// Filter vocabulary is helpful but not required to show the list.
		}
	}

	function refreshAll(): void {
		void load();
		void loadVocabulary();
	}

	function projectLink(todo: TodoItem, name: string) {
		return todo.links?.projects?.find((link) => link.key.toLowerCase() === name.toLowerCase());
	}

	function clearFilters(): void {
		status = 'open';
		project = '';
		context = '';
		priority = '';
		dueBefore = '';
		void load();
	}

	async function focusTaskInput(): Promise<void> {
		await tick();
		taskInput?.focus();
	}

	async function switchMode(mode: 'line' | 'fields'): Promise<void> {
		if (addMode === mode) return;
		addMode = mode;
		addError = '';
		await focusTaskInput();
	}

	async function addTodo(event: SubmitEvent): Promise<void> {
		event.preventDefault();
		const line =
			addMode === 'line'
				? newText.trim()
				: composeTodoLine({
						label: newLabel,
						priority: newPriority,
						due: newDue,
						projects: newProjects,
						contexts: newContexts,
						note: newNote
					});
		const file = newFile.trim() || 'todo.md';
		if (!line || adding) return;
		adding = true;
		addError = '';
		try {
			let etag = '';
			try {
				const note = await api.noteByPath(fetch, file);
				etag = note.etag;
			} catch (e) {
				if (!(e instanceof ApiError && e.status === 404)) throw e;
			}
			await api.addTodo(fetch, { file, text: line }, etag);
			if (addMode === 'line') {
				newText = '';
			} else {
				newLabel = '';
				newPriority = '';
				newDue = '';
				newProjects = '';
				newContexts = '';
				newNote = '';
			}
			await Promise.all([load(), loadVocabulary()]);
		} catch (e) {
			if (e instanceof ApiError && e.status === 412) {
				addError = 'The todo file changed. The list was refreshed; try adding again.';
				await load();
			} else {
				addError = e instanceof ApiError ? e.message : 'Could not add the todo.';
			}
		} finally {
			adding = false;
			await focusTaskInput();
		}
	}

	async function setCompleted(todo: TodoItem, completed: boolean): Promise<void> {
		const key = todoPathLabel(todo);
		if (busyKey) return;
		busyKey = key;
		error = '';
		try {
			const note = await api.noteByPath(fetch, todo.path);
			await api.patchTodo(
				fetch,
				{
					file: todo.path,
					line: todo.line,
					line_hash: todo.line_hash,
					set: { completed }
				},
				note.etag
			);
			await Promise.all([load(), loadVocabulary()]);
		} catch (e) {
			if (e instanceof ApiError && (e.status === 409 || e.status === 412)) {
				error =
					e.status === 409
						? 'That todo line changed elsewhere. The list was refreshed; try again.'
						: 'The todo file changed elsewhere. The list was refreshed; try again.';
				await load();
			} else {
				error = e instanceof ApiError ? e.message : 'Could not update the todo.';
			}
		} finally {
			busyKey = null;
		}
	}

	function openTodo(todo: TodoItem): void {
		detailTodo = todo;
		detailDraft = todoDraftFromItem(todo);
		detailError = '';
		detailBusy = false;
		detailOpen = true;
	}

	async function saveDetail(event: SubmitEvent): Promise<void> {
		event.preventDefault();
		const todo = detailTodo;
		if (!todo || detailBusy) return;
		if (!detailDraft.label.trim()) {
			detailError = 'Label cannot be empty.';
			return;
		}
		const patch = buildTodoPatch(todo, detailDraft);
		if (!patch) {
			detailOpen = false;
			return;
		}
		detailBusy = true;
		detailError = '';
		try {
			const note = await api.noteByPath(fetch, todo.path);
			await api.patchTodo(fetch, patch, note.etag);
			detailOpen = false;
			await Promise.all([load(), loadVocabulary()]);
		} catch (e) {
			if (e instanceof ApiError && (e.status === 409 || e.status === 412)) {
				detailError =
					e.status === 409
						? 'That todo line changed elsewhere. The list was refreshed; reopen the todo to try again.'
						: 'The todo file changed elsewhere. The list was refreshed; reopen the todo to try again.';
				await load();
			} else {
				detailError = e instanceof ApiError ? e.message : 'Could not save the todo.';
			}
		} finally {
			detailBusy = false;
		}
	}
</script>

<svelte:head><title>Todos · lewnotes</title></svelte:head>

<header class="mb-8 flex flex-wrap items-end justify-between gap-3">
	<div>
		<p class="text-muted-foreground text-xs tracking-[0.18em] uppercase">vault</p>
		<h1 class="mt-1 text-3xl font-semibold tracking-tight">Todos</h1>
	</div>
	<p class="text-muted-foreground text-sm">{total} todo{total === 1 ? '' : 's'}</p>
</header>

<div class="mb-4">
	<div class="mb-2 flex items-center gap-1" role="group" aria-label="Add todo mode">
		<Button
			type="button"
			size="sm"
			variant={addMode === 'line' ? 'default' : 'outline'}
			aria-pressed={addMode === 'line'}
			onclick={() => void switchMode('line')}
		>
			One line
		</Button>
		<Button
			type="button"
			size="sm"
			variant={addMode === 'fields' ? 'default' : 'outline'}
			aria-pressed={addMode === 'fields'}
			onclick={() => void switchMode('fields')}
		>
			Fields
		</Button>
	</div>
	<form onsubmit={addTodo}>
		{#if addMode === 'line'}
			<div class="flex flex-wrap items-start gap-2">
				<Input
					bind:ref={taskInput}
					class="min-w-60 flex-1"
					aria-label="New todo"
					placeholder="Add a task (+project @context due:YYYY-MM-DD)"
					bind:value={newText}
					disabled={adding}
				/>
				<Input
					class="w-40 font-mono text-xs"
					aria-label="Todo file"
					bind:value={newFile}
					disabled={adding}
					spellcheck="false"
				/>
				<Button type="submit" disabled={adding || !canAdd}>{adding ? 'Adding…' : 'Add'}</Button>
			</div>
		{:else}
			<div class="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
				<Input
					bind:ref={taskInput}
					class="sm:col-span-2"
					aria-label="Task label"
					placeholder="Task description"
					bind:value={newLabel}
					disabled={adding}
				/>
				<NativeSelect class="w-full" aria-label="Priority" bind:value={newPriority} disabled={adding}>
					<option value="">No priority</option>
					{#each TODO_PRIORITIES as value (value)}
						<option value={value}>{value}</option>
					{/each}
				</NativeSelect>
				<Input
					type="date"
					aria-label="Due date"
					bind:value={newDue}
					disabled={adding}
				/>
				<Input
					aria-label="Projects"
					placeholder="Projects (home, garden)"
					bind:value={newProjects}
					disabled={adding}
					spellcheck="false"
				/>
									<Input
						aria-label="Contexts"
						placeholder="Contexts (errands, desk)"
						bind:value={newContexts}
						disabled={adding}
						spellcheck="false"
					/>
					<Input
						aria-label="Description note"
						placeholder="Description note (path or ID)"
						bind:value={newNote}
						disabled={adding}
						spellcheck="false"
					/>
					<Input
						class="font-mono text-xs"
					aria-label="Todo file"
					bind:value={newFile}
					disabled={adding}
					spellcheck="false"
				/>
				<Button type="submit" class="w-full" disabled={adding || !canAdd}>
					{adding ? 'Adding…' : 'Add'}
				</Button>
			</div>
		{/if}
	</form>
</div>

{#if addError}
	<Alert.Root variant="destructive" class="mb-6">
		<Alert.Title>Add problem</Alert.Title>
		<Alert.Description>{addError}</Alert.Description>
	</Alert.Root>
{/if}

<div class="mb-6 grid gap-2 sm:grid-cols-2 lg:grid-cols-5">
	<NativeSelect
		class="w-full"
		size="sm"
		aria-label="Status"
		bind:value={status}
		onchange={() => void load()}
	>
		{#each TODO_STATUS_OPTIONS as option (option.value)}
			<option value={option.value}>{option.label}</option>
		{/each}
	</NativeSelect>
	<NativeSelect
		class="w-full"
		size="sm"
		aria-label="Project"
		bind:value={project}
		onchange={() => void load()}
	>
		<option value="">All projects</option>
		{#each projects as item (item.name)}
			<option value={item.name}>+{item.name} ({item.count})</option>
		{/each}
	</NativeSelect>
	<NativeSelect
		class="w-full"
		size="sm"
		aria-label="Context"
		bind:value={context}
		onchange={() => void load()}
	>
		<option value="">All contexts</option>
		{#each contexts as item (item.name)}
			<option value={item.name}>@{item.name} ({item.count})</option>
		{/each}
	</NativeSelect>
	<NativeSelect
		class="w-full"
		size="sm"
		aria-label="Priority"
		bind:value={priority}
		onchange={() => void load()}
	>
		<option value="">Any priority</option>
		{#each TODO_PRIORITIES as value (value)}
			<option value={value}>{value}</option>
		{/each}
	</NativeSelect>
	<div class="flex items-center gap-1.5">
		<Input
			class="h-8"
			type="date"
			aria-label="Due before"
			bind:value={dueBefore}
			onchange={() => void load()}
		/>
		{#if filtered}
			<Button variant="ghost" size="sm" type="button" onclick={clearFilters}>Clear</Button>
		{/if}
	</div>
</div>

{#if error}
	<Alert.Root variant="destructive" class="mb-6">
		<Alert.Title>Todo problem</Alert.Title>
		<Alert.Description>{error}</Alert.Description>
		<div class="mt-3">
			<Button variant="outline" size="sm" onclick={refreshAll}>Try again</Button>
		</div>
	</Alert.Root>
{/if}

{#if loading && todos.length === 0}
	<p class="text-muted-foreground text-sm">Loading todos…</p>
{:else if todos.length === 0}
	<Empty.Root class="border-border bg-card/40 border">
		<Empty.Header>
			<Empty.Title>{filtered ? 'No todos match these filters' : 'No todos yet'}</Empty.Title>
			<Empty.Description>
				{filtered
					? 'Try clearing or widening the filters.'
					: 'Add a task above or write todo.txt lines in todo.md.'}
			</Empty.Description>
		</Empty.Header>
	</Empty.Root>
{:else}
	<Item.Group class="border-border gap-0 overflow-hidden rounded-lg border">
		{#each todos as todo (`${todo.path}:${todo.line}:${todo.line_hash}`)}
			{@const overdue = isTodoOverdue(todo)}
			{@const label = todoLabel(todo.fields) || todo.raw}
			<Item.Root
				variant="default"
				class="border-border relative rounded-none border-x-0 border-t-0 last:border-b-0"
			>
				<Item.Content>
					<div class="flex items-start gap-3">
						<div class="min-w-0 flex-1">
							<div class="flex flex-wrap items-baseline gap-2">
								{#if todo.fields.priority}
									<Badge variant="outline" class="text-[10px]">{todo.fields.priority}</Badge>
								{/if}
								<button
									type="button"
									class="cursor-pointer text-left underline-offset-2 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 after:absolute after:inset-0 after:content-['']"
									onclick={() => openTodo(todo)}
								>
									<span class={todo.fields.completed ? 'text-muted-foreground line-through' : ''}>
										{label}
									</span>
								</button>
							</div>
							<div class="mt-1.5 flex flex-wrap items-center gap-1.5 text-[11px]">
								{#each todo.fields.projects as name (name)}
									{@const link = projectLink(todo, name)}
									{#if link?.resolution === 'resolved' && link.path}
										<a
											class="relative z-10"
											href={noteHref(link.path)}
											title={link.title || link.path}
										>
											<Badge variant="secondary" class="text-[10px]">+{name}</Badge>
										</a>
									{:else}
										<Badge variant="secondary" class="text-[10px]">+{name}</Badge>
									{/if}
								{/each}
								{#each todo.fields.contexts as name (name)}
									<Badge variant="outline" class="text-[10px]">@{name}</Badge>
								{/each}
								{#if todo.links?.note}
									{@const note = todo.links.note}
									{#if note.resolution === 'resolved' && note.path}
										<a
											class="text-muted-foreground hover:text-foreground relative z-10 underline-offset-2 hover:underline"
											href={noteHref(note.path)}
											title={note.ref}
										>
											note: {note.title || note.path}
										</a>
									{:else}
										<span class="text-muted-foreground/70" title={note.ref}>note: unresolved</span>
									{/if}
								{/if}
								{#if todo.fields.due}
									<span class={overdue ? 'text-amber-600 dark:text-amber-300' : 'text-muted-foreground'}>
										{overdue ? 'Overdue' : 'Due'} {todo.fields.due}
									</span>
								{/if}
								<a
									class="text-muted-foreground hover:text-foreground relative z-10 font-mono underline-offset-2 hover:underline"
									href={noteHref(todo.path)}
								>
									{todoPathLabel(todo)}
								</a>
							</div>
						</div>
						<Button
							variant="outline"
							size="sm"
							class="relative z-10 ml-auto shrink-0"
							disabled={busyKey !== null}
							aria-label={todo.fields.completed ? `Reopen ${label}` : `Mark ${label} done`}
							onclick={() => void setCompleted(todo, !todo.fields.completed)}
						>
							{todo.fields.completed ? 'Reopen' : 'Mark Done'}
						</Button>
					</div>
				</Item.Content>
			</Item.Root>
		{/each}
	</Item.Group>
{/if}

<Dialog.Root bind:open={detailOpen}>
	<Dialog.Content class="sm:max-w-lg">
		{#if detailTodo}
			<form class="space-y-5" onsubmit={saveDetail}>
				<Dialog.Header>
					<Dialog.Title>Edit todo</Dialog.Title>
					<Dialog.Description>
						{detailTodo.fields.completed ? 'Completed' : 'Open'} ·
						<a
							class="font-mono text-[11px] underline-offset-2 hover:underline"
							href={noteHref(detailTodo.path)}
						>
							{todoPathLabel(detailTodo)}
						</a>
					</Dialog.Description>
				</Dialog.Header>

				<Field.Group>
					<Field.Field>
						<Field.Label for="todo-detail-label">Label</Field.Label>
						<Input
							id="todo-detail-label"
							bind:value={detailDraft.label}
							disabled={detailBusy}
							required
							autocomplete="off"
						/>
					</Field.Field>

					<div class="grid gap-4 sm:grid-cols-2">
						<Field.Field>
							<Field.Label for="todo-detail-priority">Priority</Field.Label>
							<NativeSelect
								id="todo-detail-priority"
								class="w-full"
								bind:value={detailDraft.priority}
								disabled={detailBusy || detailTodo.fields.completed}
							>
								<option value="">No priority</option>
								{#each TODO_PRIORITIES as value (value)}
									<option value={value}>{value}</option>
								{/each}
							</NativeSelect>
							{#if detailTodo.fields.completed}
								<Field.Description>Completed todos cannot carry a priority.</Field.Description>
							{/if}
						</Field.Field>

						<Field.Field>
							<Field.Label for="todo-detail-due">Due date</Field.Label>
							<Input
								id="todo-detail-due"
								type="date"
								bind:value={detailDraft.due}
								disabled={detailBusy}
							/>
						</Field.Field>
					</div>

					<Field.Field>
						<Field.Label for="todo-detail-projects">Projects</Field.Label>
						<Input
							id="todo-detail-projects"
							bind:value={detailDraft.projects}
							disabled={detailBusy}
							placeholder="home, garden"
							spellcheck="false"
						/>
						<Field.Description>Comma or space separated, without +.</Field.Description>
					</Field.Field>

					<Field.Field>
						<Field.Label for="todo-detail-contexts">Contexts</Field.Label>
						<Input
							id="todo-detail-contexts"
							bind:value={detailDraft.contexts}
							disabled={detailBusy}
							placeholder="errands, desk"
							spellcheck="false"
						/>
						<Field.Description>Comma or space separated, without @.</Field.Description>
					</Field.Field>

					<Field.Field>
						<Field.Label for="todo-detail-note">Description note</Field.Label>
						<Input
							id="todo-detail-note"
							bind:value={detailDraft.note}
							disabled={detailBusy}
							placeholder="notes/context.md or ULID"
							spellcheck="false"
						/>
						<Field.Description>
							{#if detailTodo.links?.note?.resolution === 'resolved' && detailTodo.links.note.path}
								Linked to
								<a
									class="underline underline-offset-2"
									href={noteHref(detailTodo.links.note.path)}
								>
									{detailTodo.links.note.title || detailTodo.links.note.path}
								</a>.
							{:else if detailDraft.note.trim()}
								Not resolved to a note yet; the reference is still saved as metadata.
							{:else}
								Optional long-form note for this task, saved as note:REF metadata.
							{/if}
						</Field.Description>
					</Field.Field>
				</Field.Group>

				{#if detailError}
					<p class="text-destructive text-sm" role="alert">{detailError}</p>
				{/if}

				<Dialog.Footer>
					<Dialog.Close class={buttonVariants({ variant: 'outline' })}>Cancel</Dialog.Close>
					<Button type="submit" disabled={detailBusy || !detailDraft.label.trim()}>
						{detailBusy ? 'Saving…' : 'Save changes'}
					</Button>
				</Dialog.Footer>
			</form>
		{/if}
	</Dialog.Content>
</Dialog.Root>
