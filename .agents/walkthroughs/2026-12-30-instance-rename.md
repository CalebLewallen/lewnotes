# Walkthrough: rename the instance from settings

**Date:** 2026-12-30
**Plan:** `.agents/plans/2026-12-30-instance-rename.md`

## What changed

- **Auth service/store.** Added `ErrInvalidInstanceName`,
  `Service.RenameInstance`, and `Store.SetInstanceName`. Names are trimmed and
  must be 1–64 characters; the owner row is updated by user ID. Setup now uses
  the same validation helper while still defaulting a blank name to `lewnotes`.
- **Settings API.** `PATCH /api/v1/settings` accepts optional `public_url` and
  `instance_name` fields (at least one required). Renaming alone leaves the
  public URL setting untouched; invalid URLs still fail before any rename is
  applied. Added `invalid_instance_name` as a `400 problem+json` from both setup
  and settings. Updated the OpenAPI request body/summary.
- **Web client/UI.** Added `api.renameInstance`. `InstanceSettings.svelte` now
  has an Instance name field with Save name button, validation error state, and
  calls `invalidateAll()` after saving so the sidebar, mobile header, and title
  refresh. Updated the Settings dialog subtitle and standalone instance page
  intro copy.
- **Tests/docs.** Added `settings_test.go` covering rename persistence across
  `/settings`, `/auth/me`, `/auth/status`, and `/meta`, plus validation and
  no-partial-update cases. Added `TestRenameInstance` in the auth service tests.
  Updated `lewnotes-spec.md` and the settings test environment wiring.

## Verified

- `cd server && go test ./...` — pass.
- `cd server && go vet ./...` — pass.
- `cd web && npm run check` — 0 errors, 0 warnings.
- `cd web && npm test` — 44 tests passed.
- `bash scripts/build-web.sh` — pass; `server/internal/webui/dist` refreshed.

## Learned

- `GET /api/v1/settings` already carried `instance_name`; the missing piece was
  a mutation path and UI. Making `PATCH` fields optional preserves existing
  public-URL callers without adding a new endpoint.
- The auth service and store are the right home for the name because it belongs
  to the `users` row, not the generic `settings` table.

## Next

- Visually check the Instance name field and sidebar refresh in a browser
  (not viewed in this slice).
- Consider whether setup's `home` default should become `lewnotes` separately.
