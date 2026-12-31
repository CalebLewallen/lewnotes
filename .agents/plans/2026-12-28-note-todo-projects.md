# Plan: note ↔ todo relationships and project notes

**Status:** ✅ complete · **Started:** 2026-12-28 · **Spec:** [`../../lewnotes-spec.md`](../../lewnotes-spec.md)

Goal: make the relationship between a todo, its long-form note, and its project
a first-class, file-backed part of the vault so a human and an agent can pair on
the same data.

## Ontology

- A **note** is the universal long-form context entity (stable ULID, mutable
  path, markdown body).
- A **project** is a role a note plays. Adding frontmatter `project: <key>`
  marks the note as a project; `<key>` is the token used by todo `+project`
  lines. There is no separate project file type or directory.
- A **todo** keeps its bare `todo.txt` line:
  - existing `+project` tokens reference project notes by key;
  - metadata `note:<ref>` (note ULID or vault path) links the task's long-form
    description note.
- Both links are resolved at read time through the index and returned on todo
  items as `links.projects[]` and `links.note`. Missing targets stay visible as
  `unresolved`, like ghost wikilinks.
- The todo line remains the source of truth; project frontmatter is the source
  of project identity. Files can be edited/rebuilt without losing links.

## Slice

1. **Format + service:** `PATCH /todos` accepts `set.note`; parser edits
   `note:` metadata byte-faithfully. Index exposes project notes
   (`project:` frontmatter). Todo service resolves project and note links and
   returns them on list/add/patch/move/search.
2. **Projects API:** `GET /api/v1/projects` lists project notes with open/done
   todo counts. Enrich `GET /api/v1/todos/projects` with resolved note info.
3. **OpenAPI:** document `links`, `set.note`, `/projects`, and enriched project
   counts in the same change.
4. **CLI:** `todo add --note`, `todo edit --note/--clear-note` (plus
   `--set note=`), and `project list`; catalogue/skill/goldens updated.
5. **Web:** `/todos` shows linked project notes and description-note chips
   with navigation, edits `note` in add/detail forms, and accepts
   `?project=<key>` from project notes. Project notes get a "View tasks" link.
6. **Docs:** spec vocabulary/§8.1/§10.4/decision log, DESIGN.md, walkthrough.

## Status

| Step | Status |
|---|---|
| Format + service: `set.note`, parser metadata edit, link resolution | ✅ |
| Projects API `GET /projects` + enriched `/todos/projects` | ✅ |
| OpenAPI updated | ✅ |
| CLI `--note`, `--clear-note`, `project list`, goldens/skill | ✅ |
| Web linked chips, note fields, `?project=` filter, project-note link | ✅ |
| Docs, walkthrough, embedded SPA rebuild | ✅ |

## Done when

- Server/CLI/web tests, `go vet`, `npm run check`, and `npm run build` pass.
- A project note (`project: kitchen`), a description note, and a todo
  (`+kitchen note:<id>`) resolve in API/CLI/web; renaming/moving the linked
  note keeps the ULID link working; deleting it reports `unresolved`.
- Plan and walkthrough updated; embedded web dist rebuilt.
