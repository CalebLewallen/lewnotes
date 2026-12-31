# Walkthrough: attachments + todos API and CLI

**Date:** 2026-12-23 · **Plan:** [cli attach/todos](../plans/2026-12-23-cli-attach-todos.md) · **Spec:** §8.1, §8.3, §10.3, §10.4, §13.1

## What changed

- `server/internal/todos`: bare `todo.txt` parser/serializer with token spans.
  `Apply` edits priority, completion, due, description, projects, and contexts
  in place while preserving spacing, unknown metadata, and trailing whitespace.
  File-level service handles `<file>:<line>` addressing (frontmatter skipped,
  line numbers are 1-based file lines), `If-Match`, line-hash `409` conflicts,
  events, projects/contexts counts, and moving lines between files.
- `server/internal/attachments`: upload validation (size limit, MIME allowlist,
  sanitized names, folder safety, collision suffixes, `original`/`hashed` name
  strategies), atomic writes, and listing with orphan state from the links
  index (`index.AttachmentReferenced`).
- API: `POST/GET /api/v1/attachments`, `GET/POST/PATCH /api/v1/todos`,
  `POST /api/v1/todos/move`, `GET /api/v1/todos/{projects,contexts}`; OpenAPI
  entries and route coverage; `GET /meta` features updated; `/files/{path}`
  already served stored attachments. `notes.Service.ReindexFile` lets todo
  writes keep notes/links in sync.
- CLI: `cli/client` multipart attachment upload, attachment list, and todo
  methods. New commands `lewnotes attach <file> [--folder]`,
  `lewnotes attach list [--orphaned]`, and
  `lewnotes todo list|add|done|undone|edit|projects|contexts`.
  Catalogue, completions, skill (`lewnotes-cli`), and golden JSON outputs
  updated.

## Verified

- `cd server && go vet ./... && go test ./...` — pass, including parser
  round-trip/mutation goldens, service tests, API flow tests, oversize `413`,
  unsupported MIME `415`, traversal folder `400`, stale line hash `409`,
  `If-Match` `412`/`428`, and orphan-after-note-delete.
- `cd cli && go vet ./... && go test ./...` — pass, including fake-server todo
  and attachment flows, stale line-hash exit `5`, usage errors exit `2`, and
  refreshed golden outputs for `help`, `todo list/projects/contexts`, and
  `attach list`.
- Live disposable server on `127.0.0.1:8099` with a temp vault/data/config:
  setup → token → `login --token-stdin`; uploaded a PNG with `--folder
  notes/kitchen`, confirmed file on disk, `attach list --orphaned` reported it
  orphaned, embedded it in a new note via `note new`, confirmed orphan list
  dropped to 0 and full list showed `orphaned:false`; ran `todo add` (new
  `todo.md` with frontmatter id), `todo list`, `todo done --line-hash`,
  stale-hash conflict (exit 5 with candidates), `todo undone`, `todo edit`
  due/context changes, and `todo projects/contexts`; inspected the vault file
  bytes.
- Rebuilt `bin/lewnotes-core` and `bin/lewnotes`; `--help --json` lists the new
  `attach` and `todo` groups.

## What we learned

- Every `.md` file gets frontmatter `id:` during scanning, so the todo parser
  must skip the frontmatter block and report file-relative line numbers; tests
  pin line numbers with frontmatter and blank lines.
- Orphan detection works cleanly from the existing wikilink/embed index:
  attaching an embed to a note resolves it; deleting the note cascades link
  rows and makes the attachment orphaned while the file remains.
- The completion semantics need care: marking done prepends `x <today> ` and
  removes the priority token (and its separator), while undo removes only the
  marker/completion date; untouched bytes and unknown `key:value` pairs stay
  intact in both directions.

## What's next

- Web pieces of S6/S7: editor paste/drop insertion + attachment error UI, and
  `/todos` views with inline complete.
- Index/rebuild work: attachment metadata table in the scanner and todo index
  tables + `todo:` search filters.
- Optional CLI follow-up: expose `todo move`, though the API endpoint is
  implemented and tested.
