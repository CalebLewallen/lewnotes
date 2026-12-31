// Pure helpers for the todo views so filtering and display rules are unit
// testable without mounting Svelte components.

import type { PatchTodoInput, TodoFields, TodoItem } from './api';

export interface TodoStatusOption {
	value: 'open' | 'done' | 'all';
	label: string;
}

export interface TodoDraft {
	label: string;
	priority: string;
	due: string;
	projects: string;
	contexts: string;
	note: string;
}

export interface TodoComposeFields {
	label: string;
	priority?: string;
	due?: string;
	projects?: string;
	contexts?: string;
	note?: string;
}

export const TODO_STATUS_OPTIONS: TodoStatusOption[] = [
	{ value: 'open', label: 'Open' },
	{ value: 'done', label: 'Done' },
	{ value: 'all', label: 'All' }
];

export const TODO_PRIORITIES = ['A', 'B', 'C', 'D'] as const;

export function todoPathLabel(todo: Pick<TodoItem, 'path' | 'line'>): string {
	return `${todo.path}:${todo.line}`;
}

export function todoHasFilters(filters: {
	status?: string;
	project?: string;
	context?: string;
	priority?: string;
	due_before?: string;
}): boolean {
	return (
		(filters.status ?? 'open') !== 'open' ||
		Boolean(filters.project) ||
		Boolean(filters.context) ||
		Boolean(filters.priority) ||
		Boolean(filters.due_before)
	);
}

export function isTodoOverdue(
	todo: Pick<TodoItem, 'fields'>,
	today: string = new Date().toISOString().slice(0, 10)
): boolean {
	return !todo.fields.completed && Boolean(todo.fields.due) && todo.fields.due! < today;
}

function isTodoToken(word: string): boolean {
	if (word.length > 1 && (word.startsWith('+') || word.startsWith('@'))) return true;
	const colon = word.indexOf(':');
	if (colon <= 0 || colon === word.length - 1) return false;
	if (word.startsWith('://', colon)) return false;
	return /^[A-Za-z0-9_-]+$/.test(word.slice(0, colon));
}

// The API's fields.description includes trailing +project @context due:... and
// other metadata tokens. The label is the human text with those tokens removed.
export function todoLabel(fields: Pick<TodoFields, 'description'>): string {
	return fields.description
		.split(/\s+/)
		.filter((word) => word && !isTodoToken(word))
		.join(' ');
}

export function splitTodoTokens(value: string): string[] {
	const seen = new Set<string>();
	const out: string[] = [];
	for (const part of value.split(/[\s,]+/)) {
		const name = part.trim().replace(/^[+@]+/, '');
		if (!name || seen.has(name)) continue;
		seen.add(name);
		out.push(name);
	}
	return out;
}

export function composeTodoLine(fields: TodoComposeFields): string | null {
	const label = fields.label.trim();
	if (!label) return null;
	const priority = fields.priority?.trim().toUpperCase() ?? '';
	if (priority && !/^[A-Z]$/.test(priority)) return null;
	const parts: string[] = [];
	if (priority) parts.push(`(${priority})`);
	parts.push(label);
	for (const project of splitTodoTokens(fields.projects ?? '')) parts.push(`+${project}`);
	for (const context of splitTodoTokens(fields.contexts ?? '')) parts.push(`@${context}`);
	const due = fields.due?.trim();
	if (due) parts.push(`due:${due}`);
	const note = fields.note?.trim();
	if (note) {
		if (/\s/.test(note)) return null;
		parts.push(`note:${note}`);
	}
	return parts.join(' ');
}

export function todoTokenSuffix(fields: Pick<TodoFields, 'projects' | 'contexts' | 'due' | 'metadata'>): string {
	const parts: string[] = [];
	const seen = new Set<string>();
	for (const project of fields.projects) {
		if (seen.has(`+${project}`)) continue;
		seen.add(`+${project}`);
		parts.push(`+${project}`);
	}
	for (const context of fields.contexts) {
		if (seen.has(`@${context}`)) continue;
		seen.add(`@${context}`);
		parts.push(`@${context}`);
	}
	if (fields.due) parts.push(`due:${fields.due}`);
	for (const [key, value] of Object.entries(fields.metadata ?? {})) {
		if (key === 'due') continue;
		parts.push(`${key}:${value}`);
	}
	return parts.join(' ');
}

export function todoDraftFromItem(todo: Pick<TodoItem, 'fields'>): TodoDraft {
	return {
		label: todoLabel(todo.fields),
		priority: todo.fields.priority ?? '',
		due: todo.fields.due ?? '',
		projects: todo.fields.projects.join(', '),
		contexts: todo.fields.contexts.join(', '),
		note: todo.fields.metadata?.note ?? ''
	};
}

// buildTodoPatch turns the detail dialog's draft into a PATCH body. It returns
// null when nothing changed. Description edits keep existing tokens and
// metadata so only the label changes.
export function buildTodoPatch(
	todo: Pick<TodoItem, 'path' | 'line' | 'line_hash' | 'fields'>,
	draft: TodoDraft
): PatchTodoInput | null {
	const fields = todo.fields;
	const label = draft.label.trim();
	const draftProjects = splitTodoTokens(draft.projects);
	const draftContexts = splitTodoTokens(draft.contexts);
	const addProjects = draftProjects.filter((name) => !fields.projects.includes(name));
	const rmProjects = fields.projects.filter((name, index) => !draftProjects.includes(name) && fields.projects.indexOf(name) === index);
	const addContexts = draftContexts.filter((name) => !fields.contexts.includes(name));
	const rmContexts = fields.contexts.filter((name, index) => !draftContexts.includes(name) && fields.contexts.indexOf(name) === index);
	const priority = draft.priority.trim();
	const due = draft.due.trim();

	const patch: PatchTodoInput = {
		file: todo.path,
		line: todo.line,
		line_hash: todo.line_hash
	};
	const set: NonNullable<PatchTodoInput['set']> = {};

	if (label && label !== todoLabel(fields)) {
		const suffix = todoTokenSuffix(fields);
		set.description = suffix ? `${label} ${suffix}` : label;
	}
	if (priority !== (fields.priority ?? '')) set.priority = priority;
	if (due !== (fields.due ?? '')) set.due = due;
	const note = draft.note.trim();
	if (note !== (fields.metadata?.note ?? '')) set.note = note;
	if (Object.keys(set).length > 0) patch.set = set;
	if (addProjects.length > 0) patch.add_projects = addProjects;
	if (rmProjects.length > 0) patch.rm_projects = rmProjects;
	if (addContexts.length > 0) patch.add_contexts = addContexts;
	if (rmContexts.length > 0) patch.rm_contexts = rmContexts;

	if (!patch.set && !patch.add_projects && !patch.rm_projects && !patch.add_contexts && !patch.rm_contexts) {
		return null;
	}
	return patch;
}
