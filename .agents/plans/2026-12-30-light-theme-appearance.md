# Light theme and Appearance settings

**Date:** 2026-12-30
**Status:** complete

## Goal

Implement the light half of DESIGN.md's "dark first, not dark only" tokens and
add an Appearance section to Settings available to every signed-in user, with
System / Light / Dark choices persisted per user.

## Decisions

- **Server-backed preference.** The architecture rule requires every UI
  capability to exist as an API endpoint first, and the spec lists user prefs
  as disposable server state. Add `preferences` (per-user key/value) in
  migration `0007_prefs.sql` and `GET`/`PATCH /api/v1/prefs`.
- **localStorage cache.** The chosen theme is cached locally so signed-out
  pages (login/setup) and the first render use the last selection; the server
  value wins after sign-in via the `(app)` layout load.
- **Appearance tab for everyone.** The Settings dialog gains an Appearance tab
  (System / Light / Dark) and `/settings/appearance` renders the same panel.
  The other tabs remain Instance and Tokens.
- **Token swap, not a rewrite.** `app.css` keeps the existing dark values in
  `:root, .dark` and adds a `.light` override block plus semantic variables for
  the editor, markdown body, tables, code, links, and Excalidraw surfaces.
  CodeMirror syntax colors and Excalidraw's `theme` prop follow the resolved
  theme.

## Steps

- [x] Add `preferences` migration and `internal/prefs` store.
- [x] Add `/api/v1/prefs` handlers, wire in router/main, document in OpenAPI.
- [x] Add prefs API tests and update migration/auth route tests.
- [x] Add light tokens and semantic variables in `web/src/app.css`.
- [x] Add `web/src/lib/theme.svelte.ts`, API client methods, and load-time apply.
- [x] Add Appearance settings panel, Settings dialog tab, and settings page.
- [x] Update MarkdownEditor, Excalidraw, Sonner, and app.html for theming.
- [x] Update DESIGN.md, run server/web checks, and write the walkthrough.
- [x] Click through Settings → Appearance in a browser; fix narrow-width nav clipping.
- [x] Remove the unused `mode-watcher` dependency.

## Done when

- `cd server && go test ./... && go vet ./...` passes.
- `cd web && npm run check && npm run build` passes.
- Migration test expects schema version 7; prefs tests cover default, update,
  invalid input, and auth/CSRF protection.
- Every route is in `openapi.json` (`go test ./internal/api`).

## Verified

- Server tests/vet, web check, embedded build, and browser acceptance smoke all
  pass. Browser smoke passed on rerun (initial timeout was a pre-existing
  menu-close race).
- Browser click-through of Settings → Appearance (headless Chromium against a
  throwaway server/vault): System/Light/Dark apply immediately, PATCH reads back
  from `/api/v1/prefs`, the selection survives reload, survives clearing
  localStorage (server value wins), is reflected when the dialog is reopened,
  follows emulated `prefers-color-scheme` changes under System, and works on
  both the dialog and `/settings/appearance` page, including light/dark note
  views. No exceptions and no beforeunload prompts; switching while a note is
  open keeps its Saved state.
- Fixed narrow-width Settings nav clipping by widening the tab column to
  `w-36` below `sm`; rechecked at 390×760 with no text clipping or horizontal
  overflow.
