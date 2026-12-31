# Walkthrough: CLI attachment delete and light/narrow visual review

**Date:** 2026-12-29 · **Plan:** [CLI attachment delete and light/narrow visual review](../plans/2026-12-29-cli-attach-rm-visual-review.md)

## What changed

- **CLI client:** `cli/client/attachments.go` gained `AttachmentInfo` and
  `AttachmentDeleteResult` plus `AttachmentInfo()` and `DeleteAttachment()`
  methods. Paths are escaped per segment (`escapeVaultPath` moved to
  `client.go` and shared with whiteboards), and delete sends `If-Match`.
- **CLI command:** `lewnotes attach rm <path> --yes [--json]` added in
  `cli/cmd/lewnotes/attachments.go`, wired in `main.go`, and documented in the
  command catalog with `deleted`, `path`, `trash_path`, and `warnings` output
  keys. It accepts an exact vault path, a unique path suffix, or a unique
  filename; ambiguous refs exit `3`. Without `--yes` on a non-terminal stdin it
  refuses with a usage error. Stale ETags map to exit `5`.
- **Tests:** added `cli/client/attachments_test.go` for encoded paths and
  `If-Match`, and `TestAttachDeleteCLI` in `cli/cmd/lewnotes/cli_test.go` for
  usage guards, ambiguous refs, conflicts, suffix/basename resolution, JSON
  output, human output, and missing files.
- **Docs and smoke:** updated `cli/skills/lewnotes-cli/SKILL.md`, `README.md`,
  and `cli/testdata/scripts/cli.sh` (the live smoke now exercises `attach rm`
  and cleans up uploaded attachments). Refreshed the JSON golden files for
  `help`, `skills print`, and `completion bash`.

## Review results

- **Emulated light preference (1280×900):** `prefers-color-scheme: light`
  matches in the browser, but the app still reports `html.class = "dark"`,
  `color-scheme: dark`, and dark OKLCH backgrounds. There is no light token
  set or theme switch yet; `<html class="dark">` is hardcoded in
  `web/src/app.html` and `web/src/app.css` only defines dark tokens. A true
  light-theme review is blocked until light tokens and theme handling exist.
- **Narrow viewports (390×844 and 320×568):** with the mobile sidebar drawer
  open, all folders start collapsed (`aria-expanded="false"`, zero expanded).
  Expanding `attachments` shows `sketch.png`; the row menu and
  `Delete attachment?` dialog stay inside the viewport, actions remain visible
  without hover, and the page has no horizontal scroll. No visual defects were
  found in the collapsed sidebar, attachment menu, or delete dialog. The dialog
  stacks its actions on narrow widths with the destructive action first and
  Cancel below, matching the existing mobile dialog behavior.

## Verified

- `cd cli && go test ./... && go vet ./...` — passed.
- `cd cli && go test ./cmd/lewnotes -run TestGoldenJSON -update` — refreshed
  `cli/cmd/lewnotes/testdata/golden/{help,skills-print,completion-bash}.json`.
- `bash -n cli/testdata/scripts/cli.sh` — passed. The live smoke was not run
  against the owner instance; unit tests cover the command.
- Temporary CDP script ran against a throwaway server/temp vault and removed
  its screenshots after inspection; no browser exceptions.

## Learned / caveats

- **Light theme is not implemented** despite DESIGN.md's “Dark first, not dark
  only” principle: the root HTML class and CSS color-scheme force dark mode.
  Emulating light preference has no visual effect. Adding light tokens and
  theme switching would be a separate change touching app tokens, toasts,
  Excalidraw, and CodeMirror styling.
- The mobile sidebar sheet is rendered with `data-slot="sidebar"` and
  `data-mobile="true"` (not `data-slot="sheet-content"`), which is useful when
  targeting it from browser checks.
- Narrow drawer width resolves to 75vw (292.5px at 390, 240px at 320), so menu
  and dialog measurements should always be checked against the actual
  viewport.

## Next

- Decide whether to implement a real light theme and add a theme toggle/preference.
- Run the updated live CLI smoke against a disposable server when exercising
  `attach rm` end to end, including cleanup of uploaded attachments.
