# Attachment delete and collapsed folders

**Status:** complete · 2026-12-29 · **Spec:** [`../../lewnotes-spec.md`](../../lewnotes-spec.md)

## Goal

1. Make images and other non-note attachments deletable from the sidebar and
   command palette through a conditional API that moves the file to
   `.lewnotes/trash` and returns it to the Trash page for restore/purge.
2. Start sidebar folders collapsed by default, while preserving Explicit
   expand/collapse state, Expand all/Collapse all, and rename/move remapping.

## Slices

| # | Slice | Done when |
|---|---|---|
| 1 | Attachment info/delete service | `attachments` computes an ETag snapshot, rejects notes/whiteboards, requires `If-Match`, soft-deletes to trash, removes attachment index metadata, and publishes events. Unit tests cover lifecycle, conflicts, and invalid paths. |
| 2 | Attachment delete API + OpenAPI | `GET/DELETE /api/v1/attachments/{path...}` documented with `If-Match`; route coverage and auth tests pass; API tests cover 428/412/200, trash listing, and restore reindexing. |
| 3 | Web delete UI + collapsed folders | Sidebar file rows expose Delete with confirmation, command palette Delete includes attachments, live store refreshes on `attachment.deleted`, and folders start collapsed with `aria-expanded`/Expand all behavior. Wrapper tests and `npm run check` pass. |
| 4 | Browser acceptance + docs | Acceptance expands folders explicitly, verifies initial collapsed state, deletes and restores `attachments/sketch.png`, and passes. README, embedded SPA, plan, and walkthrough updated. |

## Invariants

- Soft delete only; restore/purge remain explicit Trash operations.
- `DELETE` requires `If-Match`; stale deletes return `412`, missing returns `428`.
- Notes and whiteboards keep their own delete endpoints (with link handling).
- Files remain truth: restore reindexes via the scanner.

## Status

| Slice | Status |
|---|---|
| 1 | ✅ complete |
| 2 | ✅ complete |
| 3 | ✅ complete |
| 4 | ✅ complete |

## Verified 2026-12-29

- `cd server && go test ./... && go vet ./...` — passed.
- `cd web && npm test` — 5 files, 44 tests passed.
- `cd web && npm run check` — 0 errors, 0 warnings.
- `node --check web/scripts/typed-autocomplete-acceptance.mjs` and
  `bash scripts/build-web.sh` — passed; refreshed the embedded SPA.
- `cd web && LEWNOTES_SCREENSHOT_DIR=.visual-review-attachments npm run test:browser`
  — passed: folders start collapsed; sidebar Delete of `attachments/sketch.png`
  moved it to trash; Trash restore reindexed the attachment; `exceptions: []`.
- Visually reviewed `sidebar-attachment-menu.png`, `delete-attachment-dialog.png`,
  `sidebar-folder-menu.png`, and `trash-page.png` in dark theme; no visual
  issues found; temp screenshots removed.
