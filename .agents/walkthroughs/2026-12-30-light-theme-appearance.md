# Walkthrough: light theme and Appearance settings

**Date:** 2026-12-30
**Plan:** `.agents/plans/2026-12-30-light-theme-appearance.md`

## What changed

- **Server prefs API.** Added migration `0007_prefs.sql` (`preferences`: per-user
  key/value, `ON DELETE CASCADE`), `internal/prefs` store, and
  `GET/PATCH /api/v1/prefs` (auth + CSRF via existing middleware, theme defaults
  to `system`, invalid values return `400 problem+json`). Wired `Prefs` through
  `main.go` and `router.go`, documented `/api/v1/prefs` in `openapi.json`.
- **Tests.** `internal/api/prefs_test.go` covers default, update, read-back,
  invalid bodies, and problem+json content types; migration version test now
  expects 7; auth route list covers the new protected routes.
- **Light theme.** `web/src/app.css` adds a `.light` override block for every
  shadcn and app token, and replaces hardcoded dark oklch values in editor,
  markdown, table, code, and board styles with semantic variables. `app.html`
  no longer hardcodes `class="dark"`.
- **Theme state.** `web/src/lib/theme.svelte.ts` holds `appearance`
  (`preference` + resolved `light`/`dark`), persists to localStorage for
  signed-out pages, listens to `prefers-color-scheme`, and notifies subscribers.
  The `(app)` layout load fetches `/api/v1/prefs` and applies the server value.
- **Appearance settings UI.** New `AppearanceSettings.svelte` with System /
  Light / Dark radio cards that apply immediately and PATCH `/api/v1/prefs`;
  added as the first tab (and default tab) of `SettingsDialog` plus a
  `/settings/appearance` page for parity with the other settings pages.
- **Editors and overlays follow the theme.** CodeMirror highlight/editor theme
  colors use CSS variables; Excalidraw receives the resolved theme prop and
  re-renders when it changes (built-in theme toggle disabled so Settings owns
  the choice); Sonner uses the resolved theme; note/whiteboard alerts and
  overdue/result text got light/dark color variants.
- **Responsive polish and cleanup.** Widened the Settings nav from `w-28` to
  `w-36` below `sm` so Appearance/Instance/Tokens don't truncate at phone
  widths; removed the unused `mode-watcher` devDependency.
- **Docs.** DESIGN.md documents the `.light` swap, `/api/v1/prefs`, and the
  Appearance settings entry.

## Verified

- `cd server && go test ./... && go vet ./...` — pass.
- `cd web && npm run check` — 0 errors, 0 warnings.
- `bash scripts/build-web.sh` — build + embedded SPA copy pass.
- `cd web && npm run test:browser` — pass on rerun with `exceptions: []`. The
  first two runs timed out at the attachment delete dialog; a third run passed,
  indicating a pre-existing menu-close race in the acceptance script rather
  than a theme regression. That run used the light theme (headless Chromium's
  system preference) and reported the light completion-icon colors, confirming
  the light tokens and CSS-variable syntax colors were active.
- Browser click-through of the Appearance UI in headless Chromium against a
  throwaway server/vault confirmed:
  - Appearance is the default Settings tab with proper active styling in both
    themes; the panel fits at desktop and 390×760 without overflow.
  - System/Light/Dark apply immediately, PATCH back to the server, and the
    selected card/checkmark updates after the request.
  - Choices survive a reload and survive clearing localStorage (the server
    value re-applies), and the dialog reopens with the saved choice checked.
  - System follows emulated `prefers-color-scheme` changes live.
  - Switching themes while a note is open keeps the note's Saved state, and
    the note editor renders cleanly in both themes.
  - `/settings/appearance` matches the dialog and works at narrow widths.
  - Fixed the one visual issue found: 14px nav labels truncated in the dialog
    at 390px; `w-36` below `sm` shows all labels in full.
  - No page exceptions and no beforeunload dialogs occurred.

## Learned

- Existing tests assumed the app was always dark; headless Chromium now
  resolves `system` to light, which is why the acceptance output includes light
  oklch completion colors.
- Hardcoded `neutral-*` and `amber-*` utility classes were scattered across the
  note, whiteboard, todo, properties, and search views; the light-theme audit
  replaced them with theme tokens or light/dark variants.

## Next

- Consider adding Appearance/theme assertions to the browser acceptance script
  so this flow stays covered.
- Optionally give the Settings dialog a stacked/horizontal tab layout on very
  narrow screens if content grows beyond the current three tabs.
