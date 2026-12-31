# Walkthrough: S8 whiteboards and TUI out of scope

**Date:** 2026-12-28 · **Plan:** [S8 whiteboards](../plans/2026-12-28-s8-whiteboards.md)

## What changed

- **Whiteboards API (spec decision #29):** `.excalidraw` boards are
  path-addressed (no frontmatter ID). Added `GET/POST /api/v1/whiteboards` and
  `GET/PUT /api/v1/whiteboards/{path...}` with strong SHA-256 ETags, mandatory
  `If-Match` on writes, scene validation (`type === "excalidraw"` and an
  `elements` array), a 20 MiB limit, and `whiteboard.updated` SSE events.
- **Server:** `internal/boards` handles path-safe create/read/update/list and
  atomic writes; migration `0006_whiteboards.sql` adds the `whiteboards` metadata
  table (path, element count, content hash, `has_files`, size, mtime);
  `boards.Service.SyncIndex` is a scanner post-scan hook that rebuilds the table
  from files. OpenAPI, router wiring, `GET /api/v1/meta` (`max_whiteboard_bytes`
  and the `whiteboards` feature), and tests were updated.
- **CLI:** `cli/client` gained board list/create/get/update methods;
  `lewnotes board list|new|show` resolves refs by exact path, suffix, or unique
  basename. Added catalogue entries, completion support, skill documentation
  (`cli/skills/lewnotes-cli/SKILL.md`), and golden outputs. Follow-up: added
  `lewnotes board mv <ref> <new-path> [--no-rewrite]` and
  `client.MoveWhiteboard`, wired to `POST /api/v1/whiteboards/move`; updated
  the catalogue, skill, golden `board-mv`, and tests. Shell completions now
  derive both top-level commands and subcommands from the catalogue, so
  `board` completes `list new show replace mv rm`.
  Follow-up: added `lewnotes board replace <ref> (--file PATH | --stdin)
  --etag ETAG` (reuses `UpdateWhiteboard`; a missing `--etag` is usage exit 2,
  stale ETags exit 5) and `DELETE /api/v1/whiteboards/{path...}` +
  `lewnotes board rm <ref> --yes`. The server `boards.Service.Delete` validates
  `If-Match` (428 missing, 412 stale), moves the file to `.lewnotes/trash`, and
  removes the index row; it publishes `whiteboard.updated` (`deleted:true`) and
  `tree.changed` so open editors refresh. OpenAPI, protected-route checks,
  server/client/command tests, goldens, skill, spec, and the live smoke script
  were updated. Follow-up: added `lewnotes board info <ref>` for metadata
  (`path`, `etag`, `size`, `element_count`, `has_files`, `updated_at`) without
  downloading the scene, reusing the indexed whiteboard list; updated the
  catalogue, completions (`list new show info replace mv rm`), skill, golden
  `board-info`, unit tests, spec CLI line, and smoke script. Edge-case tests
  cover ref variants, no scene fetch, quiet/`--json=lines`, blank/traversal
  refs, and post-replace metadata; added goldens `board-info-path` and
  `board-info-hall`. Follow-up: extended `TestGoldenJSON` with error cases and
  added golden error outputs for failed `board info` refs:
  `board-info-missing` (exit 1), `board-info-no-ref`, `board-info-blank`,
  `board-info-extra-arg` (exit 2), and `board-info-ambiguous` (exit 3).
- **Web:** Excalidraw 0.18.1 + React 18 are loaded lazily through a small mount
  helper; fonts are self-hosted under `web/static/excalidraw/fonts` with
  `window.EXCALIDRAW_ASSET_PATH = '/excalidraw/'`. Inline
  `![[*.excalidraw]]` embeds render read-only in the live markdown editor and
  link to `/w/<path>`. The editor route debounces saves at 1.5 s, sends
  `If-Match`, and surfaces conflicts with explicit reload/overwrite actions.
  Sidebar board nodes, SSE refresh, API wrappers, and tests were added.
  Follow-up: added **New whiteboard** to folder action menus and the command
  palette so boards can be created from the UI (they previously only appeared
  if a `.excalidraw` file already existed); creation opens `/w/<path>`.
  Follow-up: the command palette's creation parents are now always `inbox/` and
  its subfolders for notes, whiteboards, and folders—`Vault root` is no longer
  offered. The `/w/<path>` editor now fills the full main content area: the app
  shell locks board routes to the viewport height, the content wrapper drops the
  reading-column max width and padding, and `.board-editor` flexes to fill the
  remaining space under a compact toolbar instead of using a clamped height.
  Follow-up: added `POST /api/v1/whiteboards/move` (`{path, new_path,
  rewrite_links}`) to rename/move a board atomically, move its index row,
  rewrite inbound note embeds via `notes.RewriteInboundLinks`, and emit
  `tree.changed`/`whiteboard.updated`; OpenAPI and protected-route tests cover
  it. The board toolbar title now supports double-click inline rename (Enter or
  blur commits, Esc cancels, dirty boards save first), and Rename is available
  from the sidebar board menu and command palette. Added server-side `todo`
  markers on tree notes based on `todos.globs`; the sidebar shows icons for
  notes, todo files, whiteboards, and open/closed folders, and folder labels use
  the normal text size/weight instead of tracked uppercase.
  Follow-up: fixed inline board-title rename crashing with Svelte
  `props_invalid_value`: the `Input` component declares `ref = $bindable(null)`,
  while the editor's `renameInput` state was initialized as `undefined`;
  initializing it to `null` makes double-click rename render and focus the
  input. Rebuilt the embedded SPA after the fix. README now documents the
  whiteboard web editor workflow (opening boards, autosave/`If-Match`, status
  badge, inline rename, conflicts/remote SSE changes, deleted notice) and the
  command palette workflow (actual shortcuts `⌘K` on macOS / `Alt-K` elsewhere
  and `/` outside editable fields, search, Inbox-only creation parents, Rename,
  keyboard navigation). Follow-up: note wikilink completion now includes
  whiteboard paths, inserting the full `.excalidraw` target so `[[`/`![[`
  embeds resolve immediately; inline read-only board previews now fit and center
  the scene once Excalidraw initializes (`scrollToContent` with
  `fitToContent` in view mode). Follow-up: note wikilink/embed completion now
  distinguishes typed targets collected from the existing vault tree (`note`,
  `whiteboard`, `attachment`): suggestions show an `N`/`W`/`A` badge styled by
  type and a `type · folder` detail, notes strip `.md` from the label/insert,
  and whiteboards/attachments insert their full path. `vault-tree.ts` exposes
  `linkTargets()` for the typed list while keeping `notePaths`/`boardPaths`.
  Follow-up: extracted the pure label/detail/insertion mapping into
  `web/src/lib/editor/wikilink-completion.ts` with Vitest coverage, and added
  a reusable headless Chromium acceptance script
  `web/scripts/typed-autocomplete-acceptance.mjs` wired to
  `npm run test:browser` (documented in README). Follow-up: fixed whiteboards
  missing from command-palette search. `GET /api/v1/search` now appends
  indexed whiteboards matched case-insensitively on path for free text and
  `path:` filters, returning typed `whiteboard` hits with a highlighted,
  HTML-escaped path snippet. Note hits stay first and whiteboard hits fill the
  remaining page with combined `total`/`next_cursor`; note-only filters (`tag:`,
  `is:`, `has:`) exclude boards. Added `search.Query.SubstringTerms`,
  `index.SearchWhiteboards`, API merging, OpenAPI/spec notes, and tests. The
  palette already rendered and navigated typed whiteboard hits, so no web
  change or embedded SPA rebuild was needed. Follow-up: the command palette
  placeholder, dialog description, footer status, and empty state now name
  whiteboards; extended `web/scripts/typed-autocomplete-acceptance.mjs` (run by
  `npm run test:browser`) to cover opening the palette with the platform
  shortcut, checking the copy, finding the selected typed whiteboard hit with a
  `<mark>Plan</mark>` path snippet, and Enter navigation to
  `/w/inbox/Plan.excalidraw`. Rebuilt the embedded SPA.
- **TUI out of scope:** moved S9 to deferred/out of scope in the build plan;
  updated the spec (locked decisions #6/#18/#19, locked decision #29 for board
  addressing, architecture, API surface, schema, milestones, CLI section),
  `AGENTS.md`, `README.md`, `DESIGN.md`, `.agents/rules/architecture.md`, and the
  `cli/client` comment. Active v1 copy no longer advertises a TUI. Historical
  plans and walkthroughs were left unchanged. Follow-up: added a README
  **Whiteboards** section covering the CLI lifecycle: `board list`, `board new`,
  `board show`, `board info`, `board replace --file|--stdin` with mandatory
  `If-Match`, `board mv` with default link rewriting, and `board rm --yes`,
  including conflict behavior and trash semantics.
- **Embedded SPA:** rebuilt into `server/internal/webui/dist` with
  `scripts/build-web.sh`; old TUI copy is gone from the embedded assets.

## Verified

- `bash scripts/build-web.sh` — passed.
- `cd server && go test ./... && go vet ./...` — passed, including board API,
  scene/ETag validation, and `TestSyncIndexRebuildsFromFiles` (wipes the
  `whiteboards` table and rebuilds identical metadata from `.excalidraw` files).
- `cd cli && go test ./...` — passed, including board command tests and updated
  goldens for help, skills, completion, and board list/show.
- `cd web && npm test && npm run check && npm run build` — passed (Vitest,
  svelte-check, Vite production build).
- Follow-up (whiteboard rename + sidebar icons):
  `cd server && go test ./... && go vet ./...` — passed.
- Follow-up (whiteboard rename + sidebar icons):
  `cd web && npm test && npm run check && bash ../scripts/build-web.sh` — passed
  (29 Vitest tests, svelte-check clean, production build and embedded SPA
  refresh).
- Follow-up (CLI `board mv`): `cd cli && go test ./...` — passed, including
  client move, `board mv` success/conflict/usage/`--no-rewrite`, completion
  coverage for bash/zsh/fish, and updated help/skills/completion/board-mv
  goldens.
- Follow-up (CLI `board replace`/`board rm`): server tests cover delete
  without/stale `If-Match`, trash path, index removal, 404 after delete, and
  unknown query params; CLI tests cover replace from `--file`/`--stdin`, stale
  ETag exit 5, usage validation, delete confirmation and conflict, and updated
  help/skills/completion/board-replace/board-rm goldens.
- Follow-up (CLI `board info` + README + web rebuild):
  `cd cli && go test ./... && go vet ./...` — passed, including board info
  JSON/human/usage/missing/ambiguous tests, completion expectation
  `list new show info replace mv rm`, updated help/skills/completion/board-info
  goldens, and new `board-info-path`/`board-info-hall` goldens. `cd web &&
  npm test` — 3 files, 29 tests passed; `bash scripts/build-web.sh` — passed
  and refreshed `server/internal/webui/dist`; `cd server && go test
  ./internal/webui` — passed.
- Follow-up (full server suite + embedded SPA): `cd server && go vet ./... &&
  go test ./...` — passed across all packages. A throwaway server built from
  this tree on an ephemeral port served `/` byte-for-byte as
  `dist/index.html` with SPA headers; `/notes`, `/login`, `/setup`,
  `/w/whiteboards/Kitchen.excalidraw`, and `/n/inbox/Welcome.md` fell back to
  the shell; all 13 `_app` assets referenced by `index.html` matched dist with
  immutable caching; `_app/version.json` and a self-hosted Excalidraw font
  matched; a missing `_app` asset returned 404 (not the shell); setup succeeded,
  `/api/v1/meta` advertised `whiteboards`, an unknown authenticated API path
  returned problem+json 404, and the server log had no ERROR/WARN entries.
  This was HTTP/embedded verification, not a visual browser pass.
- Live CLI smoke (`cli/testdata/scripts/cli.sh`) against a throwaway server on a
  spare port with a temp vault/data directory: **399 checks passed, 0 failed**,
  including board list/new/show/info/replace (stale ETag and
  `--stdin`/`--file`)/mv/rm and updated completion output; server log had no
  errors or warnings.
- Follow-up (`board info` error goldens + README + browser editor acceptance):
  - `cd cli && go test ./cmd/lewnotes -run TestGoldenJSON -update` generated the
    five new error goldens; `cd cli && go test ./... && go vet ./... &&
    gofmt -l .` passed (gofmt printed nothing).
  - `cd web && npm run check` — 0 errors, 0 warnings;
    `bash scripts/build-web.sh` — passed and refreshed
    `server/internal/webui/dist` after the rename ref fix.
  - Headless Chromium 155 via CDP against a throwaway `lewnotes-core` built from
    this tree (ephemeral port, temp vault/data; owner `:8080`/`:5173`
    untouched): completed `/setup`, opened the palette with `Alt-K`, ran
    **New whiteboard** (parent step offered only `Inbox inbox` + `← Back`),
    created `Acceptance Board`, mounted Excalidraw, and drew a rectangle with
    real mouse drag. Autosave changed the ETag and stored 1 `rectangle`.
    Reloading (synchronized on `Page.loadEventFired`) kept the same ETag and 1
    rectangle, and the static canvas had 1712 non-background pixels
    (492×342) confirming the drawing rendered. Double-clicking `h1` opened and
    focused the `input[aria-label="Whiteboard name"]`; editing and pressing
    Enter moved the board to `inbox/Renamed Acceptance.excalidraw`, updated the
    URL to `/w/inbox/Renamed%20Acceptance.excalidraw`, left the old path 404 and
    the new path 200 with 1 rectangle. Drawing a second local rectangle, then
    issuing an external `PUT` with the prefetched ETag returned 200; the
    editor's autosave returned 412, showed the `Conflict` badge and banner, and
    **Overwrite with mine** wrote the local scene (2 rectangles, no
    `server-rect` id, new ETag). Browser exceptions: none; server logs: no
    ERROR/WARN; only expected non-2xx responses were the old-path 404 and the
    autosave 412.
  - Initial browser run caught the inline rename crash: double-click reduced
    the app to the 500 error page with console error
    `props_invalid_value` (`Cannot do bind:ref={undefined}`). Fixed as noted
    above and re-ran the full flow successfully.
- Follow-up (whiteboard autocomplete + centered inline preview):
  `cd web && npm test` — 3 files, 29 tests passed; `npm run check` — 0 errors,
  0 warnings; `bash scripts/build-web.sh` — passed and refreshed
  `server/internal/webui/dist`. Headless Chromium via CDP against a throwaway
  server built from the tree (temp vault with a fixture scene at `x=500,y=300`
  and a note embedding it): the 814×352 preview canvas rendered the 221×141
  drawing centered at the frame center (offset −0.5, 0.5 px), confirming fit
  and centering; typing `![[Boar` opened autocomplete containing
  `inbox/Board.excalidraw`, and Enter replaced it with
  `![[inbox/Board.excalidraw]]`. Browser exceptions: none; server logs: no
  WARN/ERROR.
- Follow-up (typed wikilink autocomplete): `cd web && npm test` — 3 files,
  30 tests passed; `npm run check` — 0 errors, 0 warnings;
  `bash scripts/build-web.sh` — passed and refreshed
  `server/internal/webui/dist`. Headless Chromium via CDP against a throwaway
  server built from the tree (temp vault with `inbox/Kitchen.md`,
  `inbox/Plan.excalidraw`, and `attachments/sketch.png`): typing `[[` listed
  notes, the whiteboard, and the attachment with details
  `note · inbox`, `whiteboard · inbox`, and `attachment · attachments`, and
  visible `N`/`W`/`A` type badges; accepting completions inserted
  `[[inbox/Kitchen]]`, `![[attachments/sketch.png]]`, and
  `![[inbox/Plan.excalidraw]]`. Browser exceptions: none.
- Follow-up (completion mapping unit tests + reusable browser acceptance):
  `cd web && npm test` — 4 files, 37 tests passed, including 7 unit tests for
  completion labels, type/folder details, dedupe/sort, and insertion changes
  with and without existing closing brackets; `npm run check` — 0 errors,
  0 warnings; `bash scripts/build-web.sh` — passed and refreshed
  `server/internal/webui/dist`; `cd web && npm run test:browser` — passed
  against a throwaway server built from the tree, verifying all four fixture
  suggestions, distinct badge letters/colors, expected details, and accepted
  completion lines with no browser exceptions.
- Follow-up (whiteboard search hits): `cd server && go test ./... && go vet
  ./...` — passed, including `TestSubstringTerms` (quoted/negative path terms),
  `TestSearchWhiteboards` (case-insensitive path matching, negative terms,
  `path:` filtering, pagination, wildcard escaping, HTML-escaped `<mark>`
  snippets, delete consistency), and `TestSearchIncludesWhiteboards` (note +
  whiteboard results, note-only `tag:` exclusion, `path:` narrowing, cursor
  pagination across notes and boards, and search after board move).
  `python3 -m json.tool server/internal/api/openapi.json` and
  `git diff --check` passed.
- Follow-up (palette copy + browser acceptance): `cd web && npm run check` —
  0 errors, 0 warnings; `bash scripts/build-web.sh` — passed and refreshed
  `server/internal/webui/dist`; `cd web && npm run test:browser` — passed
  against a throwaway server built from the tree. The palette opened with
  `Alt-K`, showed `Search notes, whiteboards, todos, or run a command…`, and
  searching `Plan` selected a typed `whiteboard` hit titled `Plan` at
  `inbox/Plan.excalidraw` with `<mark>Plan</mark>` in the snippet; Enter
  navigated to `/w/inbox/Plan.excalidraw` and the editor title rendered. The
  typed autocomplete flow still passed and there were no browser exceptions.
- Audited active docs for TUI references; remaining mentions are explicit
  out-of-scope/deferred notes or historical files. Grepped the rebuilt embedded
  SPA: no `TUI` strings remain.

## Learned / caveats

- Excalidraw is a React component, so the Svelte app mounts it through a small
  imperative React root helper; the helper waits for the `excalidrawAPI`
  callback (15 s timeout) and imports Excalidraw CSS dynamically.
- Board inline previews are mounted in `viewMode` inside the live editor and
  pointer events are disabled there so clicking navigates to `/w/<path>` rather
  than drawing in the note.
- Build warnings remain (SvelteKit deprecated `config.alias` option, large
  Excalidraw chunks, `use client` directive preservation, ineffective dynamic
  import for CodeMirror HTML); none fail the build.
- Browser acceptance for the embedded editor ran against a throwaway server and
  headless Chromium only; no live server or Vite instance was touched. It
  covered setup, palette creation, draw/autosave, hard reload, inline rename,
  and the external-PUT → 412 → overwrite path. A later browser check covered
  inline preview rendering/centering and board autocomplete; the typed
  autocomplete flow now has checked-in coverage via
  `cd web && npm run test:browser` (build the embedded SPA first); that script
  also covers command palette whiteboard search and navigation, including the
  copy. Remaining owner manual/visual checks: inline `![[*.excalidraw]]` embed
  click-through to the editor, sidebar/palette creation and rename flows, sidebar
  icons and folder typography, the two-tab review-difference/reload banner path,
  and responsive/dark-theme appearance.
- Svelte 5 bindable props reject `bind:ref={undefined}` when the component's
  `$bindable` has a fallback (`null`); keep ref state initialized to `null`.
  This is only enforced at runtime in the rendered component, so `svelte-check`
  and the build did not catch it; browser acceptance did.

## Next

- Remaining owner manual/visual browser pass for S8 (inline embed click-through,
  sidebar/palette flows, cross-tab review UI) and the still-pending S6/S7
  browser passes. Restart/rebuild the running server binary to pick up the
  whiteboard search fix; the embedded SPA already handles typed whiteboard hits.
- Attachments are still not matched by `/api/v1/search`, despite the README
  palette copy mentioning them; add them the same way if desired.
- Next build slice: S10 Docker, CI, and release. S9 (TUI) is deferred and out of
  scope for v1.
- Periodically audit `cli/skills/lewnotes-cli/SKILL.md` with the owner as the
  CLI surface grows.
