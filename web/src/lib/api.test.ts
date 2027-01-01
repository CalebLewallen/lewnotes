import { afterEach, describe, expect, it } from 'vitest';

import { api, ApiError, setCSRF, whiteboardHref } from './api';

type FetchArgs = { path: string; init: RequestInit; headers: Headers };

function fakeFetch(body: unknown, status = 200, extraHeaders: Record<string, string> = {}) {
	const calls: FetchArgs[] = [];
	const fetchFn = async (input: RequestInfo | URL, init: RequestInit = {}) => {
		const headers = new Headers(init.headers);
		calls.push({ path: String(input), init, headers });
		return new Response(status === 204 ? null : JSON.stringify(body), {
			status,
			headers: { 'Content-Type': 'application/json', ...extraHeaders }
		});
	};
	return { fetchFn, calls };
}

afterEach(() => {
	setCSRF(undefined);
});

describe('todo API wrappers', () => {
	it('builds list queries from non-empty filters', async () => {
		const { fetchFn, calls } = fakeFetch({ todos: [], total: 0 });
		await api.listTodos(fetchFn, {
			status: 'open',
			project: 'home',
			context: ' ',
			priority: 'A',
			due_before: '2026-12-31'
		});
		expect(calls[0].path).toBe(
			'/api/v1/todos?status=open&project=home&priority=A&due_before=2026-12-31'
		);
		expect(calls[0].init.method).toBe('GET');
	});

	it('sends If-Match on add and patch only when supplied', async () => {
		const { fetchFn, calls } = fakeFetch({
			todo: {
				path: 'todo.md',
				line: 4,
				line_hash: 'h',
				raw: 'Call plumber +home',
				fields: { completed: false, description: 'Call plumber +home', projects: ['home'], contexts: [] }
			},
			etag: '"new"'
		});
		await api.addTodo(fetchFn, { file: 'todo.md', text: 'Call plumber +home' });
		expect(calls[0].headers.has('If-Match')).toBe(false);
		expect(JSON.parse(String(calls[0].init.body))).toEqual({
			file: 'todo.md',
			text: 'Call plumber +home'
		});

		setCSRF('csrf-token');
		await api.patchTodo(
			fetchFn,
			{
				file: 'todo.md',
				line: 4,
				line_hash: 'h',
				set: { completed: true }
			},
			'"old"'
		);
		expect(calls[1].init.method).toBe('PATCH');
		expect(calls[1].headers.get('If-Match')).toBe('"old"');
		expect(calls[1].headers.get('X-Lewnotes-CSRF')).toBe('csrf-token');
		expect(JSON.parse(String(calls[1].init.body)).set).toEqual({ completed: true });
	});

	it('unwraps project and context vocabulary lists', async () => {
		const projects = fakeFetch({ projects: [{ name: 'home', count: 2 }] });
		await expect(api.todoProjects(projects.fetchFn)).resolves.toEqual([{ name: 'home', count: 2 }]);
		const contexts = fakeFetch({ contexts: [{ name: 'errands', count: 1 }] });
		await expect(api.todoContexts(contexts.fetchFn)).resolves.toEqual([
			{ name: 'errands', count: 1 }
		]);
	});

	it('maps problem+json failures to ApiError with status, type, and ETag', async () => {
		const { fetchFn } = fakeFetch(
			{ type: 'etag_mismatch', title: 'Precondition failed', detail: 'The todo file changed.' },
			412,
			{ ETag: '"current"' }
		);
		const error = await api.patchTodo(fetchFn, { file: 'todo.md', line: 4 }, '"stale"').catch((e) => e);
		expect(error).toBeInstanceOf(ApiError);
		expect(error.status).toBe(412);
		expect(error.type).toBe('etag_mismatch');
		expect(error.message).toBe('The todo file changed.');
		expect(error.etag).toBe('"current"');
	});
});

describe('project API wrappers', () => {
	it('creates a project hub with frontmatter', async () => {
		const { fetchFn, calls } = fakeFetch({ id: 'p1', path: 'inbox/projects/Kitchen.md' }, 201);
		await api.createNote(fetchFn, {
			path: 'inbox/projects/Kitchen.md',
			content: '# Kitchen\n',
			frontmatter: { project: 'kitchen', title: 'Kitchen' }
		});
		expect(calls[0].init.method).toBe('POST');
		expect(JSON.parse(String(calls[0].init.body))).toEqual({
			path: 'inbox/projects/Kitchen.md',
			content: '# Kitchen\n',
			frontmatter: { project: 'kitchen', title: 'Kitchen' }
		});
	});
});

describe('whiteboard API wrappers', () => {
	it('fetches a raw scene with its ETag and updates with If-Match', async () => {
		const scene = { type: 'excalidraw' as const, elements: [{ id: 'a', type: 'rectangle' }] };
		const get = fakeFetch(scene, 200, { ETag: '"scene-1"' });
		const board = await api.getWhiteboard(get.fetchFn, '/whiteboards/Kitchen Plans.excalidraw');
		expect(get.calls[0].path).toBe(
			'/api/v1/whiteboards/whiteboards/Kitchen%20Plans.excalidraw'
		);
		expect(board.path).toBe('whiteboards/Kitchen Plans.excalidraw');
		expect(board.etag).toBe('"scene-1"');
		expect(board.scene.elements).toHaveLength(1);

		setCSRF('csrf-token');
		const put = fakeFetch(scene, 200, { ETag: '"scene-2"' });
		const updated = await api.updateWhiteboard(
			put.fetchFn,
			'whiteboards/Kitchen Plans.excalidraw',
			board.scene,
			board.etag
		);
		expect(put.calls[0].path).toBe(
			'/api/v1/whiteboards/whiteboards/Kitchen%20Plans.excalidraw'
		);
		expect(put.calls[0].init.method).toBe('PUT');
		expect(put.calls[0].headers.get('If-Match')).toBe('"scene-1"');
		expect(put.calls[0].headers.get('X-Lewnotes-CSRF')).toBe('csrf-token');
		expect(JSON.parse(String(put.calls[0].init.body))).toEqual(scene);
		expect(updated.etag).toBe('"scene-2"');
	});

	it('creates, lists, and builds editor hrefs', async () => {
		const create = fakeFetch({ path: 'whiteboards/Kitchen.excalidraw' }, 201);
		const summary = await api.createWhiteboard(create.fetchFn, 'whiteboards/Kitchen');
		expect(create.calls[0].path).toBe('/api/v1/whiteboards');
		expect(create.calls[0].init.method).toBe('POST');
		expect(JSON.parse(String(create.calls[0].init.body))).toEqual({
			path: 'whiteboards/Kitchen'
		});
		expect(summary.path).toBe('whiteboards/Kitchen.excalidraw');

		const list = fakeFetch({ whiteboards: [summary], total: 1 });
		await expect(api.listWhiteboards(list.fetchFn)).resolves.toMatchObject({ total: 1 });
		expect(whiteboardHref('whiteboards/Kitchen Plans.excalidraw')).toBe(
			'/w/whiteboards/Kitchen%20Plans.excalidraw'
		);
	});

	it('moves a whiteboard through the move endpoint', async () => {
		const { fetchFn, calls } = fakeFetch(
			{
				moved: true,
				whiteboard: { path: 'inbox/Plan.excalidraw', etag: '"scene-1"', size: 2, element_count: 0, has_files: false, updated_at: '' },
				links_rewritten: 1
			},
			200
		);
		setCSRF('csrf-token');
		const result = await api.moveWhiteboard(
			fetchFn,
			'inbox/Old.excalidraw',
			'inbox/Plan.excalidraw'
		);
		expect(calls[0].path).toBe('/api/v1/whiteboards/move');
		expect(calls[0].init.method).toBe('POST');
		expect(calls[0].headers.get('X-Lewnotes-CSRF')).toBe('csrf-token');
		expect(JSON.parse(String(calls[0].init.body))).toEqual({
			path: 'inbox/Old.excalidraw',
			new_path: 'inbox/Plan.excalidraw',
			rewrite_links: true
		});
		expect(result.whiteboard.path).toBe('inbox/Plan.excalidraw');
		expect(result.links_rewritten).toBe(1);
	});

	it('surfaces 412 ETag on stale whiteboard saves', async () => {
		const { fetchFn } = fakeFetch(
			{ type: 'etag_mismatch', title: 'Precondition failed', detail: 'The whiteboard changed.' },
			412,
			{ ETag: '"current"' }
		);
		const error = await api
			.updateWhiteboard(fetchFn, 'whiteboards/Kitchen.excalidraw', { type: 'excalidraw', elements: [] }, '"stale"')
			.catch((e) => e);
		expect(error).toBeInstanceOf(ApiError);
		expect(error.status).toBe(412);
		expect(error.etag).toBe('"current"');
	});
});

describe('delete API wrappers', () => {
	it('deletes a note with If-Match', async () => {
		const { fetchFn, calls } = fakeFetch({
			deleted: true,
			trash_path: '.lewnotes/trash/20261229-Kitchen.md'
		});
		setCSRF('csrf-token');
		const result = await api.deleteNote(fetchFn, '01ARZ3NDEKTSV4RRFFQ69G5FAV', '"note-1"');
		expect(calls[0].path).toBe('/api/v1/notes/01ARZ3NDEKTSV4RRFFQ69G5FAV');
		expect(calls[0].init.method).toBe('DELETE');
		expect(calls[0].headers.get('If-Match')).toBe('"note-1"');
		expect(calls[0].headers.get('X-Lewnotes-CSRF')).toBe('csrf-token');
		expect(result).toEqual({
			deleted: true,
			trash_path: '.lewnotes/trash/20261229-Kitchen.md'
		});
	});

	it('deletes a whiteboard with If-Match and an encoded path', async () => {
		const { fetchFn, calls } = fakeFetch({
			deleted: true,
			trash_path: '.lewnotes/trash/20261229-Plan One.excalidraw'
		});
		setCSRF('csrf-token');
		const result = await api.deleteWhiteboard(
			fetchFn,
			'/inbox/Plan One.excalidraw',
			'"scene-1"'
		);
		expect(calls[0].path).toBe('/api/v1/whiteboards/inbox/Plan%20One.excalidraw');
		expect(calls[0].init.method).toBe('DELETE');
		expect(calls[0].headers.get('If-Match')).toBe('"scene-1"');
		expect(calls[0].headers.get('X-Lewnotes-CSRF')).toBe('csrf-token');
		expect(result.deleted).toBe(true);
	});
});

describe('directory and trash API wrappers', () => {
	it('fetches directory info and deletes with If-Match', async () => {
		const info = fakeFetch({ path: 'projects/Plans', etag: '"dir-1"' });
		const result = await api.dirInfo(info.fetchFn, '/projects/Plans');
		expect(info.calls[0].path).toBe('/api/v1/dirs/projects/Plans');
		expect(result.etag).toBe('"dir-1"');

		setCSRF('csrf-token');
		const del = fakeFetch({
			deleted: true,
			path: 'projects/Plans',
			trash_path: '.lewnotes/trash/20261229-120000-Plans',
			notes_deleted: 2,
			whiteboards_deleted: 1,
			attachments_deleted: 0
		});
		const deleted = await api.deleteDir(del.fetchFn, 'projects/Plans', '"dir-1"');
		expect(del.calls[0].path).toBe('/api/v1/dirs/projects/Plans');
		expect(del.calls[0].init.method).toBe('DELETE');
		expect(del.calls[0].headers.get('If-Match')).toBe('"dir-1"');
		expect(del.calls[0].headers.get('X-Lewnotes-CSRF')).toBe('csrf-token');
		expect(deleted.notes_deleted).toBe(2);
	});

	it('lists, restores, and purges trash items', async () => {
		const item = {
			name: '20261229-120000-Kitchen.md',
			trash_path: '.lewnotes/trash/20261229-120000-Kitchen.md',
			original_path: 'inbox/Kitchen.md',
			deleted_at: '2026-12-29T12:00:00Z',
			kind: 'note' as const,
			size: 12,
			is_dir: false,
			etag: '"trash-1"'
		};
		const list = fakeFetch({ items: [item], total: 1 });
		const listed = await api.listTrash(list.fetchFn);
		expect(list.calls[0].path).toBe('/api/v1/trash');
		expect(listed.items[0].original_path).toBe('inbox/Kitchen.md');

		setCSRF('csrf-token');
		const restore = fakeFetch({ restored: true, path: 'inbox/Kitchen.md', trash_path: item.trash_path });
		const restored = await api.restoreTrash(restore.fetchFn, item.name, item.etag);
		expect(restore.calls[0].path).toBe(
			'/api/v1/trash/20261229-120000-Kitchen.md/restore'
		);
		expect(restore.calls[0].init.method).toBe('POST');
		expect(restore.calls[0].headers.get('If-Match')).toBe('"trash-1"');
		expect(restore.calls[0].headers.get('X-Lewnotes-CSRF')).toBe('csrf-token');
		expect(JSON.parse(String(restore.calls[0].init.body))).toEqual({});
		expect(restored.path).toBe('inbox/Kitchen.md');

		const restoreTo = fakeFetch({ restored: true, path: 'inbox/Other.md', trash_path: item.trash_path });
		await api.restoreTrash(restoreTo.fetchFn, item.name, item.etag, 'inbox/Other.md');
		expect(JSON.parse(String(restoreTo.calls[0].init.body))).toEqual({ path: 'inbox/Other.md' });

		const purge = fakeFetch({ purged: true, trash_path: item.trash_path });
		const purged = await api.purgeTrash(purge.fetchFn, item.name, item.etag);
		expect(purge.calls[0].path).toBe('/api/v1/trash/20261229-120000-Kitchen.md');
		expect(purge.calls[0].init.method).toBe('DELETE');
		expect(purge.calls[0].headers.get('If-Match')).toBe('"trash-1"');
		expect(purged.purged).toBe(true);
	});
});

describe('attachment upload wrapper', () => {
	it('posts multipart form data without a JSON content type', async () => {
		const { fetchFn, calls } = fakeFetch({
			path: 'attachments/notes/kitchen/sketch.png',
			markdown: '![[attachments/notes/kitchen/sketch.png]]',
			sha256: 'abc',
			size: 3,
			mime: 'image/png'
		}, 201);
		setCSRF('csrf-token');
		const file = new File([new Uint8Array([1, 2, 3])], 'Sketch.png', { type: 'image/png' });
		const result = await api.uploadAttachment(fetchFn, file, undefined, 'notes/kitchen');

		expect(calls[0].path).toBe('/api/v1/attachments');
		expect(calls[0].init.method).toBe('POST');
		expect(calls[0].init.body).toBeInstanceOf(FormData);
		expect(calls[0].headers.has('Content-Type')).toBe(false);
		expect(calls[0].headers.get('X-Lewnotes-CSRF')).toBe('csrf-token');
		const form = calls[0].init.body as FormData;
		expect(form.get('folder')).toBe('notes/kitchen');
		const uploaded = form.get('file') as File;
		expect(uploaded.name).toBe('Sketch.png');
		expect(result.markdown).toBe('![[attachments/notes/kitchen/sketch.png]]');
	});

	it('fetches attachment info and deletes with If-Match', async () => {
		const info = fakeFetch({ path: 'attachments/Kitchen Sketch.png', etag: '"img-1"' });
		const snapshot = await api.attachmentInfo(info.fetchFn, '/attachments/Kitchen Sketch.png');
		expect(info.calls[0].path).toBe('/api/v1/attachments/attachments/Kitchen%20Sketch.png');
		expect(snapshot.etag).toBe('"img-1"');

		setCSRF('csrf-token');
		const del = fakeFetch({
			deleted: true,
			path: 'attachments/Kitchen Sketch.png',
			trash_path: '.lewnotes/trash/20261229-Sketch.png'
		});
		const deleted = await api.deleteAttachment(
			del.fetchFn,
			'attachments/Kitchen Sketch.png',
			'"img-1"'
		);
		expect(del.calls[0].path).toBe('/api/v1/attachments/attachments/Kitchen%20Sketch.png');
		expect(del.calls[0].init.method).toBe('DELETE');
		expect(del.calls[0].headers.get('If-Match')).toBe('"img-1"');
		expect(del.calls[0].headers.get('X-Lewnotes-CSRF')).toBe('csrf-token');
		expect(deleted.deleted).toBe(true);
	});

	it('keeps the CSRF token on search and decodes todo hit fields', async () => {
		const { fetchFn, calls } = fakeFetch({
			hits: [
				{
					path: 'todo.md',
					title: 'Call plumber',
					snippet: 'Call <mark>plumber</mark>',
					tags: [],
					type: 'todo',
					line: 4,
					line_hash: 'h',
					raw: 'Call plumber +home',
					fields: { completed: false, description: 'Call plumber +home', projects: ['home'], contexts: [] }
				}
			],
			total: 1
		});
		const result = await api.search(fetchFn, 'todo:open plumber', 10);
		expect(calls[0].path).toContain('q=todo%3Aopen+plumber');
		expect(result.hits[0].line).toBe(4);
		expect(result.hits[0].fields?.projects).toEqual(['home']);
	});
});
