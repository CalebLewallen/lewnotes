# Plan: todos UI rework

**Status:** complete · **Started:** 2026-12-26 · **Slice:** S7 follow-up

Owner feedback on `/todos`:

1. Offer both a one-line quick add and a multi-field add form, toggleable.
2. After adding with Enter, refocus the task input.
3. Remove completion checkboxes (they read as multi-select).
4. Add a far-right "Mark Done" / "Reopen" button per row.
5. Clicking a todo opens a detail dialog with separate label, priority, due,
   project(s), and context(s) fields.

No server API change was required: `POST/PATCH /api/v1/todos` already support
the fields, with ETag + `line_hash` concurrency. The detail dialog composes the
line label with existing tokens so metadata survives label edits. `todos.Apply`
now applies description replacement before due edits so a combined label + due
PATCH keeps both changes.

## Status

| Step | Status |
|---|---|
| Pure helpers (`todoLabel`, `composeTodoLine`, `buildTodoPatch`) + tests | ✅ |
| `/todos` add mode toggle, refocus, row buttons, detail dialog | ✅ |
| DESIGN.md + build plan/walkthrough update | ✅ |
| Web test/check/build + server todos/API tests | ✅ |
