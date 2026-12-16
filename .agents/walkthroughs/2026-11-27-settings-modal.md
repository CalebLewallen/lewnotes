# Settings modal

**Date:** 2026-11-27
**Status:** code complete; manual browser acceptance pending
**Depends on:** S5b

## What changed

- The sidebar footer is now two rows: **Settings** (opens a dialog) and **Sign
  out**. The `All notes`, `Instance`, `Tokens`, and live-status rows are gone.
- The sidebar header (instance name + `username · self-hosted`) is the home
  affordance: it still links to `/notes`, now with a hover background,
  `title="All notes"`, and an aria-label.
- New `web/src/lib/components/settings/SettingsDialog.svelte`: a two-pane
  dialog. Left is a vertical nav (Instance, Tokens) using ghost `Button`s with
  `aria-current`; right is a section header plus a scroll area.
- New `InstanceSettings.svelte` and `DeviceTokens.svelte` panels hold every
  control that used to live inline on the two settings pages. The route pages
  now render only `<svelte:head>` + their intro `<header>` + the panel, so the
  modal and the pages share one implementation and cannot drift.
- The **New token** button moved out of the tokens page header and into the
  panel, above the list/empty state, so both hosts show the same actions in the
  same place.
- `InstanceSettings` takes an optional `onOpenTokens`. In the modal the
  "tokens section" mention is a button that switches tabs; on the standalone
  page it stays a link to `/settings/tokens`.

## Behavior

- Tabs mount lazily on first visit (so the token list is not fetched unless
  shown) and then stay mounted, hidden, so a half-typed public URL survives a
  tab switch. Closing and reopening the dialog resets to Instance and drops the
  hidden panels, which refetches tokens next time.
- `Dialog.Title`/`Description` are `sr-only` ("Settings"); each panel's section
  heading is visible in the dialog header strip.
- `/settings/instance` and `/settings/tokens` still work unchanged as routes —
  the CLI login flow, README, spec, and skill docs link to them.

## Verification

- `cd web && npm run check`: 0 errors, 0 warnings.
- `bash scripts/build-web.sh`: pass; `server/internal/webui/dist` refreshed.

## What the next contributor should know

- No `/settings` route and no URL state; the modal is not deep-linkable. If
  that is wanted, add `?settings=instance|tokens` and seed `initialTab`.
- The token panel's three dialogs (create, show-once, revoke) are nested inside
  the settings dialog. Bits UI stacks dismissable layers, but this needs a real
  click-through: if Esc or the overlay closes the wrong layer, or scrolling
  locks behind them, lift those dialogs up into `SettingsDialog`.
- The close button is absolutely positioned at `top-4 right-4`, which is why
  the dialog header strip uses `pr-14`.
- Mobile nav stays vertical at `w-28`; switching to horizontal tabs under `sm`
  is a single-class change.
- This environment has no browser. Pending manual pass: open Settings from the
  offcanvas sidebar, tab switching with a dirty URL field, create/copy/revoke a
  token inside the modal, and a 390px width check.
