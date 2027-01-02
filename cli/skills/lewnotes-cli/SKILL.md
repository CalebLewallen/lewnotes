---
name: lewnotes-cli
description: "Operate a lewnotes vault through the lewnotes CLI: search, read, write, move, and delete notes, create and mark project hub notes, link projects and task notes to todo.txt lines, upload/list/delete attachments, list/create/read/inspect/replace/move/delete Excalidraw whiteboards, and edit todos safely with JSON output and conflict checks."
---

# lewnotes CLI

Use `lewnotes` when the task is to read or change notes in a lewnotes vault from
a terminal or an agent. The server owns the vault; never edit its files directly.

## Credentials

Prefer a device token from the environment:

```bash
export LEWNOTES_SERVER="https://notes.example.com"
export LEWNOTES_TOKEN="lnt...."
```

If the host is already configured, `lewnotes whoami --json` should succeed.
Never print the token, put it in a note, or commit it. If authentication fails,
create a new token with `lewnotes token create <name> --json` (or at
`/settings/tokens` on the web UI); do not try passwords. For a human on an
interactive machine, `lewnotes login <server>` is the supported way to obtain a
token: it opens the web app for approval and stores the credential. Agents
should keep using `LEWNOTES_TOKEN`, since they cannot approve a device. For a
fresh instance with no web UI, `lewnotes setup <server> --password-stdin` creates
the owner and stores the first device token; list tokens with
`lewnotes token list` and revoke one with `lewnotes token revoke <id>`.
The token embeds the server origin, so `LEWNOTES_TOKEN` alone is enough when no
config file exists.

## Output contract

Pass `--json` on every command. The envelope is stable:

```json
{"ok": true, "data": {}, "warnings": []}
```

On failure `ok` is false and `error` carries `{code, message, status?}`. Exit
codes: `0` ok, `1` failure, `2` usage, `3` ambiguous reference, `4` auth,
`5` conflict, `6` unreachable. Use `--json=lines` for lists.

Discover the full command tree with `lewnotes help --json` rather than guessing.

## Updating the CLI

Run `lewnotes update --check --json` to compare the installed CLI with the
latest GitHub release and the authenticated server's compatibility metadata.
`lewnotes update --yes --json` installs the latest release after SHA-256
verification. An interactive `lewnotes update` warns and asks before installing
when the server is behind the candidate CLI or lacks features the CLI expects;
agents running non-interactively must pass `--yes` to proceed past those
warnings. If the server reports breaking changes or features the CLI does not
know (for example `projects`), tell the user to run `lewnotes update`.

## Referencing notes

Commands accept a `<ref>`: exact ULID, exact path, unique path suffix, or unique
title. Ambiguous refs exit `3` and list candidates; retry with a full path.
Always quote titles containing spaces.

## Safe editing

- Read before writing: `lewnotes note show <ref> --json`.
- Prefer `lewnotes note append <ref> --stdin` over rewriting a whole note.
- `note edit` uses `$VISUAL`/`$EDITOR` and saves with the ETag it read.
- A conflict exits `5`. The note changed underneath you: re-read it and redo the
  edit. Never blind-overwrite with `--force`-style flags; there are none.
- `note mv` rewrites inbound wikilinks by default. Leave that on unless told not
  to.
- Deletes are soft (`rm` moves to `.lewnotes/trash`) and require `--yes` when
  stdin is not a terminal. Do not bulk-delete; list first.
- `attachments/` is for uploaded files. Notes cannot be created or moved there.
- `note new` always creates notes inside `inbox/`; the vault root is not a note
  destination. `--folder` takes a folder inside the inbox (`--folder projects`
  creates `inbox/projects/<title>.md`), and `--path` must start with `inbox/`.

## Attachments

`lewnotes attach <file> [--folder DIR]` uploads a file under `attachments/`
and returns `{path, markdown, sha256, size, mime}`. Insert the returned markdown
embed into a note yourself; attachments are never parsed as notes. Use
`lewnotes attach list [--orphaned]` to audit files no note references. Soft-delete
one with `lewnotes attach rm <path> --yes --json`; it accepts an exact vault
path, a unique path suffix, or a unique filename, and returns
`{deleted, path, trash_path}`. `--yes` is required when stdin is not a terminal,
and a stale ETag exits `5` without deleting the file.

## Whiteboards

`.excalidraw` whiteboards are path-addressed, not ULID-addressed; the same
basename in two folders is ambiguous (exit `3`). List boards with
`lewnotes board list`, create an empty scene with
`lewnotes board new whiteboards/Kitchen`, and read one with
`lewnotes board show Kitchen --json` (exact path, unique suffix, or unique
basename). `board show` returns `{path, etag, scene}` where `scene` is the raw
Excalidraw JSON object. `lewnotes board info Kitchen --json` returns
`{path, etag, size, element_count, has_files, updated_at}` without downloading
the scene, which is handy for getting an ETag before `board replace` or
`board rm`. Rename or move a board with
`lewnotes board mv Kitchen whiteboards/Hall --json`; inbound embeds are rewritten
by default (`--no-rewrite` skips that). `.excalidraw` is appended to the
destination when omitted, and `board mv` returns
`{moved, whiteboard, links_rewritten, warnings}`. Replace a whole scene with
`lewnotes board replace Kitchen --file scene.excalidraw --etag <etag> --json`
(or `--stdin` instead of `--file`); the ETag from `board show` or `board info`
is mandatory and a stale one exits `5` without changing the file. Soft-delete with
`lewnotes board rm Kitchen --yes --json` (moved to `.lewnotes/trash`, returns
`{deleted, trash_path}`); `--yes` is required when stdin is not a terminal.

## Project hubs and context

A **project hub** is a note whose frontmatter declares `project: <key>`. A
todo's `+<key>` token resolves to that hub, and the hub body is the stable
brief an agent should read first. Keep the hub as the entry point for project
context: link decision and reference notes from it with wikilinks rather than
copying context into every task.

```bash
lewnotes project new 'Kitchen Renovation' --json
lewnotes project new Garden --key garden --folder projects --json
lewnotes project mark 'Existing brief' kitchen --json
lewnotes project unmark 'Existing brief' --json
lewnotes project list --json
```

`project new` creates a hub inside `inbox/` (default folder `projects`) with
`project: <key>` frontmatter and a starter template (Brief, Decisions,
References, Tasks). `--key` overrides the key derived from the title;
`--folder`/`--path` choose the location; `--body`/`--stdin` replace the
template. `project mark` and `project unmark` set or remove `project:` on an
existing note using `If-Match`; a stale ETag exits `5`. Keys are trimmed,
lowercased, and must not contain whitespace (compare them without a leading
`+`). The web UI's **Projects** page (`/projects`) lists hubs and can create one
too.

Recommended agent loop: read the hub with `note show <ref> --json`, follow its
wikilinks and backlinks, read linked task notes via `todo list --project
<key> --json`, and append decisions or status to the hub or a linked note
instead of rewriting it. Use tags for cross-cutting facets across projects
(e.g. `tag:decision`), not as the only project marker.

## Todos

Todo files match `todos.globs` (default `todo.md` and `todos/**/*.md`). Lines
are bare `todo.txt`, addressed as `<file>:<line>`; the file's ETag plus the
line hash detect concurrent edits. A stale line hash or ETag exits `5` with
current candidates in the error message.

```bash
lewnotes todo list --status open --json
lewnotes todo add 'Call plumber +home @errands due:2026-01-12' --json
lewnotes todo done todo.md:4 --line-hash <hash> --json
lewnotes todo undone todo.md:4 --json
lewnotes todo edit todo.md:4 --set due=2026-02-01 --add-context home --json
lewnotes todo projects --json
lewnotes todo contexts --json
```

Always pass `--line-hash` from a fresh `todo list --json` when editing from an
agent loop, and re-read after a conflict instead of retrying the stale write.

Todo lines carrying `+<key>` resolve to that project hub in `links.projects`.
Use `--note <note-id-or-path>` on `todo add`/`todo edit` (or `--clear-note`) to
link a task's long-form description note as `note:<ref>` metadata; todo JSON
carries resolved `links.note`. Unresolved links stay readable as
`resolution: "unresolved"`.

`lewnotes search` accepts `todo:open|done|overdue`, `project:`, and `context:`
filters (with `-` negation). Those queries return todo hits carrying `line`,
`line_hash`, `raw`, and parsed `fields` instead of notes.

## Examples

```bash
lewnotes search "tag:project is:unresolved" --json
lewnotes search "todo:open project:home" --json
lewnotes note show "Kitchen plan" --json
printf 'Follow up Friday\n' | lewnotes note append "Kitchen plan" --stdin --json
lewnotes note new "Trip ideas" --folder projects --body "# Trip ideas" --json
lewnotes project new 'Kitchen Renovation' --json
lewnotes project mark 'Existing brief' kitchen --json
lewnotes project list --json
lewnotes note mv "Trip ideas" projects/2027-trip.md --json
lewnotes attach ./sketch.png --folder notes/kitchen --json
lewnotes attach list --orphaned --json
lewnotes attach rm attachments/notes/kitchen/sketch.png --yes --json
lewnotes board list --json
lewnotes board new whiteboards/Kitchen --json
lewnotes board show Kitchen --json
lewnotes board info Kitchen --json
lewnotes board mv Kitchen whiteboards/Hall --json
lewnotes board replace Kitchen --file scene.excalidraw --etag '"abc..."' --json
lewnotes board rm Kitchen --yes --json
lewnotes todo list --project home --json
```

If a write fails, surface the error and the exit code instead of retrying the
same stale write.
