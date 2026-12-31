# S8 — Whiteboards (and TUI out of scope)

**Status:** code complete · server/CLI/web checks pass · live CLI smoke passes · embedded SPA rebuilt · automated browser acceptance passes · owner visual/embed pass pending · **Started:** 2026-12-28 · **Spec:** [`../../lewnotes-spec.md`](../../lewnotes-spec.md)

## Status

| Area | Status |
|---|---|
| Server, index, migration, OpenAPI | ✅ implemented · tests and `go vet` pass |
| CLI client, commands, catalogue, skill, goldens | ✅ implemented · tests pass |
| Web editor, inline embed, sidebar, SSE | ✅ implemented · tests, check, build pass |
| Follow-up: inbox-only creation parents, full-bleed board canvas | ✅ implemented · tests, check, build pass |
| Follow-up: whiteboard rename (API + header/sidebar/palette) and sidebar type icons | ✅ implemented · tests, check, build pass |
| Follow-up: CLI `board mv` (client, command, catalogue, completions, skill, goldens) | ✅ implemented · tests pass |
| Follow-up: CLI `board replace` (If-Match) and `board rm` (API soft-delete + CLI) | ✅ implemented · tests pass |
| Follow-up: CLI `board info <ref>` metadata command | ✅ implemented · tests pass |
| Follow-up: README whiteboard lifecycle docs, `board info` edge tests, full server suite + embedded SPA verification | ✅ complete |
| Follow-up: `board info` error goldens, README web editor/palette docs, embedded editor browser acceptance, inline rename ref fix | ✅ complete |
| Follow-up: note completion includes whiteboards; inline preview fits and centers the drawing | ✅ complete · browser verified |
| Follow-up: typed note wikilink autocomplete (notes, whiteboards, attachments) | ✅ complete · browser verified |
| Follow-up: completion mapping unit tests and reusable browser acceptance script | ✅ complete · browser verified |
| Follow-up: whiteboard hits in `GET /api/v1/search` (command palette search) | ✅ complete · server tests and `go vet` pass |
| Follow-up: command palette copy names whiteboards; browser acceptance covers palette search/navigation | ✅ complete · browser verified |
| Docs update + TUI out of scope + embedded SPA | ✅ complete |
| Owner manual pass (visual review, inline embed, sidebar/palette flows) | ⬜ owner pass pending |

## Goal

`.excalidraw` files are stored, indexed, rendered inline in notes, and editable in a
dedicated web route. The CLI can list, create, read, inspect, replace, move, and delete boards. The TUI is removed
from the v1 scope across the spec, build plan, and repo docs; it may return later.

## Decisions

- **Whiteboards are path-addressed.** Unlike notes, `.excalidraw` JSON has no
  frontmatter ID. The API addresses a board by its vault-relative path:
  `GET/PUT/DELETE /api/v1/whiteboards/{path...}`. `GET /api/v1/whiteboards` lists
  boards with indexed metadata. `POST /api/v1/whiteboards` creates the canonical
  empty scene at `{path}`. `POST /api/v1/whiteboards/move` moves or renames a
  board atomically and rewrites inbound embeds by default. `DELETE` requires
  `If-Match` and soft-deletes to `.lewnotes/trash`. The CLI resolves a board ref
  by exact path, suffix, or unique basename.
- **Files are truth.** `PUT` validates `type === "excalidraw"` and an `elements`
  array, writes atomically, and requires `If-Match`. ETags are the strong SHA-256
  ETag used by notes. The index row is derived and rebuilt by the scanner.
- **Index metadata.** Migration `0006_whiteboards.sql` stores path, element count,
  content hash, `has_files`, size, and mtime. `boards.Service.SyncIndex` is a
  scanner post-scan hook, matching attachments and todos.
- **Web rendering.** Excalidraw is loaded lazily through a small React mount
  helper. Inline `![[*.excalidraw]]` embeds render read-only in the live editor
  and link to `/w/<path>`. The editor route debounces saves at 1.5 s, sends
  `If-Match`, and surfaces conflicts explicitly (reload or overwrite).
- **Search.** `GET /api/v1/search` appends indexed whiteboards matched
  case-insensitively on path for free text and `path:` filters (after ranked note
  hits, with combined pagination and `<mark>` path snippets). Note-only filters
  (`tag:`, `is:`, `has:`) exclude boards; whiteboards have no indexed body text.
- **TUI out of scope.** S9 is marked out of scope (deferred) in the build plan;
  the spec, README, AGENTS.md, DESIGN.md, and active rules no longer describe a
  TUI as part of v1. Historical plans/walkthroughs remain as history.

## Tasks

1. [x] Server: `internal/boards` path validation, scene validation, create/read/update,
   list, ETag/If-Match, events, and scanner index sync.
2. [x] Server: migration `0006_whiteboards.sql`, index queries, API routes, OpenAPI,
   feature flag, wiring in `lewnotes-core`, and tests including index rebuild from files.
3. [x] CLI: `client` board methods, `board list|new|show`, catalogue, completions,
   skill update, goldens, and tests.
4. [x] Web: Excalidraw dependency + lazy mount helper, inline embed in the live
   markdown editor, `/w/<path>` editor with debounced save/conflict handling,
   sidebar board links, API wrappers, and tests.
5. [x] Docs: update spec/AGENTS/README/DESIGN/build plan for whiteboards and TUI
   removal; rebuild the embedded SPA; write the walkthrough.
6. [x] Follow-up: command-palette creation offers only `inbox/` and its subfolders
   for notes, whiteboards, and folders; the whiteboard editor fills the main
   content area with no note-width cap or clamped canvas height.
7. [x] Follow-up: `POST /api/v1/whiteboards/move` renames/moves a board
   atomically, updates the index, and rewrites inbound embeds; the board header
   supports double-click inline rename, and sidebar/palette Rename includes
   boards. Sidebar rows show note, todo, whiteboard, and folder icons; folder
   labels share the normal item font.
8. [x] Follow-up: CLI `lewnotes board mv <ref> <new-path> [--no-rewrite]` with
   client method, catalogue and subcommand completion entries, skill docs,
   golden output, and command/client tests.
9. [x] Follow-up: CLI `lewnotes board replace <ref> (--file PATH | --stdin)
   --etag ETAG` with mandatory `If-Match` conflict handling, plus
   `DELETE /api/v1/whiteboards/{path...}` (soft-delete with `If-Match`) and CLI
   `lewnotes board rm <ref> --yes`, with OpenAPI, tests, skill, goldens, and
   smoke coverage.
10. [x] Follow-up: CLI `lewnotes board info <ref>` returns a board's indexed
    metadata (`path`, `etag`, `size`, `element_count`, `has_files`,
    `updated_at`) without downloading the scene, with catalogue, completion,
    skill, golden, unit, and smoke coverage. Added edge-case tests for ref
    variants, no scene fetch, quiet/`--json=lines`, blank/traversal refs, and
    post-replace metadata, plus goldens `board-info-path` and `board-info-hall`.
11. [x] Follow-up: README documents the full whiteboard CLI lifecycle (list,
    new, show, info, replace, mv, rm, conflict behavior); reran the web test
    suite and rebuilt the embedded SPA.
12. [x] Follow-up: ran the full server test suite (`go vet ./... &&
    go test ./...`) and re-verified the rebuilt embedded SPA over HTTP on a
    throwaway server (index, deep routes, 13 referenced assets byte-for-byte,
    version manifest, font, 404 behavior, setup/meta auth, clean logs).
13. [x] Follow-up: added golden error-output tests for failed `board info`
    references: `board-info-missing` (exit 1), `board-info-no-ref`,
    `board-info-blank`, `board-info-extra-arg` (exit 2), and
    `board-info-ambiguous` (exit 3), via `TestGoldenJSON` error cases and setup.
14. [x] Follow-up: documented the whiteboard web editor and command palette
    workflows in README, including autosave, inline rename, conflict/remote
    handling, palette search/create/rename, and the actual palette shortcuts
    (`⌘K` on macOS, `Alt-K` elsewhere, `/` when not editing).
15. [x] Follow-up: ran headless Chromium browser acceptance against a throwaway
    server built from the tree: setup, palette `New whiteboard`, draw/autosave,
    reload persistence, inline rename via Enter, external PUT → 412 conflict →
    `Overwrite with mine`. Found and fixed inline rename crashing with Svelte
    `props_invalid_value` (`renameInput` ref initialized to `null` instead of
    `undefined`); rebuilt the embedded SPA.
16. [x] Follow-up: note wikilink/embed completion now includes whiteboard
    paths (inserting the `.excalidraw` extension), and inline read-only
    whiteboard previews fit and center the scene once Excalidraw initializes.
    Verified with web tests/check/build, the embedded SPA rebuild, and headless
    Chromium against a throwaway server: a fixture scene at `x=500,y=300`
    rendered 221×141 centered within 0.5 px of the 814×352 preview frame, and
    typing `![[Boar` suggested and accepted `inbox/Board.excalidraw` as
    `![[inbox/Board.excalidraw]]`.
17. [x] Follow-up: note wikilink/embed autocomplete now distinguishes typed
    targets derived from the vault tree: notes (`N`, blue, `.md` stripped from
    label/insert), whiteboards (`W`, purple, full `.excalidraw` filename), and
    attachments (`A`, amber, full path), each with detail `type · folder`.
    Verified with web tests/check/build, the embedded SPA rebuild, and headless
    Chromium against a throwaway server: fixture suggestions showed the
    expected type/folder details and icons and accepted into
    `[[inbox/Kitchen]]`, `![[attachments/sketch.png]]`, and
    `![[inbox/Plan.excalidraw]]` with no browser exceptions.
18. [x] Follow-up: extracted the pure completion mapping into
    `web/src/lib/editor/wikilink-completion.ts` (labels, details, dedupe/sort,
    insertion change and caret) with 7 Vitest cases in
    `wikilink-completion.test.ts`; added a self-contained headless Chromium
    acceptance script `web/scripts/typed-autocomplete-acceptance.mjs` and
    `npm run test:browser`, documented in README. Verified:
    `cd web && npm test` (4 files, 37 tests), `npm run check` (0 errors,
    0 warnings), `bash scripts/build-web.sh`, and `npm run test:browser`
    against a throwaway server (distinct badge letters/colors, details, and
    insertions `[[inbox/Kitchen]]`, `![[attachments/sketch.png]]`,
    `![[inbox/Plan.excalidraw]]`; no browser exceptions).
19. [x] Follow-up: include indexed whiteboards in `GET /api/v1/search` so the
    command palette returns typed `whiteboard` hits for free-text and `path:`
    searches, with highlighted path snippets, pagination across notes and
    boards, and note-only filters (`tag:`, `is:`, `has:`) excluding boards.
    Added `search.Query.SubstringTerms`, `index.SearchWhiteboards`, API/link
    merging, OpenAPI/spec notes, and unit/API tests (`TestSubstringTerms`,
    `TestSearchWhiteboards`, `TestSearchIncludesWhiteboards`). The palette
    already rendered and navigated typed whiteboard hits, so no web rebuild was
    needed.
20. [x] Follow-up: command palette copy now names whiteboards in the input
    placeholder, dialog description, footer status, and empty state. Extended
    `web/scripts/typed-autocomplete-acceptance.mjs` (run by
    `npm run test:browser`) to open the palette with the platform shortcut,
    check the copy, search `Plan`, verify the selected typed whiteboard hit and
    `<mark>Plan</mark>` path snippet, and press Enter to navigate to
    `/w/inbox/Plan.excalidraw`. Rebuilt the embedded SPA. Verified
    `cd web && npm run check` (0 errors, 0 warnings), `bash scripts/build-web.sh`,
    and `npm run test:browser` (palette and typed autocomplete passed; no browser
    exceptions).

## Done when

- `cd server && go test ./... && go vet ./...` passes, including board API,
  validation, ETag, and delete-DB-and-rescan equivalence tests.
- `cd cli && go test ./...` passes, including board command tests and updated
  goldens.
- `cd web && npm test && npm run check && npm run build` passes; the embedded SPA
  is rebuilt with `scripts/build-web.sh`.
- A fixture scene loads, edits persist, reopening shows changes, and a note
  embedding the drawing renders a read-only preview.
- No active v1 docs describe the TUI as in scope.

**Automated checks pass 2026-12-28, including scripted headless Chromium browser acceptance passes of the embedded whiteboard editor and the inline preview/typed autocomplete flows; command palette search/navigation and typed autocomplete are covered by `cd web && npm run test:browser`.** Owner manual/visual pass for inline embed click-through, sidebar/palette creation and rename flows, and cross-tab review UI remains. Walkthrough: [S8 whiteboards](../walkthroughs/2026-12-28-s8-whiteboards.md).
