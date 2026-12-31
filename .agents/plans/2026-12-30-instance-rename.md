# Rename the instance from settings

**Date:** 2026-12-30
**Status:** complete

## Goal

Let the owner rename the instance from Settings → Instance. The new name is
persisted in the `users` table and reflected in the sidebar, mobile header,
browser title, auth status, `/meta`, and settings responses without a restart.

## Decisions

- **Extend `PATCH /api/v1/settings`.** Accept optional `public_url` and
  `instance_name` fields; at least one is required. Existing callers sending
  only `public_url` keep working. Updating `instance_name` alone does not touch
  the public URL setting.
- **Validate in the auth service.** Instance names are trimmed, must be
  1–64 characters, and are updated on the owner row by user ID. Reuse the same
  length rule as setup; setup still defaults a blank name to `lewnotes`.
- **Settings UI.** Add an independent "Instance name" form in the shared
  Instance panel (modal and `/settings/instance`) with a Save button. After
  saving, refresh layout data with `invalidateAll()` so the sidebar and title
  pick up the new name immediately.

## Steps

- [x] Add store/service rename support with validation and auth tests.
- [x] Extend `PATCH /api/v1/settings`, OpenAPI, and API tests.
- [x] Add the settings field/API client and refresh layout data after save.
- [x] Update spec copy, add walkthrough, run server/web checks and rebuild SPA.

## Done when

- `PATCH /api/v1/settings {"instance_name":"..."}` returns the updated settings
  and persists across `/auth/me`, `/auth/status`, `/meta`, and `/settings`.
- Empty or over-64-character names return `400 problem+json`; invalid public URL
  requests still return `400` and config-managed public URLs still return `409`.
- Settings → Instance shows the current name, saves a new one, and refreshes the
  sidebar/title.
- `cd server && go test ./... && go vet ./...` and
  `cd web && npm run check && npm test` pass, and `bash scripts/build-web.sh`
  refreshes `server/internal/webui/dist`.
