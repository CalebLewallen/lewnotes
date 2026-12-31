# Walkthrough: S6/S7 completion

**Date:** 2026-12-26 · **Plan:** [S6/S7 completion](../plans/2026-12-26-s6-s7-completion.md) · **Spec:** §8.1, §8.3, §9.3, §10.4, §10.5, §12.2

## What changed

- **Schema/index:** `server/migrations/0005_attachments_todos.sql` adds
  `attachments`, `todos`, `todo_tokens`, and `todos_fts`. `internal/index`
  stores/upserts attachment metadata and replaces/searches todo rows (status,
  overdue, project/context with negation, FTS text/snippets, pagination).
- **Rebuild + hooks:** `index.Scanner` runs `PostScanFunc` hooks after every
  scan (main and `testEnv` wire `attachments.SyncIndex` and `todos.SyncIndex`).
  `notes.Service` gained a `FileIndexer` hook list invoked from reindex, move,
  move-dir, and delete paths; `todos.Service` registers itself and exposes
  `IndexFile`/`RemoveFile`/`SyncIndex`. Deleting the DB and rescanning restores
  attachment/todo rows and orphan flags; a fresh service also rebuilds missing
  rows.
- **Search/API:** `internal/search` parses `todo:open|done|overdue`,
  `project:v`, and `context:v` with negation and enters todo mode when any are
  present. `GET /api/v1/search` returns typed todo hits (`type: "todo"`, no
  `id`, plus `line`, `line_hash`, `raw`, `fields`) with note-search pagination;
  incompatible mixed filters return `400 invalid_query`. OpenAPI documents the
  grammar, hit fields, and `TodoFields` schema.
- **CLI:** `client.SearchHit` carries todo fields; human search prints
  `path:line`; catalog/help/skill mention todo search filters and typed hits.
  Added fake-server tests for todo search JSON and human output; refreshed
  golden outputs for `help`, `skills-print`, and completion.
- **Web API/editor:** `api.ts` adds todo/attachment types and methods
  (`listTodos`, `addTodo`, `patchTodo`, `todoProjects`, `todoContexts`,
  `uploadAttachment`). The editor handles clipboard-file paste and file drops,
  calls upload, inserts the returned markdown on its own line at the caret/drop
  position, and shows a drag overlay. The note page shows an `Uploading…` badge,
  an upload-error `Alert`, updated helper copy, and replaces the stale
  unresolved-embed message.
- **Web `/todos`:** new route with status/project/context/priority/due-before
  filters, quick add, inline complete/reopen (refetches note ETag, sends
  `line_hash`, handles `409`/`412`), due highlighting, source-line links,
  SSE refresh (`todo.*`, note/tree changes, rescan/resync), sidebar current
  link, and palette action/navigation. `live.svelte.ts` subscribes to todo and
  `attachment.created` events.
- **Tests/tooling:** Vitest 5 added with `npm test`
  (`svelte-kit sync && vitest run`), `vitest.config.ts`, and tests for API
  wrappers plus todo/editor helpers. DESIGN.md, this walkthrough, the plan, and
  build-slice statuses updated.

## Verified

- `cd server && gofmt -l . && go vet ./... && go test ./...` — pass. New tests
  cover todo index replace/search (status, overdue, project/context/negation,
  FTS snippets, pagination), attachment rows, scanner-driven attachment/todo
  rebuild after database loss, service mutation hooks including direct note
  edits/moves, API todo search hits/filters/errors/pagination, and attachment
  list-from-index + rebuild via scanner.
- `cd cli && gofmt -l . && go vet ./... && go test ./...` — pass, including
  `TestSearchTodoHits` and refreshed `TestGoldenJSON` outputs.
- `cd web && npm test` — 13 tests pass (API filters/ETag/CSRF/FormData upload,
  error mapping, todo helpers, markdown insertion). `npm run check` — 0 errors
  and 0 warnings. `npm run build` — static build succeeds.
- Live disposable server on `127.0.0.1:18099` with a temp vault/data/config:
  setup → session token → `lewnotes login --token-stdin`; `todo add` created
  `todo.md` line 4; `search 'todo:overdue'` returned one typed todo hit with
  `fields.due` and no `id` (caught and fixed CLI `id,omitempty`); `search
  'todo:open plumber'` returned `<mark>` snippet; `attach --folder notes/kitchen`
  uploaded a PNG and returned `![[attachments/notes/kitchen/sketch.png]]`; `note
  new` embedded it and `attach list --orphaned` became empty; then stopped the
  server, deleted `lewnotes.db*`, restarted (scan reached `idle`), re-ran setup
  and login, and verified `todo:overdue` still returned line 4 and `attach list`
  showed the attachment with `orphaned:false`. The temp directory and process
  were cleaned up; the running `:8080`/`:5173` instances were untouched.

## What we learned

- Derived-index writes belong in services, not `internal/index`: the scanner's
  post-scan hook interface avoids import cycles (`index` cannot import
  `todos`/`attachments`) and still makes DB deletion lossless on the next
  scan.
- Note writes can silently invalidate todo search if todo sync is only wired to
  the todo service; registering `todos.Service` as a `notes.FileIndexer` makes
  `Update`, `Move`, `MoveDir`, and `Delete` keep rows in sync automatically.
- Todo hits have no note ID, so web keys must use `type + path + line`; the
  palette's old `hit.id` key would collide/blank on todo rows.
- Quick add and inline toggle must read the note's ETag first (`GET
  notes/by-path`) because `POST/PATCH /todos` require `If-Match` on existing
  files; a `412`/`409` is recoverable by refreshing rather than retrying the
  stale write.
- SvelteKit 3 sync writes `node_modules/$app/tsconfig.json`; `npm install` can
  prune it, so the test script runs `svelte-kit sync` before Vitest.

## What's next

- Owner manual browser pass: paste/drop a small image into a note (embed
  renders and autosaves), try an unsupported/oversize file (Alert), open
  `/todos`, filter, quick-add, toggle complete, and verify a CLI/API edit shows
  up via SSE.
- Then proceed to S8 whiteboards. Deferred: generic `has:attachment` search,
  optional CLI `todo move`, mobile capture/swipe gestures.
