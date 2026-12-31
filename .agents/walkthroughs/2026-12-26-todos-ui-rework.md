# Walkthrough: todos UI rework

**Date:** 2026-12-26 · **Plan:** [todos UI rework](../plans/2026-12-26-todos-ui-rework.md) · **Spec:** §10.5, §12.2

Owner review of `/todos` asked for five changes; all are implemented in
`web/src/routes/(app)/todos/+page.svelte` plus pure helpers in
`web/src/lib/todos.ts`.

## What changed

- **Two add modes:** a `One line` / `Fields` toggle above the quick-add form.
  One-line stays the raw `todo.txt` input. Fields mode has separate label,
  priority, due date, projects, contexts, and file inputs; it composes the
  line (`(A) label +project @context due:YYYY-MM-DD`) before posting.
- **Refocus:** the active task input is bound and focused after an add
  completes (success or error), and when toggling add mode.
- **Checkboxes removed:** completion is no longer a checkbox. Each row has a
  far-right `Mark Done` / `Reopen` button that still refetches the note ETag
  and sends `line_hash` with the PATCH.
- **Detail dialog:** clicking anywhere on a row (the label stretches over the
  row; the source link and Mark Done button stay above it) opens a `Dialog`
  with label, priority (disabled for completed todos), due date, projects, and
  contexts inputs. Saving sends only changed fields; a label edit rebuilds the
  description with existing project/context/due/metadata tokens so nothing is
  lost. 409/412 conflicts refresh the list and show the message in the dialog.
- **Labels:** displayed labels now strip trailing `+project`, `@context`,
  `due:`, and `key:value` tokens instead of repeating them next to badges.
- **Server ordering fix:** `todos.Apply` replaces `description` before applying
  `due` so a combined label + due PATCH no longer restores the old due token.

## Verified

- `cd web && npm test` — 20 tests pass (14 in `todos.test.ts`, including label
  extraction, line composition, and patch building tests).
- `cd web && npm run check` — 0 errors, 0 warnings.
- `cd web && npm run build` — static build succeeds (known SvelteKit alias
  deprecation warnings remain).
- `cd server && gofmt -l internal/todos && go test ./internal/todos ./internal/api && go vet ./...` — pass, including a new combined description + due test.

## Not verified

- No browser/visual pass was performed. The owner should check the add mode
  toggle and refocus, row click/dialog save, and the far-right Mark Done
  button in the running UI.
