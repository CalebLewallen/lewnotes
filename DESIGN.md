# lewnotes — web design system

**Status:** v0.5, slices S4d–S8. Dark-first, keyboard-friendly, mobile-tolerant. UI primitives come from shadcn-svelte; custom components require a recorded exception.
**Spec:** [`lewnotes-spec.md`](lewnotes-spec.md) §12.

## Principles

1. **The note is the interface.** Chrome recedes: one sidebar, one reading column, no dashboards.
2. **Readable at arm's length.** 16px body, 1.75 line height, a measured column (max 48rem), restrained color.
3. **Density without noise.** File trees and lists use compact rows and hairline dividers instead of cards inside cards.
4. **Every state is named.** Loading, saving, unsaved, offline, unresolved, ambiguous, conflict, and error all have explicit copy.
5. **Dark first, not dark only.** Tokens are defined in OKLCH so a light theme is a token swap, not a rewrite.
6. **Touch is tolerated, not optimized.** Sidebar becomes a drawer under 768px; no hover-only actions.

## Tokens

Defined in `web/src/app.css`. Dark is the default (`:root, .dark`); the `.light` block swaps the same semantic tokens, and the `[data-theme]` blocks add named color schemes: **Solarized Light**, **Solarized Dark**, and **Paper** (warm cream with sepia ink). Code, tables, links, editor syntax, and Excalidraw surfaces follow the resolved base theme. Users pick System, Light, Dark, Solarized Light, Solarized Dark, or Paper in **Settings → Appearance** (`/settings/appearance`); the choice is stored per user through `GET/PATCH /api/v1/prefs` and cached in `localStorage` for signed-out screens.

| Token | Value (OKLCH) | Use |
|---|---|---|
| `surface` | `0.16 0.006 285` | page background |
| `surface-raised` | `0.21 0.007 285` | sidebar, inputs, code blocks |
| `border-subtle` | `0.28 0.008 285` | hairlines, dividers |
| `muted` | `0.68 0.01 285` | metadata, paths, hints |
| text | `neutral-100` | primary copy |
| accent (links) | `0.78 0.11 235` | note links, focus affordances |
| ghost link | `0.7 0.09 70` | unresolved wikilink that creates a note |
| ambiguous link | `0.72 0.08 300` | link with more than one shortest match |
| danger | `rose-300` on `rose-950/40` | form, save, and conflict errors |

Typography: system sans for UI, system mono for paths, ids, diffs, and code. Type scale: 3xl page title, xl section, base body, sm controls, xs metadata, 10–11px labels with letter spacing for eyebrows.

Spacing: 4px base. Content padding 20px mobile / 32px desktop. Vertical rhythm follows the reading scale (16px between paragraphs, 32px before headings).

## Components

- **App shell** — shadcn `Sidebar.Provider` and `Sidebar.Root` (18rem) plus the reading column. The generated mobile sidebar sheet replaces the hand-built drawer and scrim. Search, Todos, Projects, and Trash sit above the tree; the active row is marked current on `/todos` and `/projects`. The live connection indicator stays in `Sidebar.Footer`.
- **Tree** — flat list derived from the nested `/tree` response inside `Sidebar.Menu`. The API orders files before folders in every directory, so notes sit directly under their parent and sibling folders follow. Folders collapse with a chevron, and a `Collapse all`/`Expand all` control sits above the tree. Every row carries a type icon: open/closed folders, notes (a todo icon when the file matches `todos.globs`, otherwise a note icon), whiteboards, and generic files. Folder labels use the same text size and weight as note labels instead of uppercase tracking. Notes and folders are draggable between folders; while dragging, folders highlight as drop targets and a `Move to vault root` zone appears. Folder actions use `DropdownMenu` for inline new note/whiteboard/folder creation and rename; note and whiteboard actions use `DropdownMenu` with Rename (renaming a board moves it atomically and rewrites inbound embeds). Notes navigate; boards open `/w/<path>`; attachments open in a new tab. The palette creates new notes, whiteboards, and folders inside `inbox/`: it offers the inbox and its subfolders as parents, never the vault root. Whiteboards created in the sidebar open the editor after creation; `attachments/` offers no note or whiteboard creation because it is upload-only (the server rejects notes there). Refreshed by SSE.
- **Note surface** — no read/edit split. The note opens as a borderless, always-editable document: title, tag chips, and a live body. There is no editable path field; the sidebar owns paths.
- **Title and attributes** — the large title is a shadcn `Textarea` styled as a heading, editing frontmatter `title`. Committing it (blur or Enter) saves first, then moves the note to a matching sanitized filename in the same directory and rewrites inbound links. Tags use `Badge`. **Properties** is a `Popover` with `Field`, `Input`, `NativeSelect`, `Checkbox`, and `Textarea`. `id` and location stay server-managed.
- **Live body** — one CodeMirror pane (`MarkdownEditor`, approved custom exception). The surface fills the remaining viewport; clicking its blank area places the cursor on the nearest line. Headings, emphasis, inline code, quotes, lists, links, images, and GFM tables render as you type; a table stays editable while the cursor is inside it. Fenced code is syntax-highlighted for common languages. Formatting marks appear only on the cursor's line. Markdown remains the storage format. Pasting clipboard files or dropping files on the editor uploads them to `/attachments` and inserts the returned markdown on its own line at the caret (or drop position); a dashed overlay reads “Drop to upload and embed” while dragging. The header badge shows `Uploading…`, and oversize/type/upload failures appear in a dismissible `Alert` above the save error area.
- **Whiteboards** — sidebar board nodes link to `/w/<path>`; `![[*.excalidraw]]` embeds render a lazily loaded read-only Excalidraw preview inside the live editor and link to the editor route. The editor route mounts Excalidraw full-bleed in the main content area (no reading-column max width or clamped canvas height) under a compact toolbar, debounces saves at 1.5 s, sends `If-Match`, and surfaces `412` conflicts with reload/overwrite `Alert` actions. Double-clicking the title in the toolbar edits the filename inline (Enter/blur commits, Esc cancels; pending edits save first), and the sidebar and palette Rename actions use the same move endpoint.
- **Inline tags** — `#tag` is styled as a tag; headings remain a `#` followed by a space.
- **Link completion** — typing `[[` opens note completion backed by the live sidebar tree and inserts a wikilink with its closing brackets.
- **Command palette** — `Command.Dialog` with debounced `/search`, typed results, `<mark>` snippets, keyboard selection, and result navigation. Todo hits show `path:line` and open their source note; the results key includes the line because todo hits carry no note ID. The root step also lists sidebar actions, including Todos and New whiteboard. New note/whiteboard/folder and rename use stepped `Command.*` lists: choose a parent or target (notes, whiteboards, and folders are rename targets), then type the name and press `Enter`; `Back` returns one step.
- **Projects** — `/projects` lists project hub notes from `GET /api/v1/projects` with a `+key` badge, path, open/done todo counts, and `Open hub`/`Tasks` actions (the latter links to `/todos?project=<key>`). **New project hub** opens a `Dialog` with project name, key (auto-derived from the title until edited), inbox folder, and optional brief; creation `POST`s `/api/v1/notes` with frontmatter `{title, project}` and a starter template (Brief, Decisions, References, Tasks), then opens the hub note. SSE note/tree/rescan/resync events refresh the list. The command palette exposes Projects and New project hub. A note with frontmatter `project: <key>` is a hub and keeps its "Project tasks +key" link on the note page.
- **Todos** — `/todos` uses `NativeSelect` filters for status (`open`/`done`/`all`), project, context, and priority, plus a date `Input` for `due_before` and a Clear action; `?project=<key>` seeds the project filter (used by project notes' "Project tasks" link). Adding has two toggleable modes: a one-line quick-add input for raw `todo.txt` syntax and a multi-field form with separate label, priority, due date, project, context, and description-note inputs; the target file is editable in both and the task input regains focus after Enter. The form reads the file's ETag before posting so existing files send `If-Match`. Rows are compact `Item` rows with priority/project/context `Badge`s, amber overdue due dates, a mono `path:line` link to the source note, and a far-right `Mark Done`/`Reopen` button (refetching the note ETag and sending `line_hash` with the PATCH). Resolved project badges and the `note:` description chip link to their notes; unresolved links stay plain/flagged. No checkboxes: completion is a single-row action. Clicking a row opens a `Dialog` with separate label, priority, due date, projects, contexts, and description-note fields; saving sends only changed `set`/token fields and preserves existing metadata tokens when the label changes. 409/412 conflicts and add errors surface in `Alert`s (or the dialog for detail saves) and refresh the list. SSE `todo.*`, note, tree, rescan, and `resync` events refresh the list; projects/contexts refresh after mutations. A note with frontmatter `project: <key>` is a project hub and shows a "Project tasks" link into the filtered todo view.
- **Dialogs** — shadcn `Dialog` for ghost-note creation and the command palette. Sidebar create/rename is inline. One primary action per dialog; focus enters the first field; Esc closes.
- **Conflict panel** — shadcn `Card` and `CodeBlock` diff lines (added/removed) for server-vs-yours, plus `Button` reload/overwrite actions. No automatic merge. The client-side `lineDiff` algorithm stays.
- **Backlinks / unresolved links** — sections below the body, separated by hairlines.
- **Buttons and fields** — `Button` variants (`default`, `outline`, `ghost`, `destructive`) and `Field` + `Input` + `Textarea` + `NativeSelect` + `Checkbox`. There are no `btn-*` or `.field` utility classes. The live body uses `.markdown-editor`.
- **Toasts** — Sonner `Toaster`, mounted once in the app layout, following the resolved light/dark theme.
- **Appearance settings** — the Settings dialog opens on an Appearance tab with System, Light, Dark, Solarized Light, Solarized Dark, and Paper choices for every signed-in user; switching applies immediately, persists via `/api/v1/prefs`, and updates Excalidraw, CodeMirror, toasts, and shiki code blocks.
- **Empty and error states** — `Empty` for empty collections, `Alert` for save/conflict/form/upload errors, each with one action; never a blank pane.

## Keyboard

| Key | Action |
|---|---|
| `⌘K` (macOS) / `Alt-K` (Windows, Linux) | open/close the command palette |
| `/` | open the command palette when focus is not in a field |
| `⌘/Ctrl-click` | follow a link from the live body |
| `Enter` in the title | commit the title and sync the filename |
| `⌘S` / `Ctrl-S` | save immediately |
| `↑` / `↓`, `Enter` | move through and run palette commands or open results |
| `Esc` | close a dialog or the palette |
| `Tab` / `Shift+Tab` | traverse sidebar, filter, content links |
| `Enter` | follow focused link / submit form |

Global shortcuts are suppressed while a dialog is open. `g n` / `g t` navigation is intentionally deferred.

## Autosave and conflicts

- Autosave starts 900ms after the last body or attribute change; the note is always editable. The top line shows `Saving…`, `Unsaved changes`, or `Saved`.
- Title edits are saved like any attribute. The filename move runs only when the title is committed, so typing does not churn paths.
- Every write sends the ETag it started from as `If-Match`. A `412` never writes; the conflict panel fetches the current note and shows a client-side line diff.
- **Reload server version** discards local text after confirmation. **Overwrite with mine** deliberately writes against the server's current ETag; if the note changes again, the panel refreshes.
- Dirty navigation is held: the note saves first, then the destination opens. Browser refresh/close warns while dirty.
- External SSE changes reload a clean note in place. If the editor is dirty, a banner offers Review difference or Reload.
- Attachment uploads do not block autosave. Successful uploads insert the embed into the body, which autosaves like any other edit; failed uploads leave the body unchanged and show an `Alert` until dismissed.
- A ghost link opens a create dialog prefilled from the source note's directory. Creating it refreshes the current note so the resolved link and backlink appear immediately.

## Layout and breakpoints

- **≥768px:** persistent sidebar, borderless note column centered in the remaining width (wider than the list view).
- **<768px:** top bar with menu/search; drawer overlays at 85vw max; content full width with 20px gutters; live editor, popover, and diff stay inside their containers.
- Target check: 390px wide with no horizontal page scroll. Code blocks, tables, and diffs scroll inside their own containers.

## Deliberate exclusions

- The live layer does not render every construct: footnotes and rich embeds may still read as source.
- The conflict diff is computed in the browser from two note revisions. A server-side `diff_base` diff endpoint remains deferred.
- The palette is the search and command surface; a full `/search` page is not built.
- Generic attachment text search (`has:attachment`) remains a later slice. The TUI is out of scope for v1 and may return later. A persistent mobile capture button and swipe-to-complete gestures are deferred.
- The SPA is embedded, but CSP/security-header hardening is S10.
