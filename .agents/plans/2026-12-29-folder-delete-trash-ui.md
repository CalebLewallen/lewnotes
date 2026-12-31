# Folder delete and trash UI

**Status:** complete · 2026-12-29 · **Spec:** [`../../lewnotes-spec.md`](../../lewnotes-spec.md)

## Goal

1. Add folder deletion from the sidebar and command palette using a conditional
   directory delete endpoint that soft-deletes the whole folder to
   `.lewnotes/trash` and cleans up every derived index row.
2. Expose trash list/restore/purge through the API and a `/trash` web page, with
   restore back to the original path (or an explicit path) and permanent purge
   confirmation.
3. Extend browser acceptance coverage and visually review the sidebar menus and
   delete dialog.

## Slices

| # | Slice | Done when |
|---|---|---|
| 1 | Vault trash + snapshot helpers | `MoveToTrash` records original path metadata; trash entries can be listed, restored without overwrite, purged, and have stable ETags. Unit tests cover round-trip and collision handling. |
| 2 | Note service folder info/delete | `DirInfo` returns a snapshot ETag; `DeleteDir` checks `If-Match`, moves the folder to trash, removes notes/whiteboards/attachments from the index, and re-resolves links. Unit tests pass. |
| 3 | Trash service + API | New `internal/trash` service lists/restores/purges with `If-Match`; restores reindex via the scanner. Routes, OpenAPI entries, auth coverage, and API tests cover list/restore/purge plus folder delete. `go test ./... && go vet ./...` passes. |
| 4 | Web API + UI | `api.ts` wrappers/tests, sidebar folder Delete and Trash nav, palette folder delete and Trash action, `/trash` restore/purge page. `npm test`, `npm run check`, `npm run build` pass. |
| 5 | Browser acceptance + visual review | Extended browser acceptance covers folder delete, trash restore, and trash purge. Screenshots of sidebar menus and delete dialog are reviewed and temp artifacts removed. |

## Invariants

- Soft deletes only move into `.lewnotes/trash`; purge is explicit and confirmed.
- File/trash/directory mutations require `If-Match`; stale requests return 412 and
  destination collisions never overwrite.
- Restore reindexes from files (scanner), preserving files-as-truth.
- Plans/walkthroughs updated; no changes committed.

## Status

| Slice | Status |
|---|---|
| 1 | ✅ complete |
| 2 | ✅ complete |
| 3 | ✅ complete |
| 4 | ✅ complete |
| 5 | ✅ complete |

## Verified 2026-12-29

- `cd server && go test ./... && go vet ./...` — passed.
- `cd web && npm test` — 5 files, 43 tests passed.
- `cd web && npm run check` — 0 errors, 0 warnings.
- `node --check web/scripts/typed-autocomplete-acceptance.mjs` and
  `bash scripts/build-web.sh` — passed; refreshed `server/internal/webui/dist`.
- `cd web && LEWNOTES_SCREENSHOT_DIR=.visual-review npm run test:browser` —
  passed against a throwaway server and headless Chromium: folder delete moved
  `projects` to trash, trash restore reindexed `projects/Brief.md`, and purge
  removed `inbox/Plan.excalidraw`; `exceptions: []`.
- Visually reviewed all eight screenshots (sidebar note/whiteboard/folder menus,
  delete whiteboard/folder dialogs, trash page, restore/purge dialogs) in
  dark theme at 1280×760; no layout or copy issues found; temp screenshots
  removed.
