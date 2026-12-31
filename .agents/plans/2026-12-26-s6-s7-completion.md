# Plan: finish S6 (attachments) and S7 (todos)

**Status:** complete · **Started:** 2026-12-26 · **Spec:** [`../../lewnotes-spec.md`](../../lewnotes-spec.md) §8.1, §8.3, §9.3, §10.4, §10.5, §12.2

Goal: close the remaining S6/S7 work recorded in
[`2026-11-24-build-slices.md`](2026-11-24-build-slices.md): durable
attachment/todo index data, todo search filters, and the web UI pieces.

## Scope

In:

- Migration `0005_attachments_todos.sql`: `attachments` metadata table, `todos`
  line table with project/context tokens, and `todos_fts`.
- Scanner rebuild: attachments and todos are derived from files and survive a
  database delete + rescan. Note writes/moves/deletes keep todo rows in sync.
- Search grammar: `todo:open|done|overdue`, `project:v`, `context:v` (with
  negation) returning typed todo hits; notes stay the default result type.
- Web editor: paste/drop uploads insert the returned markdown at the caret;
  oversize/unsupported/type errors show an `Alert`; image embeds render.
- Web `/todos`: filters by status/project/context/priority/due, inline
  complete/reopen, quick add, SSE refresh, sidebar + palette navigation.
- CLI client types/skill copy for todo hits and search filters; OpenAPI updated.
- Tests: Go index/scanner/service/API tests (including delete-DB rebuild),
  web unit tests for pure helpers/API wrappers, and existing checks/builds.
- Docs: DESIGN.md, build-slice statuses, walkthrough.

Out:

- Whiteboards (S8), TUI (S9), release work (S10), generic attachment text
  search (`has:attachment`), browser click-through acceptance (left for the
  owner's manual pass).

## Status

| Step | Status |
|---|---|
| Plan + schema/API decisions | ✅ |
| Migration + index attachment/todo storage/search | ✅ |
| Scanner sync hooks + note write hooks | ✅ |
| Search grammar + `/search` todo hits + API tests | ✅ |
| CLI client/catalog/skill + tests | ✅ |
| Web API bindings + paste/drop upload + editor error UI | ✅ |
| Web `/todos` page + navigation + SSE | ✅ |
| Web unit tests + `npm run check/build` | ✅ |
| Server/CLI checks, live smoke, docs/walkthrough | ✅ |
