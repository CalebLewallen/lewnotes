# Walkthrough: note ↔ todo relationships and project notes

**Date:** 2026-12-28 · **Plan:** [note-todo projects](../plans/2026-12-28-note-todo-projects.md)

## What changed

- **Ontology (spec decision #28):** a note is the universal long-form context
  entity. Frontmatter `project: <key>` turns any note into a project; todo
  `+<key>` tokens resolve to it. A todo links its task description note with
  metadata `note:<note-id-or-path>` (ULID or vault-relative path, no spaces).
- **Server:** `todos.Change`/PATCH `set.note` edits the `note:` token in place
  (byte-faithful, preserves spacing/trailing whitespace). `index.ProjectNotes`
  derives project roles from frontmatter. Todo list/add/patch/move/search attach
  `links.projects[]` (resolved/unresolved) and `links.note`. `GET /api/v1/projects`
  lists project notes with open/done counts; `/todos/projects` includes the
  resolved note. OpenAPI updated.
- **CLI:** `todo add --note`, `todo edit --note/--clear-note` (and
  `--set note=`), `project list`; catalogue, skill, and goldens refreshed.
- **Web:** `/todos` rows link resolved project badges and the `note:` chip,
  fields mode and detail dialog edit the description note, and `?project=` seeds
  the filter. Notes with `project:` show a "Project tasks" link.
- **Embedded SPA:** rebuilt into `server/internal/webui/dist`.

## Verified

- `cd server && go test ./... && go vet ./...` (includes new
  `TestProjectAndDescriptionNoteResolution` and `TestProjectsAndTodoLinksAPI`).
- `cd cli && go test ./...` (goldens updated, CLI `--note` and `project list`
  covered).
- `cd web && npm test` (21 tests), `npm run check` (0/0), `npm run build`.
- `scripts/build-web.sh` + `go test ./internal/webui`.

## Learned / caveats

- `note:` metadata is whitespace-free by todo.txt tokenization, so note paths
  containing spaces cannot be referenced; prefer the stable note ULID.
- Renaming a note keeps a ULID `note:` link resolved, but a path-based link
  becomes unresolved (raw token is preserved; no automatic rewrite).
- Duplicate frontmatter project keys resolve deterministically to the first
  note by path; duplicate `+project` tokens on a line collapse in `links`.
- No browser/visual pass was run; the owner should check chips, dialog note
  editing, project-note "Project tasks" navigation, and `?project=` filtering.

## Next

- Manual browser acceptance for this slice and prior `/todos` changes.
- Consider review UI for unresolved note/project links and a project-note task
  list inline on the note page.
- Next build slice: S8 whiteboards.
