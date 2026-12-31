import { describe, expect, it } from 'vitest';

import { insertMarkdownAt } from './editor/insert';
import {
	buildTodoPatch,
	composeTodoLine,
	isTodoOverdue,
	splitTodoTokens,
	todoDraftFromItem,
	todoHasFilters,
	todoLabel,
	todoPathLabel
} from './todos';

describe('todo helpers', () => {
	it('labels lines as file:line', () => {
		expect(todoPathLabel({ path: 'todos/garden.md', line: 7 })).toBe('todos/garden.md:7');
	});

	it('treats the default open status as unfiltered', () => {
		expect(todoHasFilters({ status: 'open' })).toBe(false);
		expect(todoHasFilters({ status: 'done' })).toBe(true);
		expect(todoHasFilters({ status: 'all', project: 'home' })).toBe(true);
		expect(todoHasFilters({ status: 'open', due_before: '2026-12-31' })).toBe(true);
		expect(todoHasFilters({ status: 'open', priority: 'A' })).toBe(true);
	});

	it('flags open overdue todos only', () => {
		const fields = {
			completed: false,
			description: 'Task',
			projects: [],
			contexts: [],
			due: '2026-12-20'
		};
		expect(isTodoOverdue({ fields }, '2026-12-26')).toBe(true);
		expect(isTodoOverdue({ fields }, '2026-12-20')).toBe(false);
		expect(isTodoOverdue({ fields: { ...fields, completed: true } }, '2026-12-26')).toBe(false);
		expect(isTodoOverdue({ fields: { ...fields, due: undefined } }, '2026-12-26')).toBe(false);
	});

	it('extracts the label without todo tokens', () => {
		expect(todoLabel({ description: 'Fix the sink +home @errands due:2026-01-12 rec:1w' })).toBe(
			'Fix the sink'
		);
		expect(todoLabel({ description: 'See https://example.com/path +home' })).toBe(
			'See https://example.com/path'
		);
		expect(todoLabel({ description: 'Plain task' })).toBe('Plain task');
	});

	it('splits project/context tokens from comma or space input', () => {
		expect(splitTodoTokens('home, garden')).toEqual(['home', 'garden']);
		expect(splitTodoTokens('+home +working @desk home')).toEqual(['home', 'working', 'desk']);
		expect(splitTodoTokens('  ')).toEqual([]);
	});

	it('composes a todo.txt line from the multi-field form', () => {
		expect(
			composeTodoLine({
				label: '  Fix the sink  ',
				priority: 'a',
				due: '2026-12-31',
				projects: '+home, kitchen',
				contexts: '@errands',
				note: 'notes/sink.md'
			})
		).toBe('(A) Fix the sink +home +kitchen @errands due:2026-12-31 note:notes/sink.md');
		expect(composeTodoLine({ label: 'Task', note: 'two words' })).toBeNull();
		expect(composeTodoLine({ label: 'Plain task' })).toBe('Plain task');
		expect(composeTodoLine({ label: '   ' })).toBeNull();
		expect(composeTodoLine({ label: 'Task', priority: 'AA' })).toBeNull();
	});

	it('builds a draft from a todo item', () => {
		expect(
			todoDraftFromItem({
				fields: {
					completed: false,
					priority: 'A',
					description: 'Fix the sink +home @errands due:2026-01-12',
					projects: ['home'],
					contexts: ['errands'],
					due: '2026-01-12'
				}
			})
		).toEqual({
			label: 'Fix the sink',
			priority: 'A',
			due: '2026-01-12',
			projects: 'home',
			contexts: 'errands',
			note: ''
		});
	});

	it('returns null when a draft matches the todo', () => {
		const todo = {
			path: 'todo.md',
			line: 4,
			line_hash: 'h',
			fields: {
				completed: false,
				priority: 'A',
				description: 'Fix the sink +home @errands due:2026-01-12 rec:1w',
				projects: ['home'],
				contexts: ['errands'],
				due: '2026-01-12',
				metadata: { due: '2026-01-12', rec: '1w' }
			}
		};
		expect(buildTodoPatch(todo, todoDraftFromItem(todo))).toBeNull();
	});

	it('builds a patch for label, project, context, due, and priority edits', () => {
		const todo = {
			path: 'todo.md',
			line: 4,
			line_hash: 'h',
			fields: {
				completed: false,
				priority: 'A',
				description: 'Fix the sink +home @errands due:2026-01-12 rec:1w',
				projects: ['home'],
				contexts: ['errands'],
				due: '2026-01-12',
				metadata: { due: '2026-01-12', rec: '1w' }
			}
		};
		expect(
			buildTodoPatch(todo, {
				label: 'Fix the tap',
				priority: 'B',
				due: '2026-02-01',
				projects: 'home, kitchen',
				contexts: 'computer',
				note: 'notes/sink.md'
			})
		).toEqual({
			file: 'todo.md',
			line: 4,
			line_hash: 'h',
			set: {
				description: 'Fix the tap +home @errands due:2026-01-12 rec:1w',
				priority: 'B',
				due: '2026-02-01',
				note: 'notes/sink.md'
			},
			add_projects: ['kitchen'],
			rm_contexts: ['errands'],
			add_contexts: ['computer']
		});
	});

	it('edits only tokens when the label is unchanged', () => {
		const todo = {
			path: 'todo.md',
			line: 2,
			line_hash: 'h',
			fields: {
				completed: false,
				description: 'Task +home due:2026-01-12',
				projects: ['home'],
				contexts: [],
				due: '2026-01-12',
				metadata: { due: '2026-01-12' }
			}
		};
		expect(buildTodoPatch(todo, { label: 'Task', priority: '', due: '', projects: '', contexts: '', note: '' })).toEqual({
			file: 'todo.md',
			line: 2,
			line_hash: 'h',
			set: { due: '' },
			rm_projects: ['home']
		});
	});

	it('clears and changes the description note link', () => {
		const todo = {
			path: 'todo.md',
			line: 3,
			line_hash: 'h',
			fields: {
				completed: false,
				description: 'Task +home note:notes/old.md',
				projects: ['home'],
				contexts: [],
				metadata: { note: 'notes/old.md' }
			}
		};
		expect(
			buildTodoPatch(todo, {
				label: 'Task',
				priority: '',
				due: '',
				projects: 'home',
				contexts: '',
				note: '01ARZ3NDEKTSV4RRFFQ69G5FAV'
			})
		).toEqual({
			file: 'todo.md',
			line: 3,
			line_hash: 'h',
			set: { note: '01ARZ3NDEKTSV4RRFFQ69G5FAV' }
		});
		expect(todoDraftFromItem(todo).note).toBe('notes/old.md');
	});
});

describe('insertMarkdownAt', () => {
	it('inserts into an empty document and places the caret after the embed', () => {
		const markdown = '![sketch](attachments/sketch.png)';
		expect(insertMarkdownAt('', 0, markdown)).toEqual({
			value: markdown,
			pos: markdown.length
		});
	});

	it('puts the embed on its own line when the caret is mid-line', () => {
		const markdown = '![sketch](attachments/sketch.png)';
		const result = insertMarkdownAt('before after', 6, markdown);
		expect(result.value).toBe(`before\n${markdown}\n after`);
		expect(result.value.slice(0, result.pos)).toBe(`before\n${markdown}`);
	});

	it('does not add a newline next to an existing line break', () => {
		const markdown = '![sketch](attachments/sketch.png)';
		const result = insertMarkdownAt('one\ntwo', 4, markdown);
		expect(result.value).toBe(`one\n${markdown}\ntwo`);
	});

	it('clamps positions outside the document', () => {
		expect(insertMarkdownAt('abc', 99, 'x').value).toBe('abc\nx');
		expect(insertMarkdownAt('abc', -5, 'x').value).toBe('x\nabc');
	});
});
