// Single fetch wrapper for the lewnotes API. Cookie sessions are same-origin;
// mutations add the CSRF token the server put in the readable cookie.

export interface AuthStatus {
	setup_required: boolean;
	instance_name?: string;
	version?: string;
}

export interface Me {
	username: string;
	auth: 'session' | 'token';
	csrf_token?: string;
	instance_name?: string;
}

export interface NoteLink {
	id?: string;
	path?: string;
	title?: string;
	target: string;
	alias?: string;
	fragment?: string;
	kind: 'link' | 'embed';
	resolution: 'exact' | 'suffix' | 'unresolved' | 'ambiguous';
	line: number;
	candidates?: string[];
}

export interface Backlink {
	id: string;
	path: string;
	title: string;
	alias?: string;
	fragment?: string;
	kind: 'link' | 'embed';
	line: number;
}

export interface Note {
	id: string;
	path: string;
	title: string;
	etag: string;
	size: number;
	updated_at: string;
	tags: string[];
	frontmatter: Record<string, unknown>;
	content?: string;
	body: string;
	links: NoteLink[];
	backlinks: Backlink[];
	warnings?: string[];
}

export interface NoteSummary {
	id: string;
	path: string;
	title: string;
	excerpt: string;
	tags: string[];
	size: number;
	updated_at: number;
}

export interface NoteList {
	notes: NoteSummary[];
	total: number;
	next_cursor?: string;
}

export interface TreeNode {
	name: string;
	path: string;
	type: 'dir' | 'note' | 'board' | 'image' | 'file';
	todo?: boolean;
	id?: string;
	size?: number;
	modified?: string;
	children?: TreeNode[];
}

export interface TreeResponse {
	tree: TreeNode[];
}

export interface CreateNoteInput {
	path: string;
	content?: string;
	frontmatter?: Record<string, unknown>;
}

export interface MoveResult {
	moved: boolean;
	note: Note;
	links_rewritten: number;
	warnings?: string[];
}

export interface DeleteResult {
	deleted: boolean;
	trash_path: string;
}

export interface DirMoveResult {
	moved: boolean;
	path: string;
	notes_moved: number;
	links_rewritten: number;
	warnings?: string[];
}

export interface DirInfo {
	path: string;
	etag: string;
}

export interface DirDeleteResult {
	deleted: boolean;
	path: string;
	trash_path: string;
	notes_deleted: number;
	whiteboards_deleted: number;
	attachments_deleted: number;
	warnings?: string[];
}

export interface TrashItem {
	name: string;
	trash_path: string;
	original_path?: string;
	deleted_at: string;
	kind: 'note' | 'whiteboard' | 'folder' | 'file';
	size: number;
	is_dir: boolean;
	etag: string;
}

export interface TrashList {
	items: TrashItem[];
	total: number;
}

export interface TrashRestoreResult {
	restored: boolean;
	path: string;
	trash_path: string;
	warnings?: string[];
}

export interface TrashPurgeResult {
	purged: boolean;
	trash_path: string;
}

export interface TodoFields {
	completed: boolean;
	priority?: string;
	creation_date?: string;
	completion_date?: string;
	description: string;
	projects: string[];
	contexts: string[];
	due?: string;
	metadata?: Record<string, string>;
}

export interface TodoProjectLink {
	key: string;
	id?: string;
	path?: string;
	title?: string;
	resolution: 'resolved' | 'unresolved';
}

export interface TodoNoteLink {
	ref: string;
	id?: string;
	path?: string;
	title?: string;
	resolution: 'resolved' | 'unresolved';
}

export interface TodoLinks {
	projects?: TodoProjectLink[];
	note?: TodoNoteLink;
}

export interface TodoItem {
	path: string;
	line: number;
	line_hash: string;
	raw: string;
	fields: TodoFields;
	links?: TodoLinks;
}

export interface TodoList {
	todos: TodoItem[];
	total: number;
}

export interface TodoResult {
	todo: TodoItem;
	etag: string;
}

export interface TodoCount {
	name: string;
	count: number;
	note?: TodoNoteLink;
}

export interface ProjectSummary {
	key: string;
	id?: string;
	path?: string;
	title?: string;
	open: number;
	done: number;
}

export interface AddTodoInput {
	file: string;
	line?: number;
	text: string;
	above?: boolean;
}

export interface TodoSet {
	completed?: boolean;
	priority?: string;
	due?: string;
	description?: string;
	note?: string;
}

export interface PatchTodoInput {
	file: string;
	line: number;
	line_hash?: string;
	set?: TodoSet;
	add_projects?: string[];
	rm_projects?: string[];
	add_contexts?: string[];
	rm_contexts?: string[];
}

export interface Attachment {
	path: string;
	markdown: string;
	sha256: string;
	size: number;
	mime: string;
}

export interface AttachmentInfo {
	path: string;
	etag: string;
}

export interface AttachmentDeleteResult {
	deleted: boolean;
	path: string;
	trash_path: string;
	warnings?: string[];
}

export interface WhiteboardSummary {
	path: string;
	etag: string;
	size: number;
	element_count: number;
	has_files: boolean;
	updated_at: string;
}

export interface WhiteboardList {
	whiteboards: WhiteboardSummary[];
	total: number;
}

export interface WhiteboardMoveResult {
	moved: boolean;
	whiteboard: WhiteboardSummary;
	links_rewritten: number;
	warnings?: string[];
}

export interface WhiteboardScene {
	type: 'excalidraw';
	version?: number;
	source?: string;
	elements: unknown[];
	appState?: Record<string, unknown>;
	files?: Record<string, unknown>;
	[key: string]: unknown;
}

export interface Whiteboard {
	path: string;
	etag: string;
	scene: WhiteboardScene;
}

export interface SearchHit {
	id?: string;
	path: string;
	title: string;
	snippet: string;
	tags: string[];
	type: 'note' | 'todo' | 'attachment' | 'whiteboard';
	line?: number;
	line_hash?: string;
	raw?: string;
	fields?: TodoFields;
}

export interface SearchResponse {
	hits: SearchHit[];
	total: number;
	next_cursor?: string;
}

export interface TokenView {
	id: string;
	name: string;
	prefix: string;
	scope: string;
	created_at: string;
	last_used_at?: string | null;
	user_agent?: string;
}

export interface IssuedToken extends TokenView {
	token: string;
}

export interface TokenList {
	tokens: TokenView[];
}

export interface InstanceSettings {
	public_url: string;
	source: 'config' | 'settings' | 'derived';
	derived_origin: string;
	trust_proxy: boolean;
	listen: string;
	instance_name?: string;
}

export interface UserPrefs {
	theme: 'system' | 'light' | 'dark' | 'solarized-light' | 'solarized-dark' | 'paper';
}

export interface ProbeResult {
	valid: boolean;
	url: string;
	version?: string;
	instance_name?: string;
	setup_required: boolean;
	latency_ms: number;
}

export interface CLILoginPreview {
	id: string;
	device_name: string;
	client: string;
	created_at: string;
	expires_at: string;
	server: string;
	status: string;
	approve_url?: string;
}

export interface CLILoginApproval {
	status: string;
	device_name: string;
	redirect_url?: string;
}

interface Problem {
	type?: string;
	title?: string;
	detail?: string;
}

export class ApiError extends Error {
	status: number;
	type?: string;
	etag?: string;

	constructor(status: number, message: string, options: { type?: string; etag?: string } = {}) {
		super(message);
		this.name = 'ApiError';
		this.status = status;
		this.type = options.type;
		this.etag = options.etag;
	}
}

type FetchFn = (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>;

let csrfToken = '';

export function setCSRF(token: string | undefined): void {
	csrfToken = token ?? '';
}

async function send(
	path: string,
	init: RequestInit = {},
	fetchFn: FetchFn = fetch
): Promise<Response> {
	const method = (init.method ?? 'GET').toUpperCase();
	const headers = new Headers(init.headers);
	if (init.body && !(init.body instanceof FormData)) headers.set('Content-Type', 'application/json');
	headers.set('X-Lewnotes-Client', 'web');
	if (csrfToken && method !== 'GET' && method !== 'HEAD') {
		headers.set('X-Lewnotes-CSRF', csrfToken);
	}

	const response = await fetchFn(path, { ...init, method, headers, credentials: 'include' });
	if (!response.ok) {
		let problem: Problem = {};
		let detail = `${response.status} ${response.statusText}`;
		try {
			problem = (await response.json()) as Problem;
			detail = problem.detail || problem.title || detail;
		} catch {
			// Non-JSON errors keep the status text.
		}
		if (response.status === 401) csrfToken = '';
		throw new ApiError(response.status, detail, {
			type: problem.type,
			etag: response.headers.get('ETag') ?? undefined
		});
	}
	return response;
}

async function request<T>(
	path: string,
	init: RequestInit = {},
	fetchFn: FetchFn = fetch
): Promise<T> {
	const response = await send(path, init, fetchFn);
	if (response.status === 204) return undefined as T;
	return (await response.json()) as T;
}

export const api = {
	authStatus(fetchFn: FetchFn = fetch) {
		return request<AuthStatus>('/api/v1/auth/status', {}, fetchFn);
	},
	me(fetchFn: FetchFn = fetch) {
		return request<Me>('/api/v1/auth/me', {}, fetchFn);
	},
	async setup(fetchFn: FetchFn, password: string, instanceName: string) {
		const me = await request<Me>(
			'/api/v1/auth/setup',
			{ method: 'POST', body: JSON.stringify({ password, instance_name: instanceName }) },
			fetchFn
		);
		setCSRF(me.csrf_token);
		return me;
	},
	async login(fetchFn: FetchFn, password: string) {
		const me = await request<Me>(
			'/api/v1/auth/login',
			{ method: 'POST', body: JSON.stringify({ password }) },
			fetchFn
		);
		setCSRF(me.csrf_token);
		return me;
	},
	logout(fetchFn: FetchFn = fetch) {
		return request<void>('/api/v1/auth/logout', { method: 'POST' }, fetchFn);
	},
	listNotes(fetchFn: FetchFn = fetch, params: Record<string, string> = {}) {
		const query = new URLSearchParams(params).toString();
		return request<NoteList>(`/api/v1/notes${query ? `?${query}` : ''}`, {}, fetchFn);
	},
	noteByPath(fetchFn: FetchFn, path: string) {
		return request<Note>(`/api/v1/notes/by-path?path=${encodeURIComponent(path)}`, {}, fetchFn);
	},
	noteById(fetchFn: FetchFn, id: string) {
		return request<Note>(`/api/v1/notes/${encodeURIComponent(id)}`, {}, fetchFn);
	},
	createNote(fetchFn: FetchFn, input: CreateNoteInput) {
		return request<Note>(
			'/api/v1/notes',
			{
				method: 'POST',
				body: JSON.stringify({
					path: input.path,
					content: input.content ?? '',
					...(input.frontmatter ? { frontmatter: input.frontmatter } : {})
				})
			},
			fetchFn
		);
	},
	updateNote(fetchFn: FetchFn, id: string, content: string, etag: string) {
		return request<Note>(
			`/api/v1/notes/${encodeURIComponent(id)}`,
			{
				method: 'PUT',
				body: JSON.stringify({ content }),
				headers: { 'If-Match': etag }
			},
			fetchFn
		);
	},
	moveNote(fetchFn: FetchFn, id: string, path: string, rewriteLinks = true) {
		return request<MoveResult>(
			`/api/v1/notes/${encodeURIComponent(id)}/move`,
			{ method: 'POST', body: JSON.stringify({ path, rewrite_links: rewriteLinks }) },
			fetchFn
		);
	},
	deleteNote(fetchFn: FetchFn, id: string, etag: string) {
		return request<DeleteResult>(
			`/api/v1/notes/${encodeURIComponent(id)}`,
			{ method: 'DELETE', headers: { 'If-Match': etag } },
			fetchFn
		);
	},
	createDir(fetchFn: FetchFn, path: string) {
		return request<{ path: string }>(
			'/api/v1/dirs',
			{ method: 'POST', body: JSON.stringify({ path }) },
			fetchFn
		);
	},
	moveDir(fetchFn: FetchFn, path: string, newPath: string, rewriteLinks = true) {
		return request<DirMoveResult>(
			'/api/v1/dirs/move',
			{ method: 'POST', body: JSON.stringify({ path, new_path: newPath, rewrite_links: rewriteLinks }) },
			fetchFn
		);
	},
	dirInfo(fetchFn: FetchFn, path: string) {
		const clean = path.replace(/^\/+/, '');
		return request<DirInfo>(`/api/v1/dirs/${encodeVaultPath(clean)}`, {}, fetchFn);
	},
	deleteDir(fetchFn: FetchFn, path: string, etag: string) {
		const clean = path.replace(/^\/+/, '');
		return request<DirDeleteResult>(
			`/api/v1/dirs/${encodeVaultPath(clean)}`,
			{ method: 'DELETE', headers: { 'If-Match': etag } },
			fetchFn
		);
	},
	search(fetchFn: FetchFn, query: string, limit = 20) {
		const params = new URLSearchParams({ q: query, limit: String(limit) });
		return request<SearchResponse>(`/api/v1/search?${params}`, {}, fetchFn);
	},
	listTodos(
		fetchFn: FetchFn,
		filter: {
			status?: string;
			project?: string;
			context?: string;
			priority?: string;
			due_before?: string;
			file?: string;
			q?: string;
		} = {}
	) {
		const params = new URLSearchParams();
		for (const key of ['status', 'project', 'context', 'priority', 'due_before', 'file', 'q'] as const) {
			const value = filter[key]?.trim();
			if (value) params.set(key, value);
		}
		const query = params.toString();
		return request<TodoList>(`/api/v1/todos${query ? `?${query}` : ''}`, {}, fetchFn);
	},
	addTodo(fetchFn: FetchFn, input: AddTodoInput, etag = '') {
		return request<TodoResult>(
			'/api/v1/todos',
			{
				method: 'POST',
				body: JSON.stringify(input),
				headers: etag ? { 'If-Match': etag } : undefined
			},
			fetchFn
		);
	},
	patchTodo(fetchFn: FetchFn, input: PatchTodoInput, etag: string) {
		return request<TodoResult>(
			'/api/v1/todos',
			{
				method: 'PATCH',
				body: JSON.stringify(input),
				headers: { 'If-Match': etag }
			},
			fetchFn
		);
	},
	async todoProjects(fetchFn: FetchFn) {
		const result = await request<{ projects: TodoCount[] }>('/api/v1/todos/projects', {}, fetchFn);
		return result.projects;
	},
	async todoContexts(fetchFn: FetchFn) {
		const result = await request<{ contexts: TodoCount[] }>('/api/v1/todos/contexts', {}, fetchFn);
		return result.contexts;
	},
	async listProjects(fetchFn: FetchFn) {
		const result = await request<{ projects: ProjectSummary[] }>('/api/v1/projects', {}, fetchFn);
		return result.projects;
	},
	uploadAttachment(fetchFn: FetchFn, file: File | Blob, filename?: string, folder = '') {
		const form = new FormData();
		const name = filename || (file instanceof File ? file.name : 'image.png');
		form.append('file', file, name);
		if (folder) form.append('folder', folder);
		return request<Attachment>('/api/v1/attachments', { method: 'POST', body: form }, fetchFn);
	},
	attachmentInfo(fetchFn: FetchFn, path: string) {
		const clean = path.replace(/^\/+/, '');
		return request<AttachmentInfo>(`/api/v1/attachments/${encodeVaultPath(clean)}`, {}, fetchFn);
	},
	deleteAttachment(fetchFn: FetchFn, path: string, etag: string) {
		const clean = path.replace(/^\/+/, '');
		return request<AttachmentDeleteResult>(
			`/api/v1/attachments/${encodeVaultPath(clean)}`,
			{ method: 'DELETE', headers: { 'If-Match': etag } },
			fetchFn
		);
	},
	listWhiteboards(fetchFn: FetchFn = fetch) {
		return request<WhiteboardList>('/api/v1/whiteboards', {}, fetchFn);
	},
	createWhiteboard(fetchFn: FetchFn, path: string) {
		return request<WhiteboardSummary>(
			'/api/v1/whiteboards',
			{ method: 'POST', body: JSON.stringify({ path }) },
			fetchFn
		);
	},
	moveWhiteboard(fetchFn: FetchFn, path: string, newPath: string, rewriteLinks = true) {
		return request<WhiteboardMoveResult>(
			'/api/v1/whiteboards/move',
			{
				method: 'POST',
				body: JSON.stringify({ path, new_path: newPath, rewrite_links: rewriteLinks })
			},
			fetchFn
		);
	},
	async getWhiteboard(fetchFn: FetchFn, path: string): Promise<Whiteboard> {
		const clean = path.replace(/^\/+/, '');
		const response = await send(`/api/v1/whiteboards/${encodeVaultPath(clean)}`, {}, fetchFn);
		return {
			path: clean,
			etag: response.headers.get('ETag') ?? '',
			scene: (await response.json()) as WhiteboardScene
		};
	},
	async updateWhiteboard(
		fetchFn: FetchFn,
		path: string,
		scene: WhiteboardScene,
		etag: string
	): Promise<Whiteboard> {
		const clean = path.replace(/^\/+/, '');
		const response = await send(
			`/api/v1/whiteboards/${encodeVaultPath(clean)}`,
			{
				method: 'PUT',
				body: JSON.stringify(scene),
				headers: { 'If-Match': etag }
			},
			fetchFn
		);
		return {
			path: clean,
			etag: response.headers.get('ETag') ?? etag,
			scene: (await response.json()) as WhiteboardScene
		};
	},
	deleteWhiteboard(fetchFn: FetchFn, path: string, etag: string) {
		const clean = path.replace(/^\/+/, '');
		return request<DeleteResult>(
			`/api/v1/whiteboards/${encodeVaultPath(clean)}`,
			{ method: 'DELETE', headers: { 'If-Match': etag } },
			fetchFn
		);
	},
	listTrash(fetchFn: FetchFn = fetch) {
		return request<TrashList>('/api/v1/trash', {}, fetchFn);
	},
	restoreTrash(fetchFn: FetchFn, name: string, etag: string, path = '') {
		return request<TrashRestoreResult>(
			`/api/v1/trash/${encodeURIComponent(name)}/restore`,
			{
				method: 'POST',
				body: JSON.stringify(path ? { path } : {}),
				headers: { 'If-Match': etag }
			},
			fetchFn
		);
	},
	purgeTrash(fetchFn: FetchFn, name: string, etag: string) {
		return request<TrashPurgeResult>(
			`/api/v1/trash/${encodeURIComponent(name)}`,
			{ method: 'DELETE', headers: { 'If-Match': etag } },
			fetchFn
		);
	},
	tree(fetchFn: FetchFn = fetch, depth = 6) {
		return request<TreeResponse>(`/api/v1/tree?depth=${depth}`, {}, fetchFn);
	},
	listTokens(fetchFn: FetchFn = fetch) {
		return request<TokenList>('/api/v1/tokens', {}, fetchFn);
	},
	createToken(fetchFn: FetchFn, name: string) {
		return request<IssuedToken>(
			'/api/v1/tokens',
			{ method: 'POST', body: JSON.stringify({ name }) },
			fetchFn
		);
	},
	revokeToken(fetchFn: FetchFn, id: string) {
		return request<void>(`/api/v1/tokens/${encodeURIComponent(id)}`, { method: 'DELETE' }, fetchFn);
	},
	getSettings(fetchFn: FetchFn = fetch) {
		return request<InstanceSettings>('/api/v1/settings', {}, fetchFn);
	},
	updateSettings(fetchFn: FetchFn, publicUrl: string) {
		return request<InstanceSettings>(
			'/api/v1/settings',
			{ method: 'PATCH', body: JSON.stringify({ public_url: publicUrl }) },
			fetchFn
		);
	},
	renameInstance(fetchFn: FetchFn, instanceName: string) {
		return request<InstanceSettings>(
			'/api/v1/settings',
			{ method: 'PATCH', body: JSON.stringify({ instance_name: instanceName }) },
			fetchFn
		);
	},
	validateServer(fetchFn: FetchFn, url: string) {
		return request<ProbeResult>(
			'/api/v1/settings/validate',
			{ method: 'POST', body: JSON.stringify({ url }) },
			fetchFn
		);
	},
	getPrefs(fetchFn: FetchFn = fetch) {
		return request<UserPrefs>('/api/v1/prefs', {}, fetchFn);
	},
	updatePrefs(fetchFn: FetchFn, theme: UserPrefs['theme']) {
		return request<UserPrefs>(
			'/api/v1/prefs',
			{ method: 'PATCH', body: JSON.stringify({ theme }) },
			fetchFn
		);
	},
	previewCLILogin(fetchFn: FetchFn, id: string) {
		return request<CLILoginPreview>(
			`/api/v1/cli/login/${encodeURIComponent(id)}/preview`,
			{},
			fetchFn
		);
	},
	approveCLILogin(fetchFn: FetchFn, id: string, deviceName: string) {
		return request<CLILoginApproval>(
			`/api/v1/cli/login/${encodeURIComponent(id)}/approve`,
			{ method: 'POST', body: JSON.stringify({ device_name: deviceName }) },
			fetchFn
		);
	},
	denyCLILogin(fetchFn: FetchFn, id: string) {
		return request<{ status: string }>(
			`/api/v1/cli/login/${encodeURIComponent(id)}/deny`,
			{ method: 'POST', body: JSON.stringify({}) },
			fetchFn
		);
	},
	resolveCLILogin(fetchFn: FetchFn, userCode: string) {
		return request<CLILoginPreview>(
			'/api/v1/cli/login/resolve',
			{ method: 'POST', body: JSON.stringify({ user_code: userCode }) },
			fetchFn
		);
	}
};

export function noteHref(path: string): string {
	return '/n/' + path.split('/').map(encodeURIComponent).join('/');
}

export function fileHref(path: string): string {
	return '/api/v1/files/' + path.split('/').map(encodeURIComponent).join('/');
}

export function whiteboardHref(path: string): string {
	return '/w/' + path.replace(/^\/+/, '').split('/').map(encodeURIComponent).join('/');
}

function encodeVaultPath(path: string): string {
	return path.split('/').map(encodeURIComponent).join('/');
}

export function formatDate(value: string | number): string {
	const date = typeof value === 'number' ? new Date(value * 1000) : new Date(value);
	if (Number.isNaN(date.getTime())) return '';
	return date.toLocaleDateString(undefined, {
		year: 'numeric',
		month: 'short',
		day: 'numeric'
	});
}
