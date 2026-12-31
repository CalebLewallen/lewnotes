# Color scheme themes

**Date:** 2026-12-30
**Status:** complete

## Goal

Add Solarized Light, Solarized Dark, and Paper in addition to System, Light,
and Dark, selectable from Settings → Appearance and persisted per user.

## Decisions

- **Named values, server-validated.** Extend the existing per-user `theme`
  preference with `solarized-light`, `solarized-dark`, and `paper`. Keep
  `GET/PATCH /api/v1/prefs` unchanged otherwise and update the OpenAPI enum.
- **Light/dark base plus palette override.** `theme.svelte.ts` keeps resolving
  a base `light`/`dark` for Excalidraw, Sonner, and the Dark Tailwind variant,
  and sets `data-theme="<scheme>"` on `<html>` for named schemes. `app.css`
  supplies full token blocks under `:root[data-theme='...']` for each scheme.
- **Solarized** uses the canonical base03/base02/base3/base2 backgrounds with
  base00/base01/base0/base1 text and blue/cyan/green/yellow/violet/magenta
  accents, adjusted where needed for readable contrast. **Paper** uses a warm
  cream background, sepia ink, and muted blue links.

## Steps

- [x] Extend server validation, error copy, OpenAPI enum, and prefs tests.
- [x] Extend `api.ts` types and `theme.svelte.ts` preference/palette handling.
- [x] Add token blocks for solarized-light, solarized-dark, and paper in `app.css`.
- [x] Add the three new choices to `AppearanceSettings.svelte`.
- [x] Update Settings dialog/appearance page copy and `DESIGN.md`.
- [x] Run server tests/vet, web check/tests, and embedded build.

## Done when

- `cd server && go test ./... && go vet ./...` passes.
- `cd web && npm run check && npm test` passes.
- The Appearance picker lists all six choices and applies/saves each one.
