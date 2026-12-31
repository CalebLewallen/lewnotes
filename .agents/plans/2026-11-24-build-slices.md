# Build plan: lewnotes in slices

**Status:** active · **Started:** 2026-11-24 · **Spec:** [`../../lewnotes-spec.md`](../../lewnotes-spec.md)

Goal of this plan: reach a testable vertical slice fast — **auth and notes in `lewnotes-core`, then the web UI on top of them** — before widening scope to todos, whiteboards, and release hardening. (The TUI was deferred on 2026-12-28 and is out of scope for v1.)

## How to use this plan

- One slice per working session where possible. A slice is a coherent, shippable increment, not a checklist of files.
- A slice is **done** only when its "Done when" checks pass. Compiling is not done.
- At the start of a slice: read its entry, load the relevant skills, and confirm open decisions.
- At the end: mark the status table, append a walkthrough in `.agents/walkthroughs/`, and update the spec if a decision changed.
- If a slice needs more than two sessions, split it and record the split here rather than stretching it.

## Slice map

| Slice | Name | Depends on | Status |
|---|---|---|---|
| S0 | Scaffold, skills, and repo | — | ✅ done |
| S1 | Core plumbing: config, vault FS, SQLite, scan | S0 | ✅ done |
| S2 | Auth in core | S1 | ✅ done |
| S3 | Notes in core: CRUD, links, search, SSE | S2 | ✅ done |
| S4a | Web UI: login + read-only browsing | S3 | ✅ done |
| S4b | Web UI: editor, palette, conflicts, SPA embed | S4a | 🟡 code complete · manual UI pass pending |
| S4c | Web UI: immersive live editor + file-manager sidebar | S4b | 🟡 code complete · manual UI pass pending |
| S4d | Web UI: mandatory shadcn-svelte refactor | S4c | 🟡 code complete · manual UI pass pending |
| S4e | Web UI: command palette actions | S4d | 🟡 code complete · manual UI pass pending |
| S5 | CLI + agent surface | S3 (S2 for login) | 🟡 code complete · non-auth live CLI smoke passes |
| S5b | Frictionless CLI login handoff | S5 | 🟡 code complete · live CLI check passed · manual browser pass pending · [spec](2026-11-25-cli-login-handoff.md) |
| S6 | Attachments end to end | S3, S4 | 🟡 code complete · server/CLI/web tests pass · manual browser pass pending · [plan](2026-12-26-s6-s7-completion.md) |
| S7 | Todos | S3 | 🟡 code complete · server/CLI/web tests pass · manual browser pass pending · [plan](2026-12-26-s6-s7-completion.md) |
| S8 | Whiteboards | S3, S4 | 🟡 code complete · server/CLI/web tests pass · manual browser pass pending · [plan](2026-12-28-s8-whiteboards.md) |
| S9 | TUI | S3, S5 | ⏸ deferred · out of scope for v1 |
| S10 | Docker, CI, release | S4+ | 🟡 code complete · first tagged release pending · [plan](2026-12-31-s10-install-release.md) |

Rationale for the order: auth has to exist before any UI can be tested realistically; notes are the narrowest full vertical (disk → index → HTTP → UI); S4 is the first point where the product is genuinely usable; everything after that is additive and can be reordered freely.

---

## S0 — Scaffold, skills, repo ✅

**Delivered**

- `go.work` with `server/` and `cli/` modules; stdlib-only `lewnotes-core` serving `GET /api/v1/health`, problem+json 404s, request logging, panic recovery, graceful shutdown, `-healthcheck` for containers.
- `cli/client` with a health call + tests; `lewnotes` binary with `version`, `help`, `--json`, and a JSON command catalogue seed.
- `web/` SvelteKit 3 / Svelte 5 minimal TS app, Tailwind 4 wired, static-adapter SPA config, dev proxy `/api → :8080`, status page that pings health.
- `docker/Dockerfile` (distroless, non-root, healthcheck) and `docker/docker-compose.yml`.
- `AGENTS.md`, `.agents/rules/*` (5 rules), `.agents/plans/` (this file), `.agents/skills/` (12 skills installed: Svelte 5/Kit, Go, shadcn).
- Git initialized; public GitHub repo.

**Verified:** `go build ./...`, `go vet ./...`, `go test ./...` (server, cli); `npm run check`, `npm run build` (web).

---

## S1 — Core plumbing: config, vault, SQLite, scan ✅

**Delivered 2026-11-24:** `config` (TOML + `LEWNOTES_*` + source-named validation errors), `vault` (path/symlink safety, atomic serialized writes, ignored walks), `markdown` (surgical frontmatter `id:` insertion/replacement, ULID validation, title/excerpt extraction), embedded `migrations/0001_init.sql` (notes, links, tags, meta, FTS5), `index` (upsert, tags, FTS, meta, scan status), and the scanner (incremental diffing, ID assignment, duplicate reassignment, stale removal), wired into `lewnotes-core` with a startup scan plus `GET/POST /api/v1/index/{status,rescan}`. Verified with unit tests and a live vault run including DB deletion and rescan.

**Goal:** a server that can own a vault directory, assign stable IDs, and index notes into SQLite — with no auth and no notes API yet.

**Tasks**

1. `internal/config`: TOML loading (`github.com/pelletier/go-toml/v2`) + `LEWNOTES_*` env overrides + validation that names the offending key and its source. Wire every key in `lewnotes.example.toml`.
2. `internal/vault`: path resolution (relative, cleaned, symlink-escape guard), `Read`/`WriteAtomic`/`Stat`/`List`/`Walk`, ignore globs, per-path mutex. Table tests for traversal (`../`, absolute, symlink out, reserved `.lewnotes/`).
3. `internal/markdown`: frontmatter read + **surgical `id:` insertion**; frontmatter parse via `gopkg.in/yaml.v3` into a generic map; title derivation. Golden tests: no frontmatter, existing block, CRLF, malformed block, duplicate `id`.
4. `internal/index`: `modernc.org/sqlite`, DSN pragmas, `database/sql` with one writable connection, migration runner on `PRAGMA user_version`, `migrations/0001_init.sql` (notes, links, tags, meta, FTS5).
5. `internal/index/scan.go`: walk, ignore, hash, upsert; assign missing IDs during the scan; progress state in `meta`; full vs incremental scan.
6. Routes: `GET /api/v1/index/status`, `POST /api/v1/index/rescan` (still unauthenticated in this slice — accept and note it).

**Done when**

- `cd server && go test ./... && go vet ./...` passes, including path-safety and frontmatter goldens.
- Point the server at a fixture vault: IDs are written to every `.md`, `GET /api/v1/index/status` reports counts, `POST /index/rescan` is idempotent.
- Delete the DB, restart, rescan: note IDs and paths are identical.

**Notes/risks**

- Frontmatter insertion is the highest-risk code in the slice; write it character-first with tests before wiring the scanner.
- Do not store absolute paths in SQLite. Store vault-relative POSIX paths.

---

## S2 — Auth in core ✅

**Delivered 2026-11-24:** `0002_auth.sql` (users, sessions, api_tokens), `internal/auth` (argon2id PHC hashing, `lnt.` token encode/decode, sessions with hashed IDs, device tokens, in-memory rate limiting), default-deny middleware over `/api/v1/*` with CSRF for cookie mutations, and `/auth/{status,setup,login,logout,me,password}` plus `/tokens` CRUD. Verified with race-enabled tests and `server/testdata/scripts/auth.sh` against a live server, including a log scan for leaked secrets.

**Goal:** only a password-holding owner can read or write anything; device tokens exist and are safe.

**Tasks**

1. `migrations/0002_auth.sql`: users, sessions, api_tokens.
2. `internal/auth`: argon2id hashing (`golang.org/x/crypto`), constant-time verify, password policy.
3. Sessions: 32-byte ID, `HttpOnly; Secure; SameSite=Lax` cookie, sliding 30-day expiry, store user agent + IP, revoke on logout/password change.
4. CSRF: double-submit token for cookie-authenticated state-changing requests; reject mismatches with `403`.
5. Middleware: require auth on every `/api/v1/*` except the documented allowlist; attach principal to context.
6. Device tokens: `lnt.<base64url(server_url)>.<ulid>.<secret>` encode/decode in `internal/auth/token.go`; store `sha256(secret)` + display prefix; list/revoke endpoints; `last_used_at` throttled updates.
7. Rate limiting: in-memory per-IP limiter for login (5/min, backoff), token verification (30/min), general (600/min/token).
8. Routes: `/auth/status`, `/auth/setup`, `/auth/login`, `/auth/logout`, `/auth/me`, `/auth/password`, `/tokens` (GET/POST/DELETE).
9. **Decide** token scopes (spec §18.1). Recommended v1: single full-access scope, field reserved in schema, documented.

**Done when**

- `go test -race ./...` passes, covering: setup race (two concurrent setups → one user), login/logout, CSRF rejection, token round-trip + tampered token, revoked token rejected, rate-limit trip, and "no secret in log output".
- `curl` script (`server/testdata/scripts/auth.sh`) walks setup → login → cookie-authed `index/status` → token creation → bearer-authed call.

**Notes/risks**

- Token format embeds the URL; keep encode/decode in one tested package so CLI and server cannot drift.
- Cookie `Secure` must be configurable for localhost dev; document it.

---

## S3 — Notes in core: CRUD, links, search, SSE ✅

**Delivered 2026-11-24:** `0003_links.sql` (line numbers, ambiguity candidates, reverse indexes), `internal/links` (parse/alias/fragment/embed, exact → unique suffix → unresolved/ambiguous), `internal/notes` (create/read/list/update/patch/move/delete, ETags and `If-Match`, trash, tree, raw files, rewrite-on-rename), index queries and link indexing in the scanner, `internal/search` grammar + FTS5 with title boost and snippets, `internal/events` ring buffer/replay/resync, all note/tree/file/search/events/meta routes, and a hand-written OpenAPI document whose route coverage is tested. Verified with unit/API tests, `go test -race ./...`, and a live `notes.sh` smoke. Web UI consumes this API in S4a.

**Goal:** the full notes API the web UI will consume, tested without a browser.

**Tasks**

1. `internal/notes`: create/read/update/patch/move/delete(soft), ETag = `sha256(content)`, `If-Match` enforcement (`428`/`412`), atomic writes through `vault`.
2. Routes: `GET/POST /notes`, `GET /notes/{id}`, `GET /notes/by-path`, `PUT/PATCH/DELETE /notes/{id}`, `POST /notes/{id}/move`, `GET /notes/{id}/links|backlinks`, `GET /tree`, `GET /files/{path}`.
3. `internal/links`: parser (wikilinks, aliases, fragments, embeds), resolver (exact → shortest unique suffix → unresolved/ambiguous), reverse index on write, rewrite-on-rename.
4. `internal/search`: query grammar → FTS5 (`bm25`, title boost), typed results (note/todo/attachment), snippets with highlight spans.
5. `internal/events`: SSE hub, ring buffer (1000), `Last-Event-ID` replay, heartbeat, `origin` from `X-Lewnotes-Client`; emit on every mutation.
6. API contract: **decision:** hand-written `server/internal/api/openapi.json`, embedded and served at `/api/v1/openapi.json`. A Go test compares it against the route table, so a new route cannot ship undocumented. Recorded in spec §10.1.
7. Regenerate `cli/client` types from the spec (deferred to S5); the S4a web client is a small typed `fetch` wrapper.

**Done when**

- Tests: link resolution table (case, suffixes, ambiguity, ghosts), rename rewrites inbound links and reports counts, stale `If-Match` → `412` with no file change, search grammar operators, SSE replay from `Last-Event-ID`.
- Rebuild test: delete DB → rescan → `GET /notes` and search results are identical.
- `openapi.json` validates and covers every route.

**Notes/risks**

- Move+rewrite is multi-file: define partial-failure semantics now (move wins, warnings returned) and test it.
- Keep the mutation path single-entry so events and index updates cannot be forgotten.

---

## S4 — Web UI on the notes API (first usable build)

**Goal:** sign in from a browser, browse/edit/search notes with links and backlinks, and handle conflicts. This is where manual testing starts.

**S4a delivered 2026-11-24 (steering stop):** `DESIGN.md`; hand-built primitives on the design tokens instead of the shadcn CLI; typed API wrapper with credentials, CSRF, and problem+json errors; `/setup`, `/login`, guarded app shell with sidebar tree/filter and mobile drawer; read-only `/n/<path>` with sanitized markdown, API-resolved wikilinks, unresolved-link list, and backlinks; recent-note list; logout. Verified `npm run check`, `npm run build`, and a live dev-proxy/API smoke. Tasks 1, 3, 4, 10 and the read half of task 5 are done; the rest is S4b.

**S4b implemented 2026-11-24 (manual browser acceptance pending):** autosaving editor with `If-Match` and conflict diff (reload/overwrite), native create/rename dialogs, ghost-link creation from the reader, ⌘K search palette with snippets, SSE shell/tree/open-note refresh, and `go:embed` of the SPA served from `/`. Added `scripts/build-web.sh`, webui handler tests, and live smoke coverage for ghost creation + rename rewriting. Generated clients remain deferred to S5 per spec §10.1; the typed fetch wrapper was extended by hand.

**Tasks**

1. **Write `DESIGN.md` first** (spec §12.4): tokens, type scale, spacing, dark theme, component inventory, keyboard map, wireframes, mobile breakpoint.
2. shadcn-svelte init: `components.json`, `src/lib/components/ui`, theme variables mapped to the DESIGN.md tokens, `utils.ts`.
3. API layer: generated types from `openapi.json`, one `fetch` wrapper (credentials + CSRF header + problem+json parsing), typed errors for 401/412.
4. Auth screens: `/setup`, `/login`; route guard that checks `/auth/status` + `/auth/me`; logout.
5. Notes: sidebar tree (`/tree`), note route `/n/<path>`, textarea editor + preview (remark/rehype + wikilink/embed plugin), autosave with ETag, explicit save, unsaved indicator.
6. Backlinks panel, outgoing links, ghost-link create, rename dialog (with link-rewrite count toast).
7. ⌘K search palette with typed results and highlighting; result navigation.
8. Conflict UX: `412` → diff panel (reload / overwrite), never silent merge.
9. SSE subscription: refresh tree/search, reload open note when clean, banner when dirty.
10. Mobile-tolerant layout: drawer sidebar, full-width editor, capture button.

**Done when**

- Manual script passes against a real server: setup → login → create note → edit → add `[[link]]` → create ghost → see backlink → rename note → link updated → two-tab conflict shows diff → search finds body text → refresh keeps session.
- `npm run check && npm run build` passes; built SPA is served by `lewnotes-core` from `/` (embed the static build with `go:embed` in this slice).
- Works at 390px width without horizontal scrolling.

**S4b verification note:** `npm run check`, the embedded build, Go tests, and the live API/SPA smoke pass. The click-through script (editor, dialogs, two-tab conflict, 390px) still needs a real browser; this environment has none, so the slice stays code-complete until that manual pass.

**S4c implemented 2026-11-24 (manual browser acceptance pending):** replaced the textarea + Write/Preview toggle with an always-editable CodeMirror live markdown surface. The title, tags, and other frontmatter attributes are now structured controls; title edits save and then rename the file to a matching sanitized name. The sidebar gained per-folder inline note/folder creation and inline rename; the large New note button and path-editing dialog are gone. Added `POST /api/v1/dirs` and `POST /api/v1/dirs/move`, OpenAPI entries, Go service/API tests, `tree.changed` SSE, and full-path link rewriting on folder moves. Follow-up polish adds GFM table rendering, inline `#tag` styling, fenced-code syntax highlighting, `[[` note completion from the live tree, a viewport-filling editor, and cursor placement from blank areas. Verified `npm run check`, `npm run build`, helper and decoration-builder tests, Go tests/vet, and the live API/SPA smoke. Manual browser checks remain: live markdown/hiding rules, title rename, properties popover, inline create/rename, two-tab conflict, and 390px.

**S4e implemented 2026-11-25 (manual browser acceptance pending):** the `Command.Dialog` palette now runs sidebar actions as well as search. New note/folder and rename use stepped command lists: choose a parent or target, then type the name and press `Enter`. Added `All notes` and `Sign out`, a one-step `Back` item, and stale-search invalidation when the step or query changes. Reuses the existing notes/dirs endpoints, path helpers, tree refresh, link-rewrite toasts, and current-route updates. Verified `npm run check` and the embedded build; manual keyboard/browser checks remain pending. Plan and walkthrough: `.agents/plans/2026-11-25-command-palette-actions.md`, `.agents/walkthroughs/2026-11-25-command-palette-actions.md`.

**Notes/risks**

- **Superseded in S4c:** the S4b textarea decision was replaced by the always-editable CodeMirror live surface. S4b's editor checks now apply to S4c.
- The live layer intentionally keeps markdown as the source of truth; tables and some rich constructs may still read as source. Do not add a second content model for the editor.
- If shadcn-svelte's CLI fights SvelteKit 3, hand-vendor the primitives needed (button, dialog, input, command, toast) and note it.

---

## S5 — CLI + agent surface

**Goal:** a human and an LLM can do everything S3/S4 can from a terminal.

**Delivered 2026-11-25:** `cli/internal/config` (TOML, 0600, env overrides), a full `cli/client` (typed notes/search/index/auth endpoints, problem+json errors, token decode, ETag writes), `login`/`logout`/`whoami`, `config get|set`, the complete `note *` group, `search`, `index status|rescan`, `skills print|install`, and bash/zsh/fish completions. Every command has the `{ok,data,warnings,error}` envelope, `--json=lines`, documented exit codes, and a generated `--help --json` catalogue. Added the §11.5 web token page (`/settings/tokens`) because the CLI login flow needs a place to mint a token. The `lewnotes-cli` skill ships embedded and can install itself.

**Tasks**

1. `internal/config` for CLI: `~/.config/lewnotes/config.toml` (0600), `LEWNOTES_SERVER`/`LEWNOTES_TOKEN` overrides, `--keyring` optional.
2. `lewnotes login`: interactive walkthrough exactly as spec §11.4 (URL probe → browser instructions → masked paste → decode + verify → store), plus `--server … --token-stdin --json` non-interactive path.
3. Commands: `logout`, `whoami`, `config get|set`, `note list|show|new|append|edit|rm|mv|links|backlinks`, `search`, `index status|rescan`.
4. Ref resolution (id → path → unique suffix → unique title; ambiguity exits 3) and `$EDITOR` round-trip with ETag.
5. `--json` envelope everywhere (stable `{ok, data, warnings, error}`), `--json=lines` for lists, documented exit codes.
6. `--help --json` complete: per-command args/flags/types/defaults/required, output keys, examples, read-only vs mutating.
7. Ship the `lewnotes-cli` skill; `lewnotes skills print|install --dir .agents/skills`.
8. Shell completion for bash/zsh/fish.

**Done when**

- Golden tests for JSON output of every read-only command.
- Non-interactive login works against `httptest` and stores/reads credentials correctly.
- A shell-script "agent simulation" completes: login (env token) → search → append to note → verify with `note show --json` → conflict path returns exit 5.
- `lewnotes --help --json | jq` fully describes the CLI with no undocumented commands.

---

## S5b — Frictionless CLI login handoff

**Goal:** `lewnotes login` needs no typed secret and no clipboard: the CLI registers a login request,
the owner approves it in the web app, and the CLI receives an encrypted, single-use handoff containing
the server origin and the device token.

**Spec:** [`2026-11-25-cli-login-handoff.md`](2026-11-25-cli-login-handoff.md). That document is the
build contract: handoff crypto (`lnh1.` envelope encrypted to an ephemeral CLI X25519 key), the
loopback and device-code flows, the `/cli/authorize` + `/cli` + `/settings/instance` pages, endpoints,
migration `0004`, tests, and acceptance list.

**Key call:** the payload is encrypted to a per-login ephemeral CLI keypair. A key compiled into the
binary is rejected — anyone with the binary could decrypt captured handoffs just as easily.

**Implemented 2026-11-25:** migration `0004` (`settings`, `cli_login_requests`), `lnh1.` handoff crypto
(X25519 + HKDF-SHA256 + AES-256-GCM with request/origin AAD), `internal/clilogin` (create/approve/deny/
resolve/consume/cancel/sweep with hashed state and Crockford user codes), `/api/v1/settings` +
`/api/v1/settings/validate`, the full `/api/v1/cli/login` surface, `/settings/instance`, `/cli`, and
`/cli/authorize`, and a rewritten `lewnotes login` with loopback and `--no-browser` device-code flows.
`app.connect` now derives the origin from a bare `LEWNOTES_TOKEN`. Verified with server/CLI unit tests,
`go vet`, `npm run check`, `npm run build`, and a live end-to-end run of both flows (code → approve →
encrypted handoff → 0600 config → `whoami`, loopback callback page, and denial). Manual browser pass on
the three new pages remains.

**Done when** the spec's §10 checklist passes. The existing paste, `--token-stdin`, and
`LEWNOTES_TOKEN` paths must keep working; this slice adds a path, it does not remove one.

---

## S6 — Attachments end to end

**Goal:** paste/drop an image in the browser or upload from the CLI and get a working embed.

**Delivered 2026-12-23 (API + CLI):** `internal/attachments` multipart uploads with size/MIME/name validation, collision suffixes and hashed naming, `POST/GET /api/v1/attachments` with orphan detection via the links index, and `lewnotes attach` / `attach list [--orphaned]` with catalog and tests. Plan/walkthrough: [cli attach/todos](2026-12-23-cli-attach-todos.md).

**Delivered 2026-12-26 (completion):** migration `0005_attachments_todos.sql` adds the `attachments` metadata table; uploads upsert metadata and list from the index, and scanner post-scan hooks (`attachments.Service.SyncIndex`) rebuild missing rows and orphan state after a database loss. The web editor uploads pasted/dropped files, inserts the returned markdown at the caret, shows a drag overlay and `Uploading…` state, and reports failures in a dismissible `Alert`. Plan/walkthrough: [S6/S7 completion](2026-12-26-s6-s7-completion.md). Manual browser pass is still owned by the owner.

**Tasks:** multipart upload endpoint with limits + MIME allowlist + collision handling; `GET /files/{path}` serving with ETag/caching; attachment index + orphan query; CLI `attach`; web editor paste/drop handler inserting the returned markdown; size/type error UI.

**Done when:** upload via curl and via browser both produce a note embed that renders; oversized file → `413` with a useful message; deleting a note leaves its attachment (and the orphan report lists it).

---

## S7 — Todos

**Goal:** `todo.txt` in designated files, readable and mutable from API, web, and CLI — without corrupting lines.

**Delivered 2026-12-23 (API + CLI):** `internal/todos` byte-faithful parser/serializer with round-trip and mutation goldens, file-backed `GET/POST/PATCH /api/v1/todos`, `POST /todos/move`, `GET /todos/{projects,contexts}`, `If-Match` + line-hash `409` conflicts, OpenAPI entries, and `lewnotes todo list|add|done|undone|edit|projects|contexts` with catalog, skill, and tests. Plan/walkthrough: [cli attach/todos](2026-12-23-cli-attach-todos.md).

**Delivered 2026-12-26 (completion):** `todos`, `todo_tokens`, and `todos_fts` tables plus note-write/move/delete hooks keep todo rows current; scanner post-scan hooks (`todos.Service.SyncIndex`) rebuild from files after database loss. `GET /api/v1/search` understands `todo:open|done|overdue`, `project:`, and `context:` (with negation) and returns typed todo hits (`line`, `line_hash`, `raw`, `fields`); OpenAPI and CLI client/skill/catalog cover the new shape. Web `/todos` adds filters, quick add, inline complete/reopen with `line_hash` + ETag conflicts, source-line links, SSE refresh, sidebar/palette navigation, and Vitest coverage. Plan/walkthrough: [S6/S7 completion](2026-12-26-s6-s7-completion.md). Manual browser pass is still owned by the owner.

**Tasks:** `internal/todos` parser/serializer with token spans and golden corpus; todo tables + migration; `GET/POST/PATCH /todos`, projects/contexts; `todo:` search filters; CLI `todo *`; web `/todos` views (project/context/priority/due, inline complete); line-hash conflict handling.

**UI rework 2026-12-26:** `/todos` gained a one-line/multi-field add toggle, task-input refocus after Enter, checkboxes replaced by a far-right Mark Done/Reopen button, and a row-click detail dialog (label/priority/due/projects/contexts). Plan/walkthrough: [todos UI rework](2026-12-26-todos-ui-rework.md), [walkthrough](../walkthroughs/2026-12-26-todos-ui-rework.md).

**Relationships 2026-12-28:** notes are the universal long-form entity; a note becomes a project via frontmatter `project: <key>`, and todo `+key` tokens resolve to it. Todos link their task note with `note:<id-or-path>` metadata (`PATCH set.note`); `GET /projects` lists project notes with counts. API returns resolved `links.projects[]`/`links.note`. CLI adds `--note`, `todo edit --note/--clear-note`, and `project list`. Web shows linked project/note chips, edits the note ref, filters via `?project=`, and links project notes to their tasks. Plan/walkthrough: [note-todo projects](2026-12-28-note-todo-projects.md), [walkthrough](../walkthroughs/2026-12-28-note-todo-projects.md).

**Done when:** todo.txt community-spec examples round-trip byte-identically; toggling done changes only prefix/priority; stale line hash → `409` with candidates; web and CLI both mutate the same line and the other sees it via SSE.

---

## S8 — Whiteboards

**Goal:** `.excalidraw` files stored, rendered inline, and editable.

**Delivered 2026-12-28:** `internal/boards` with path/scene validation, canonical create, list, atomic updates, ETag/`If-Match`, `whiteboard.updated` events, and scanner index sync; migration `0006_whiteboards.sql` and `GET/POST /api/v1/whiteboards`, `GET/PUT/DELETE /api/v1/whiteboards/{path...}` with OpenAPI entries (`DELETE` soft-deletes with `If-Match`); CLI `client` board methods plus `board list|new|show|replace|mv|rm`, catalogue, completion, skill, and goldens; web lazy-loaded Excalidraw (self-hosted fonts) with read-only inline embeds in the live editor, `/w/<path>` editor with 1.5 s debounced `If-Match` saves and conflict reload/overwrite, sidebar board links, and SSE refresh. Plan: [S8 whiteboards](2026-12-28-s8-whiteboards.md).

**Tasks:** `internal/boards` validation + storage; path-addressed `GET/POST /whiteboards` and `GET/PUT /whiteboards/{path...}` with ETag; index element counts and file metadata; web inline read-only render (lazy-loaded `@excalidraw/excalidraw`) + `/w/<path>` editor with debounced save; `![[file.excalidraw]]` embed in preview; CLI `board list|new|show|replace|mv|rm`.

**Done when:** a fixture scene loads, edits persist, reopening shows changes, and a note embedding the drawing renders a preview. Server/CLI/web automated checks pass; manual browser acceptance remains with the owner.

---

## S9 — TUI (deferred, out of scope for v1)

The TUI was moved out of scope on 2026-12-28 after S7. It may return later, but it is not part of the current v1 build plan and should not be started under this plan. If reopened, the original sketch (Bubble Tea app, sidebar tree + fuzzy finder, editor pane with `If-Match` saves, preview toggle, backlinks, todo pane, search, conflict modal, keymaps, theme) is preserved in git history.

---

## S10 — Docker, CI, release

**Goal:** one-command deploy and a reproducible release.

**Tasks:** extend Dockerfile to build and embed the web SPA (multi-stage node → Go → distroless); compose with vault volume + healthcheck; GitHub Actions (Go test/vet/lint, web check/build, OpenAPI drift check, image build); version injection via ldflags/tags; backup/restore docs; security headers/CSP on the SPA; rate-limit and proxy docs.

**Delivered 2026-12-31:** multi-stage `node:22 → golang:1.26 → distroless` Dockerfile builds the SPA from source and embeds it; `docker/docker-compose.yml` pulls the published GHCR image with a named `lewnotes-data` volume (`docker-compose.dev.yml` builds locally). Added `server.web` / `LEWNOTES_WEB` / `-no-web` API-only mode, CSP and frame-denial headers, headless `POST /auth/setup` device-token issuance, CLI `setup` + `token list|create|revoke`, security/OpenAPI tests, and `scripts/install.sh` with checksum verification and interactive agent skill selection (`.agents`, `.claude`, `.gemini/config`, `.aider-desk`). Added `.github/workflows/ci.yml` and tag-driven `release.yml` for static CLI archives/checksums and multi-arch GHCR images. Plan/walkthrough: [S10 install/release](2026-12-31-s10-install-release.md). Local Docker image build could not run on the dev host (Docker socket permission denied); workflows and release tag are not yet exercised.

**Done when:** `docker compose up` on a clean machine → setup → notes → CLI login works over the mapped port; CI is green on a fresh clone; `latest` + `vX.Y.Z` images publish multi-arch.

---

## Testing strategy (all slices)

| Layer | Tool | Rule |
|---|---|---|
| Pure logic (formats, links, grammar) | Go table tests + golden files | No I/O; corpus of real-world odd inputs |
| Storage/index | Go tests over `t.TempDir()` vaults + SQLite | Always include the delete-DB-and-rescan equivalence test |
| HTTP | `httptest` + real router | Auth, status codes, problem+json, ETags |
| Web | `svelte-check` + targeted component tests | Manual script per slice; Playwright only once S4 is stable |
| CLI | Golden JSON + `httptest` server | Exit codes are part of the contract |

## Risk register

| Risk | Where | Mitigation |
|---|---|---|
| Frontmatter/todo.txt corruption | S1, S7 | Surgical edits + byte-identical round-trip goldens before wiring |
| Link rewrite data loss on rename | S3 | Single mutation entry point, warnings surfaced, test partial failure |
| SvelteKit 3 / shadcn-svelte mismatch | S4 | Vendor the few primitives needed; don't block on CLI generators |
| OpenAPI drift | S3+ | Generate from handlers or fail CI on stale spec |
| Auth bypass on a new route | S2+ | Middleware default-deny + a test that enumerates routes |
| Token leakage via logs | S2, S5 | Rule + test asserting secrets never appear in log output |
| Scope creep into todos/whiteboards before S4 | all | Slice map is the gate; new ideas go to the spec's open questions |

## Next action

S10 Docker, CI, and release is code-complete: server/CLI/web tests, the installer smoke, and compose config validation pass. Remaining: build/run the image on a Docker-capable host, push the first `v*` tag to exercise `.github/workflows/release.yml`, and complete the owner's manual browser acceptance for S4–S8. S9 (TUI) remains deferred and out of scope for v1.
