# Walkthrough: color scheme themes

**Date:** 2026-12-30
**Plan:** `.agents/plans/2026-12-30-color-scheme-themes.md`

## What changed

- **Server prefs.** `prefs.ValidTheme` now accepts `solarized-light`,
  `solarized-dark`, and `paper` alongside `system`, `light`, and `dark`.
  Updated the `invalid_theme` problem detail and the `/api/v1/prefs` OpenAPI
  enum. `prefs_test.go` now round-trips every valid theme through PATCH/GET
  before checking invalid payloads.
- **Theme state.** `web/src/lib/theme.svelte.ts` expands `ThemePreference` and
  `THEME_PREFERENCES`, maps each palette to a base `light`/`dark` for
  Excalidraw, Sonner, and the Dark Tailwind variant, and writes
  `data-theme="<scheme>"` on `<html>` for named schemes. `api.ts`'s `UserPrefs`
  type matches.
- **Token blocks.** `web/src/app.css` adds complete shadcn + app token blocks
  for `:root[data-theme='solarized-light']`, `solarized-dark`, and `paper`.
  Solarized uses the canonical base03/base02/base3/base2 surfaces with
  base00/base01/base0/base1 text and blue/cyan/green/yellow/violet/magenta
  accents (adjusted where needed for readable contrast). Paper uses warm cream
  surfaces, sepia ink, and muted blue links.
- **Appearance UI.** `AppearanceSettings.svelte` lists System, Light, Dark,
  Solarized Light, Solarized Dark, and Paper in a two-column grid with icons;
  each still applies immediately and PATCHes `/api/v1/prefs`. Updated the
  dialog/appearance-page copy and `DESIGN.md`.

## Verified

- `bash scripts/build-web.sh` — build and embedded SPA copy pass.
- `cd web && npm run check` — 0 errors, 0 warnings.
- `cd web && npm test` — 44 tests passed.
- `cd server && go test ./... && go vet ./...` — pass, including the new theme
  persistence assertions and OpenAPI route validation.

## Learned

- Existing `.dark`/`.light` base classes still drive the Dark Tailwind variant
  and third-party widgets; named schemes can layer on top via a higher-specificity
  `:root[data-theme]` block without touching component code.
- Solarized Light's canonical base00 body text is slightly under 4.5:1 on base3,
  so the body token was darkened a touch while keeping the Solarized cast.

## Next

- Visually review the three new schemes on a note and the Appearance dialog in
  a browser (not done in this slice).
- Optionally add Appearance/theme assertions to the browser acceptance script.
