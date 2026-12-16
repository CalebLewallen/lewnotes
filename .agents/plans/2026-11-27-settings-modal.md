# Plan: in-app settings modal

**Status:** proposed · **Started:** 2026-11-27 · **Depends on:** S5b (instance settings, device tokens)

## Goal

Turn the sidebar footer into two stacked rows — **Settings** and **Sign out** — and
open settings in a modal with a vertical section nav (Instance, Tokens) instead of
navigating away.

The modal must show exactly the same controls as the standalone pages, not a
simplified copy. `All notes` leaves the footer; the sidebar header (already a link
to `/notes`) becomes the explicit home affordance.

## Current state

- `web/src/routes/(app)/+layout.svelte`
  - Footer (`~line 657`): `Sidebar.Menu` with `All notes`, `Instance`, `Tokens`,
    `Sign out` as icon rows.
  - Header (`~line 497`): `<a href="/notes">` around the instance name and
    `username · self-hosted`, with no hover affordance.
  - Sidebar is `collapsible="offcanvas"`, so no icon-only mode to design for.
- `web/src/routes/(app)/settings/instance/+page.svelte` — all state and markup
  inline: load/save public URL, health probe, "Connect a machine" copy command,
  server info.
- `web/src/routes/(app)/settings/tokens/+page.svelte` — inline state and markup
  plus three nested `Dialog`s (create, show-once, revoke). The **New token**
  button lives in the page `<header>`, outside the list markup.
- No `settings/+layout.svelte`; each page owns its `<svelte:head>` and `<header>`.
- Both URLs are referenced from the CLI login flow
  (`cli/cmd/lewnotes/login.go`), README, the CLI skill text, `lewnotes-spec.md`,
  and the instance page's own "tokens page" link. They must keep working.

## Approach

### 1. Extract the page bodies into shared panel components

New directory `web/src/lib/components/settings/` (flat components are the norm
elsewhere, but these are a family and the folder keeps the layout readable):

- `InstanceSettings.svelte` — move the `<script>` block and everything from the
  `{#if loading}` block to the end of `/settings/instance/+page.svelte`. Accept an
  optional `onOpenTokens?: () => void`. When provided, the "tokens page" inline
  link renders as a button that calls it; when absent it stays an
  `<a href="/settings/tokens">` so the standalone page keeps cross-linking.
- `DeviceTokens.svelte` — move the `<script>` block and the list/empty/status
  markup, including its three nested dialogs. Move the **New token** button out
  of the page header into a small flex row above the list/empty state, so the
  page and modal present the same actions in the same place.

The two route pages become:

```svelte
<svelte:head><title>Instance · lewnotes</title></svelte:head>
<header>…existing intro copy…</header>
<InstanceSettings />
```

with the same shape for tokens. Page-level `<header>` copy stays in the routes
because it is page chrome (uppercase eyebrow, `h1`, long description), not a
control. No markup is duplicated: the panel is the single implementation.

### 2. New `web/src/lib/components/settings/SettingsDialog.svelte`

- Props: `open = $bindable(false)`, `initialTab: 'instance' | 'tokens' = 'instance'`.
- `Dialog.Root` + `Dialog.Content` with
  `class="overflow-hidden p-0 max-h-[85vh] sm:max-w-3xl"` (twMerge drops the
  default `p-6`/`gap-6`/`max-w-md`).
- Layout: `<div class="flex max-h-[85vh] min-h-[26rem]">`
  - Left: `<nav class="bg-muted/40 flex w-28 shrink-0 flex-col gap-1 border-r p-2 sm:w-40">`
    with two `Button variant="ghost"` rows, `size="sm"`, `justify-start`,
    `ServerIcon`/`KeyRoundIcon`, `aria-current={tab === 'x' ? 'page' : undefined}`,
    active styling `bg-background text-foreground shadow-xs` vs
    `text-muted-foreground`.
  - Right: a header strip with the active section's title and one-line
    description, then `<div class="min-w-0 flex-1 overflow-y-auto p-5 sm:p-6">`.
- Accessibility: `Dialog.Title` is "Settings" (`sr-only`), `Dialog.Description`
  `sr-only`, since each panel renders its own visible section heading. Keeps the
  close button and Esc behavior from the existing `Dialog.Content`.
- Panel mounting: render a panel only after its tab has been visited, then keep
  it mounted and toggle with `class:hidden`. This preserves a half-typed public
  URL when switching tabs and avoids fetching tokens before they are shown.
- Reset `tab` to `initialTab` whenever `open` flips to true, so opening from the
  sidebar is predictable.

### 3. Sidebar footer and header

- Footer: two `Sidebar.MenuItem` rows in one `Sidebar.Menu` —
  - **Settings** (`SettingsIcon`) → `onclick={() => (settingsOpen = true)}`,
    `aria-haspopup="dialog"`;
  - **Sign out** unchanged.
  Drop the `All notes`, `Instance`, `Tokens` rows.
- Header: keep the existing `/notes` anchor but make it read as a home button:
  `-mx-2 rounded-md px-2 py-1.5 hover:bg-sidebar-accent`,
  `title="All notes"`, `aria-label="{instance} — all notes"`. The instance name
  stays the visible label; mobile header link is untouched.
- Mount `<SettingsDialog bind:open={settingsOpen} />` next to `SearchPalette`.

### 4. Scope boundaries

- No route or API removal. `/settings/instance` and `/settings/tokens` remain
  functional, share the panels, and stay valid link targets for the CLI, docs,
  and the palette's `All notes` command.
- No new `/settings` index route; the modal is not URL-addressable. (If deep
  linking is wanted later, add `?settings=instance|tokens` and seed the tab.)
- Command palette is unchanged: it keeps its own `All notes` and `Sign out`
  commands; add `Settings` only if it is wanted later.
- Docs: add `.agents/walkthroughs/2026-11-27-settings-modal.md` after
  implementation; `lewnotes-spec.md` keeps describing both pages, plus one
  sentence that the sidebar opens them in a modal.

## Decisions and trade-offs

- **Shared panels over duplicated markup.** The "identical options" requirement
  is enforced structurally: one component, two hosts.
- **New token moves into the panel.** Without this, the button would exist only
  in the page header and the modal would be missing an action, or the button
  would be duplicated.
- **Lazy then persistent panels.** Costs keeping hidden DOM alive, buys draft
  preservation and no refetch on tab flips. Token data still refreshes only on
  mount (today's behavior); add a refresh on tab activation if that feels stale.
- **Nested token dialogs stay where they are.** They portal above the settings
  dialog. Bits UI stacks dismissable layers, but this needs a real click-through;
  fallback if focus/scroll locks: lift the three dialogs into `SettingsDialog`
  and drive them from a small token-panel callback.
- **Mobile nav stays vertical** at `w-28` with the dialog nearly full width.
  Alternative (horizontal tabs under `sm`) is a one-class change if the narrow
  column looks cramped.
- **Password managers / autofill** see the same inputs as before; no new fields.

## Files

| File | Change |
|---|---|
| `web/src/lib/components/settings/SettingsDialog.svelte` | new modal shell + vertical nav |
| `web/src/lib/components/settings/InstanceSettings.svelte` | extracted from instance page |
| `web/src/lib/components/settings/DeviceTokens.svelte` | extracted from tokens page; New token moved in |
| `web/src/routes/(app)/settings/instance/+page.svelte` | header only + panel |
| `web/src/routes/(app)/settings/tokens/+page.svelte` | header only + panel |
| `web/src/routes/(app)/+layout.svelte` | footer rows, header home styling, dialog mount |
| `.agents/walkthroughs/2026-11-27-settings-modal.md` | new walkthrough note |
| `server/internal/webui/dist/**` | regenerated embedded SPA |

## Steps

1. Extract `InstanceSettings.svelte`; slim the instance route to `<svelte:head>` +
   header + panel; confirm the standalone page still loads/saves.
2. Extract `DeviceTokens.svelte`; move the New token row into the panel; slim the
   tokens route; confirm create/copy/revoke on the standalone page.
3. Build `SettingsDialog.svelte` with the vertical nav, section header, scroll
   area, and lazy-mounted panels.
4. Rewire the sidebar footer to Settings + Sign out, mount the dialog in the
   layout, and add the header home affordance.
5. `cd web && npm run check`; fix any prop/typing fallout.
6. `bash scripts/build-web.sh` to refresh `server/internal/webui/dist`.
7. Manual browser pass (below); write the walkthrough note.

## Done when

- `cd web && npm run check` → 0 errors, 0 warnings.
- `bash scripts/build-web.sh` → passes; dist refreshed and contains the modal
  (no footer `Instance`/`Tokens` rows).
- Footer has exactly Settings and Sign out; Settings opens the modal without a
  route change.
- Modal shows Instance and Tokens sections with the same controls as the pages:
  test/save public URL, copy login command, create token (one-time display),
  copy, revoke.
- Switching tabs preserves typed-but-unsaved values; reopening resets to Instance.
- Esc and the close button dismiss it; focus returns to the Settings row.
- Header link goes to `/notes` from any route and shows a hover affordance.
- Standalone `/settings/instance` and `/settings/tokens` still render their
  headers plus the shared panel, and the instance page's "tokens page" link works
  both as a link (page) and as a tab switch (modal).
- 390px width: modal fits with no horizontal scroll, nav usable, token list
  readable.

## Risks / manual checks

- Nested dialog layering inside the settings modal (create/copy/revoke).
- `onMount` fetching inside a hidden (previously visited) tokens panel.
- Offcanvas sidebar on mobile: footer rows must remain reachable with the sheet
  open.
- No browser in this environment, so everything above the type check and build
  is a manual pass for the user.
