# Plan: project hubs in CLI, web UI, and agent skill

**Status:** ✅ complete · **Started:** 2026-12-31 · **Spec:** [`../../lewnotes-spec.md`](../../lewnotes-spec.md)

Goal: make the project-hub workflow practical for humans and agents. A project
hub is a note whose frontmatter has `project: <key>`; its body is the stable
brief, with decisions/references linked as notes and tasks referencing it via
todo `+<key>` tokens and `note:<ref>` metadata.

## Steps

1. **Server PATCH fix:** `PATCH /notes/{id}` `set_frontmatter` rebuilds content
   after the op (currently a frontmatter-only patch is a no-op) and removes keys
   set to `null`, so marking/unmarking works conditionally. Tests + OpenAPI note.
2. **CLI:** `project new <title> [--key] [--folder] [--path] [--body|--stdin]`
   creates a hub note with `project: <key>` frontmatter and starter template;
   `project mark <ref> <key>` / `project unmark <ref>` edit frontmatter via
   `set_frontmatter` with `If-Match`. Catalogue, client types, and tests.
3. **Web UI:** `/projects` page lists hubs from `GET /api/v1/projects` with
   open/done counts, hub/task links, and a **New project hub** dialog that
   creates the note with frontmatter `{title, project}` and the same template.
   Sidebar + command palette entry; `api.createNote` accepts `frontmatter`.
   Helpers and tests.
4. **Agent skill:** document the hub workflow (`project new/mark/unmark/list`,
   read-hub-first loop, links, and tags for cross-cutting facets).
5. **Docs + checks:** spec/DESIGN updates, golden refresh, server/CLI/web
   checks, embedded SPA rebuild, walkthrough.

## Status

| Step | Status |
|---|---|
| Server PATCH set_frontmatter fix + null delete + tests/OpenAPI | ✅ |
| CLI project new/mark/unmark + catalogue + tests | ✅ |
| Web `/projects` page/dialog/nav/palette + tests | ✅ |
| Agent skill update | ✅ |
| Docs, checks, embedded SPA, walkthrough | ✅ |
