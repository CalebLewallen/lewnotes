# Walkthrough: project hubs in CLI, web UI, and agent skill

**Date:** 2026-12-31 · **Plan:** [project hubs](../plans/2026-12-31-project-hubs.md)

## What changed

- **Server:** `PATCH /notes/{id}` `set_frontmatter` now rebuilds `content` after
  the op (a frontmatter-only patch was previously a no-op), and a `null` value
  removes that frontmatter key. `PATCH` OpenAPI schema notes the null removal.
  Added `TestPatchSetFrontmatter` for mark/unmark with body and `id` preserved.
- **CLI:** `lewnotes project new <title> [--key] [--folder] [--path]
  [--body|--stdin]` creates a hub under `inbox/` (default folder `projects`)
  with `project: <key>` frontmatter and a Brief/Decisions/References/Tasks
  template. `project mark <ref> <key>` and `project unmark <ref>` edit the
  frontmatter with `If-Match`; keys are lowercased and whitespace-free.
  `cli/client` gained `CreateNoteInput.Frontmatter` and
  `PatchOp.Frontmatter`. Catalogue, CLI flow test, and JSON goldens refreshed.
- **Web:** `api.createNote` accepts `frontmatter`. New `/projects` page lists
  `GET /api/v1/projects` hubs with key badge, path, open/done counts, and
  `Open hub`/`Tasks` actions. **New project hub** dialog takes name, key
  (auto-derived until edited), inbox folder, and optional brief, creates the
  note with frontmatter `{title, project}` and the same template, then opens
  the hub note. Sidebar and command palette expose `/projects` and
  `/projects?new=1`; SSE refreshes the list. Helpers and tests added.
- **Skill/docs:** `cli/skills/lewnotes-cli/SKILL.md` documents the hub
  workflow, read-hub-first loop, and tags for cross-cutting facets; spec
  screen/command tables and `DESIGN.md` updated.
- **Embedded SPA:** rebuilt into `server/internal/webui/dist`.

## Verified

- `cd server && gofmt -l . && go vet ./... && go test ./...` passed (includes
  `TestPatchSetFrontmatter`).
- `cd cli && gofmt -l . && go test ./...` passed (includes
  `TestProjectHubCLIFlow`; `TestGoldenJSON` refreshed help/skills goldens).
- `cd web && npm run check && npm test` passed (0 errors/warnings, 47 tests).
- `scripts/build-web.sh` + `go test ./internal/webui` passed.

## Learned / caveats

- `set_frontmatter` still re-marshals the whole frontmatter map (existing
  behavior), so marking an existing note may normalize YAML ordering/quoting.
  Creating a hub through the API avoids touching an existing block.
- The web UI creates hubs and lists them; marking/unmarking an existing note is
  available through Properties or the CLI/API. No browser/visual pass was run,
  so the owner should check `/projects`, the dialog, sidebar row, and palette
  actions.
- Re-run `lewnotes skills install` (or the installer skill prompt) on machines
  with an older installed copy of the agent skill.

## Next

- Manual browser acceptance for `/projects` and the new-hub dialog.
- Consider a note-page quick action to mark/unmark an existing note as a hub.
