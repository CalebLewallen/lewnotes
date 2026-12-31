# Walkthrough: attachment delete and collapsed folders

**Date:** 2026-12-29 · **Plan:** [attachment delete and collapsed folders](../plans/2026-12-29-attachment-delete-collapsed-folders.md)

## What changed

- **Attachment service:** `server/internal/attachments/attachments.go` gained
  `CleanPath`, `CheckIfMatch`, `Info`, and `Delete`. Deletion requires
  `If-Match`, moves the file to `.lewnotes/trash`, removes its attachment index
  row, and publishes `attachment.deleted` plus `tree.changed`. Notes and
  whiteboards are rejected because they keep their dedicated delete endpoints
  with link rewriting and index cleanup.
- **Attachment API:** added `GET /api/v1/attachments/{path...}` (path + current
  ETag) and `DELETE /api/v1/attachments/{path...}` (requires `If-Match`), with
  problem+json error mapping, auth coverage, OpenAPI parameter/schemas/paths,
  and unit/API tests for 428, 412, 200, trash listing, and restore reindexing.
- **Web delete UI:** `api.ts` gained `attachmentInfo` and `deleteAttachment`
  plus tests; the live store handles `attachment.deleted`. Sidebar file/image
  rows now have an actions menu with **Delete**, using the shared confirmation
  dialog (`Delete attachment?`). Command palette Delete target selection now
  includes attachments.
- **Collapsed folders:** the sidebar now tracks an explicit `expanded` set
  instead of a `collapsed` set, so every folder starts collapsed. Toggle,
  Expand all / Collapse all, `aria-expanded`, rename/move/archive remapping,
  and auto-expanding a parent when creating inside it all use the new state.
- **Acceptance/docs:** extended
  `web/scripts/typed-autocomplete-acceptance.mjs` to assert zero expanded
  folders initially, expand folders explicitly, delete and restore
  `attachments/sketch.png`, and capture attachment menu/dialog screenshots.
  Updated README, plan, walkthrough, and rebuilt the embedded SPA.

## Verified

- `cd server && go test ./... && go vet ./...` — passed.
- `cd web && npm test` — 5 files, 44 tests passed.
- `cd web && npm run check` — 0 errors, 0 warnings.
- `node --check web/scripts/typed-autocomplete-acceptance.mjs` — passed.
- `bash scripts/build-web.sh` — passed; refreshed `server/internal/webui/dist`.
- `cd web && LEWNOTES_SCREENSHOT_DIR=.visual-review-attachments npm run test:browser`
  — passed against a throwaway server and headless Chromium: folders started
  collapsed, sidebar Delete opened `Delete attachment?` and removed
  `attachments/sketch.png`, Trash restore prefilled `attachments/sketch.png`,
  reindexed it in `/api/v1/attachments`, and the file served again; `exceptions: []`.
- **Visual review:** inspected `sidebar-attachment-menu.png`,
  `delete-attachment-dialog.png`, `sidebar-folder-menu.png`, and
  `trash-page.png` (1280×760, dark theme). The attachment row menu shows a
  destructive Delete; the dialog copy and button hierarchy are clear; collapsed
  folders use the closed-folder icon; the trash row shows the attachment with
  Restore/Purge actions. No visual defects found; temp screenshots removed.

## Learned / caveats

- The attachment endpoints accept any regular vault file except `.md` and
  `.excalidraw`, so images outside the configured attachments folder are
  deletable while notes/whiteboards cannot bypass their dedicated delete paths.
- Bits UI keeps closed dialogs mounted; repeated restore-dialog checks in
  browser acceptance must target the visible dialog rather than the first title.
- Visual review covered only dark theme at desktop width.
- The CLI has no `attach rm` yet; deletion is currently API + web only.

## Next

- Owner manual pass, including light theme / narrow viewport.
- Restart the local `lewnotes-core` binary to serve the rebuilt embedded SPA.
- Consider a CLI attachment delete command and an explicit empty-trash or
  retention policy.
