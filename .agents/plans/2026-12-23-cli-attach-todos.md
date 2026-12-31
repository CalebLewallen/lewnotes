# Plan: attachments and todos API + CLI

**Status:** complete (API + CLI scope) · **Started:** 2026-12-23 · **Spec:** [`../../lewnotes-spec.md`](../../lewnotes-spec.md)

Goal: make `lewnotes attach` and the `lewnotes todo *` commands usable against a
real server so S6/S7 can be exercised manually from the CLI. The S6/S7 entries
in [`2026-11-24-build-slices.md`](2026-11-24-build-slices.md) still own the web
UI, todo index/search filters, and the rest of those slices.

## Scope

In:

- `POST /api/v1/attachments` multipart upload (size limit, MIME allowlist,
  sanitized names, collisions, `original`/`hashed` strategies) and
  `GET /api/v1/attachments` with orphan reporting.
- `todo.txt` parser/serializer with byte-fidelity round-trip tests.
- `GET/POST/PATCH /api/v1/todos`, `POST /api/v1/todos/move`,
  `GET /api/v1/todos/{projects,contexts}` over configured todo globs.
- `If-Match` checks on existing todo files and `line_hash` conflict detection
  with `409`.
- OpenAPI entries for every new route and route-coverage tests.
- CLI client methods and commands: `attach <file> [--folder]`,
  `attach list [--orphaned]`, `todo list|add|done|undone|edit|projects|contexts`,
  with JSON catalog entries, completions, tests, and skill updates.

Out (recorded as remaining S6/S7 work):

- Web editor paste/drop, `/todos` web view, attachment metadata table and
  scanner rebuild, todo index tables, `todo:` search filters.

## Status

| Step | Status |
|---|---|
| Attachments server service + API + tests | ✅ |
| Todos parser/serializer + golden tests | ✅ |
| Todos server service + API + tests | ✅ |
| OpenAPI + wiring + server checks | ✅ |
| CLI client + commands + catalog + tests | ✅ |
| Live disposable-server smoke | ✅ |
| Walkthrough + build-slice status update | ✅ |
