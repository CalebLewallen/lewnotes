# Walkthrough: folder delete and trash UI

**Date:** 2026-12-29 · **Plan:** [folder delete and trash UI](../plans/2026-12-29-folder-delete-trash-ui.md)

## What changed

- **Vault trash:** `server/internal/vault/trash.go` now writes sidecar metadata
  under `.lewnotes/trash/.meta/<name>.json` with the original path, deletion
  time, and folder flag. Legacy trash entries without metadata still list and
  can be restored with an explicit path. Added `ListTrash`, `RestoreTrash`
  (collision-safe, no overwrite), `PurgeTrash`, and directory `Snapshot`
  helpers. `MoveToTrash` moved out of `vault/mutate.go`.
- **Folder delete:** `server/internal/notes/write.go` exposes `DirInfo` (path +
  snapshot ETag) and `DeleteDir`, which checks `If-Match`, moves the folder to
  `.lewnotes/trash`, removes notes, whiteboards, and attachments from the index,
  re-resolves links, and publishes change events. `CheckETag` is exported and
  `CheckIfMatch` delegates to it.
- **Trash service + API:** new `internal/trash` service with `List`, `Restore`,
  and `Purge`; restores reindex by running the incremental scanner so files
  remain the source of truth. `internal/api/trash.go` adds
  `GET /api/v1/dirs/{path...}`, `DELETE /api/v1/dirs/{path...}` (requires
  `If-Match`), `GET /api/v1/trash`, `POST /api/v1/trash/{name}/restore`
  (optional `{path}`), and `DELETE /api/v1/trash/{name}` (requires `If-Match`).
  Wired through `api.Options.Trash`, auth routes, meta features (`trash`), and
  OpenAPI paths/parameters/schemas.
- **Web UI:** `web/src/lib/api.ts` gained directory snapshot/delete and trash
  wrappers plus tests. The sidebar folder menu now has destructive **Delete**;
  the command palette has folder Delete and a Trash action mirroring it. New
  `/trash` page lists trashed items and offers **Restore** (editable destination
  path) and **Purge** (confirmation dialog), refreshing via live trash events.
  Sidebar gained a Trash nav link.
- **Tests/acceptance/docs:** added vault trash round-trip/folder tests, note
  service directory-delete tests, and API directory/trash integration tests.
  Extended `web/scripts/typed-autocomplete-acceptance.mjs` to cover folder
  delete, restore of the `projects` folder, purge of `inbox/Plan.excalidraw`,
  and optional screenshot capture via `LEWNOTES_SCREENSHOT_DIR`. Updated
  README, plan, and embedded SPA.

## Verified

- `cd server && go test ./... && go vet ./...` — passed.
- `cd web && npm test` — 5 files, 43 tests passed.
- `cd web && npm run check` — 0 errors, 0 warnings.
- `node --check web/scripts/typed-autocomplete-acceptance.mjs` — passed.
- `bash scripts/build-web.sh` — passed; refreshed `server/internal/webui/dist`.
- `cd web && LEWNOTES_SCREENSHOT_DIR=.visual-review npm run test:browser` —
  passed against a throwaway server built from the tree and headless Chromium:
  typed autocomplete now expects all six seeded items; sidebar folder delete
  opened `Delete folder?` and moved `projects` to trash; `/trash` restored
  `projects` and reindexed `projects/Brief.md`; purge removed
  `inbox/Plan.excalidraw`; `exceptions: []`.
- **Visual review:** inspected `sidebar-note-menu.png`,
  `sidebar-whiteboard-menu.png`, `sidebar-folder-menu.png`,
  `delete-whiteboard-dialog.png`, `delete-folder-dialog.png`, `trash-page.png`,
  `restore-dialog.png`, and `purge-dialog.png` (1280×760, dark theme). Menus
  show the expected actions with destructive Delete styling; dialogs have clear
  titles, scope copy, and Cancel/destructive button hierarchy; the trash page
  lays out folder/whiteboard rows with Restore and Purge actions, and the
  restore input is prefilled and focused. No visual defects found. Temp
  `.visual-review` directory removed.

## Learned / caveats

- Adding seeded files to the browser acceptance vault changes the expected
  typed-autocomplete count; assertions must include the new seed entries.
- Trash metadata lives beside entries in `.lewnotes/trash/.meta/`; legacy
  entries without metadata still require an explicit restore path.
- Visual review covered only dark theme at desktop width; light theme and
  narrow viewports were not inspected.

## Next

- Owner visual pass in light theme / narrow viewport if desired.
- Restart the running `lewnotes-core` binary to serve the rebuilt embedded SPA.
- Consider exposing trash metadata timestamps/contents in the CLI or a cleanup
  retention policy for old trash entries.
