# Plan: sidebar delete and archive actions

**Status:** code complete · web tests, check, build, and browser acceptance pass · **Started:** 2026-12-29 · **Spec:** [`../../lewnotes-spec.md`](../../lewnotes-spec.md)

## Goal

Give sidebar objects lifecycle actions: Delete for notes and whiteboards (soft
delete to `.lewnotes/trash` via the existing DELETE endpoints) and Archive for
notes, whiteboards, and folders (move under `archive/` via the existing move
endpoints). Keep the command palette in parity with sidebar actions.

## Scope

- Add `DELETE /api/v1/notes/{id}` and `DELETE /api/v1/whiteboards/{path...}`
  wrappers to `web/src/lib/api.ts`; both send `If-Match`.
- Add pure archive path helpers (`archive/` prefix checks and destination path).
- Sidebar row menus: Rename, Archive (hidden when already under `archive/`),
  and Delete (notes/whiteboards, with confirmation dialog). Folders get Archive
  only because the API has no directory delete endpoint.
- Command palette: Archive and Delete commands mirroring the sidebar actions,
  with target selection and an explicit Delete confirmation step.
- Update the tree and current route after archive/delete; preserve note vs
  whiteboard routes when an open folder is archived.
- Tests for API wrappers and archive path helpers; verify with web tests,
  `npm run check`, embedded build, and the existing browser acceptance script.

## Decisions

- Archive is a convention over the existing move APIs, not a new server
  endpoint: an object at `<path>` moves to `archive/<path>`, preserving its
  relative folder structure and rewriting inbound links.
- Delete uses the current ETag (fetched immediately before the request) so a
  concurrent change surfaces as a conflict instead of deleting stale state.
- No directory delete API is introduced in this slice.

## Status

| Step | Status |
|---|---|
| Web API wrappers + path helpers + unit tests | ✅ complete |
| Sidebar Delete/Archive menus and confirmation dialog | ✅ complete |
| Command palette Archive/Delete parity | ✅ complete |
| Docs/walkthrough + embedded SPA rebuild + verification | ✅ complete |

## Done when

- `cd web && npm test` passes with new wrapper/helper tests.
- `cd web && npm run check` passes with 0 errors and 0 warnings.
- `bash scripts/build-web.sh` refreshes the embedded SPA.
- `cd web && npm run test:browser` passes without browser exceptions.
- Sidebar row menus offer Delete/Archive per the scope, and the palette exposes
  the same actions.

## Verified 2026-12-29

- `cd web && npm test` — 5 files, 41 tests passed (including new wrapper and
  archive path tests).
- `cd web && npm run check` — 0 errors, 0 warnings.
- `bash scripts/build-web.sh` — passed; refreshed `server/internal/webui/dist`.
- `cd web && npm run test:browser` — passed against a throwaway server and
  headless Chromium: sidebar Archive moved `inbox/Kitchen.md` to
  `archive/inbox/Kitchen.md` with the row refreshed; sidebar Delete opened the
  `Delete whiteboard?` dialog and removed `inbox/Plan.excalidraw`; no browser
  exceptions.
- Folder deletion remains unavailable because there is no directory delete
  endpoint; folders expose Archive only.
