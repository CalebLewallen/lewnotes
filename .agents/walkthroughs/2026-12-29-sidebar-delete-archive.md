# Walkthrough: sidebar delete and archive actions

**Date:** 2026-12-29 · **Plan:** [sidebar delete and archive](../plans/2026-12-29-sidebar-delete-archive.md)

## What changed

- **API wrappers:** `web/src/lib/api.ts` gained `deleteNote` and
  `deleteWhiteboard`, both sending `If-Match`, plus a shared `DeleteResult`
  shape for the existing soft-delete endpoints.
- **Archive helpers:** `web/src/lib/paths.ts` gained `ARCHIVE_DIR`,
  `isArchivedPath`, and `archivePathFor`, which maps `<path>` to
  `archive/<path>` while leaving already-archived paths alone.
- **Sidebar:** note and whiteboard row menus now offer **Rename**, **Archive**
  (hidden when already under `archive/`), and destructive **Delete**. Folder
  menus offer **Archive** in addition to create/rename. Delete opens a
  confirmation dialog, fetches the current ETag immediately before deleting, and
  moves the note/board to `.lewnotes/trash`. Archive moves the object using the
  existing note, board, or directory move endpoints with link rewriting. Both
  refresh the tree and update/open routes correctly; archiving an open folder
  now preserves `/w/<path>` vs `/n/<path>`.
- **Palette parity:** `web/src/lib/components/SearchPalette.svelte` now exposes
  **Archive** and **Delete** commands mirroring the sidebar. Archive has a
  target step; Delete selects a note/whiteboard and requires an explicit
  confirmation step before deleting. Folder move navigation also preserves the
  whiteboard route.
- **Tests/docs:** added wrapper tests in `web/src/lib/api.test.ts`, archive
  helper tests in `web/src/lib/paths.test.ts`, and extended
  `web/scripts/typed-autocomplete-acceptance.mjs` to cover sidebar Archive of a
  note and sidebar Delete of a whiteboard through the dialog. README, plan, and
  this walkthrough updated; embedded SPA rebuilt.

## Verified

- `cd web && npm test` — 5 files, 41 tests passed.
- `cd web && npm run check` — 0 errors, 0 warnings.
- `bash scripts/build-web.sh` — passed; refreshed `server/internal/webui/dist`.
- `node --check web/scripts/typed-autocomplete-acceptance.mjs` — passed.
- `cd web && npm run test:browser` — passed against a throwaway server built
  from the tree and headless Chromium. Existing command-palette and typed
  autocomplete checks passed; sidebar Archive moved `inbox/Kitchen.md` to
  `archive/inbox/Kitchen.md` and the sidebar link refreshed; sidebar Delete
  opened `Delete whiteboard?` and removed `inbox/Plan.excalidraw` from the
  whiteboard list and sidebar; `exceptions: []`.

## Learned / caveats

- The API still has no directory delete endpoint, so folders expose Archive but
  not Delete. Adding folder deletion should remove indexed notes, boards,
  attachments, and todos for the subtree (or trigger a rescan) when moving the
  directory to trash; this slice intentionally avoids that.
- Bits UI keeps the closed command palette dialog mounted in the DOM; browser
  checks must target the visible dialog by title/text rather than selecting the
  first `[data-slot="dialog-content"]`.
- Archive destination collisions surface as server errors in a toast; archive
  preserves the relative folder path, so collisions only occur when the same
  relative path already exists under `archive/`.

## Next

- Owner visual pass of the sidebar menus, delete dialog, and palette Archive /
  Delete steps.
- Consider a directory delete endpoint if folders should be deletable too.
- Restart/rebuild the running `lewnotes-core` binary to serve the updated
  embedded SPA.
