# lewnotes

A self-hostable, single-tenant notes server built on plain files: markdown notes, `todo.txt` tasks, and Excalidraw whiteboards, served by a Go + SQLite core with a Svelte web UI and a CLI.

The defining idea is **data-first**: the HTTP API is the product, and every interface is a peer client over it. Nothing about the web UI is special.

> **Status:** pre-alpha, first usable editing build. The server owns a vault directory, indexes markdown notes into SQLite, assigns stable frontmatter IDs, and requires authentication everywhere. The notes API covers CRUD with ETag/`If-Match`, soft delete, wikilinks/backlinks, rename-with-rewrite, directory create/move, tree/files, FTS5 search, SSE events, and OpenAPI. The web UI can set up the owner, sign in, browse, write in an always-editable live markdown surface with GFM tables, syntax-highlighted fenced code, inline `#tag` styling, and `[[` note, whiteboard, and attachment completion, edit title/tags/frontmatter attributes, create notes and folders inline from the sidebar, rename, archive, and delete from sidebar row menus (note, whiteboard, folder, and attachment delete moves to `.lewnotes/trash`; archive moves under `archive/`), restore or purge trashed items from the Trash page, create ghost links, search with ⌘K, manage todos and attachments, rename and edit Excalidraw whiteboards at `/w/<path>` with read-only inline embeds, and resolve `412` conflicts explicitly. The CLI covers device-token login, notes, todos, attachments, whiteboards, search, index status, shell completions, and a machine-readable command catalogue, with the `lewnotes-cli` agent skill embedded. The TUI is out of scope for v1 and may return later. The built SPA is embedded in `lewnotes-core`.

## Install

### Server and web UI (Docker Compose)

`lewnotes-core` and the web UI ship in one container image. Save the compose file and start it:

```bash
mkdir lewnotes && cd lewnotes
curl -fsSL https://raw.githubusercontent.com/caleblewallen/lewnotes/main/docker/docker-compose.yml -o docker-compose.yml
docker compose up -d
```

Open <http://localhost:8080> and create the owner account. The vault and rebuildable SQLite index live in the `lewnotes-data` Docker volume.

For HTTPS behind a reverse proxy, set `LEWNOTES_PUBLIC_URL=https://notes.example.com`, `LEWNOTES_TRUST_PROXY=true`, and `LEWNOTES_COOKIE_SECURE=true` in a `.env` file next to the compose file (or in the environment). Set `LEWNOTES_WEB=false` (or pass `-no-web` to the server binary) to run the API only. Images are published multi-arch to `ghcr.io/caleblewallen/lewnotes` on version tags, tagged `vX.Y.Z` and `latest`.

### CLI

The CLI is a static binary published on GitHub Releases. The installer detects the OS and architecture, verifies `checksums.txt`, installs to `~/.local/bin` (override with `--bin-dir`), and offers to install the `lewnotes-cli` skill for your agents:

```bash
curl -fsSL https://raw.githubusercontent.com/caleblewallen/lewnotes/main/scripts/install.sh | sh
```

The installer lists agent choices through the terminal even when piped, including Claude (`~/.claude/skills`), Antigravity (`~/.gemini/config/skills`), and the shared `~/.agents/skills` used by OpenAI/Codex, Freebuff, OpenCode, Pi, and other `.agents`-compatible tools. For non-interactive installs:

```bash
curl -fsSL https://raw.githubusercontent.com/caleblewallen/lewnotes/main/scripts/install.sh | sh -s -- --version v1.2.3 --agents claude,opencode
curl -fsSL https://raw.githubusercontent.com/caleblewallen/lewnotes/main/scripts/install.sh | sh -s -- --no-skills
```

Then connect the CLI:

```bash
lewnotes login https://notes.example.com
```

Update the CLI in place with `lewnotes update` (preview with `lewnotes update --check --json`). It checks the authenticated server's version and feature list first: it warns when the server has breaking changes or features the CLI lacks, and warns (asking for confirmation, or requiring `--yes` non-interactively) before installing a CLI that is ahead of the server. Downloads are verified against the release `checksums.txt` before the executable is replaced.

For a headless instance with no web UI (`LEWNOTES_WEB=false`), `lewnotes setup` creates the owner and stores the first device token, and `lewnotes token list|create|revoke` manages devices afterwards:

```bash
printf '%s' "$PASSWORD" | lewnotes setup https://notes.example.com --password-stdin --json
```

Pushing a `vX.Y.Z` tag runs `.github/workflows/release.yml`: tests, CLI archives for Linux/macOS/Windows on amd64/arm64 with checksums, and the multi-arch GHCR image (`vX.Y.Z` and `latest`).

## Documents

| File | What it is |
|---|---|
| [`lewnotes-spec.md`](lewnotes-spec.md) | Full product and technical spec (formats, API, auth, UI, milestones) |
| [`.agents/plans/2026-11-24-build-slices.md`](.agents/plans/2026-11-24-build-slices.md) | Slice-by-slice build plan and current progress |
| [`AGENTS.md`](AGENTS.md) | Repo guide for human and AI contributors |
| `.agents/rules/` | Short, binding project rules |

## Layout

```
server/   lewnotes-core: Go HTTP API, vault scanning, SQLite index
cli/      lewnotes: CLI plus the shared HTTP client
web/      SvelteKit 5 SPA (Tailwind 4, shadcn-svelte)
docker/   Dockerfile and compose file
```

## Quickstart (dev)

```bash
# API on :8080, with the vault in ./vault and the index in ./data
cd server && LEWNOTES_COOKIE_SECURE=false \
  go run ./cmd/lewnotes-core -vault ../vault -data-dir ../data

# Web dev server on :5173, proxying /api to :8080
cd web && npm install && npm run dev
```

Open <http://localhost:5173>. First boot redirects to `/setup`; create the owner, then the app opens on the notes list. Select a note and start typing: the body is always editable and renders headings, emphasis, code, links, images, and GFM tables as you type, revealing markdown marks only on the active line. Fenced code gets language highlighting; type `[[` to search for a note, whiteboard, or attachment (suggestions show the file type and folder; whiteboards and attachments insert their full filename, and prefixing with `!` embeds one); `#tag` is styled as a tag. The editor fills the remaining viewport, and clicking its blank area places the cursor on the nearest line. The large title is frontmatter `title`; committing it renames the file to match. Sidebar folders start collapsed; click a folder to expand it, or use Expand all / Collapse all. Use a folder's `+` menu to create a note or folder inline, the row menu to rename, archive, or delete (archive is available for notes, whiteboards, and folders; delete is available for notes, whiteboards, folders, and attachments), **Properties** for other frontmatter attributes, and `⌘K` on macOS or `Alt-K` elsewhere for the command palette (which also offers Archive, Delete, and Trash). Deleted notes, whiteboards, folders, and attachments are kept under `.lewnotes/trash` and can be restored to their original path (or another path) or permanently purged from the **Trash** page in the sidebar. `⌘`/`Ctrl`-click a link in the body to open it. Unresolved wikilinks are dashed and create their note; renames rewrite inbound links; a stale save opens a diff instead of writing. Cookies default to `Secure`, so set `LEWNOTES_COOKIE_SECURE=false` for plain-http localhost — otherwise the browser session will not stick.

## Single binary

`lewnotes-core` serves the embedded SPA at `/`. Rebuild the embed after web changes:

```bash
cd web && npm install
cd .. && bash scripts/build-web.sh
cd server && LEWNOTES_COOKIE_SECURE=false \
  go run ./cmd/lewnotes-core -vault ../vault -data-dir ../data
```

Open <http://localhost:8080>. The committed `server/internal/webui/dist` is generated by the script; Vite remains the HMR dev server.

Setup and login are also available directly: `POST /api/v1/auth/setup` (`{"password":"…","instance_name":"home"}`) and `POST /api/v1/auth/login`; both set the session and CSRF cookies. For headless instances, `lewnotes setup <server> --password-stdin` performs the same setup and stores the first device token in one step. The end-to-end curl walkthroughs never print secrets: [`server/testdata/scripts/auth.sh`](server/testdata/scripts/auth.sh) and [`server/testdata/scripts/notes.sh`](server/testdata/scripts/notes.sh).

```bash
curl -s localhost:8080/api/v1/health | jq
curl -s localhost:8080/api/v1/auth/status | jq

# The index is private: sign in first (or send a bearer token).
curl -s -c /tmp/lewnotes.jar -H 'Content-Type: application/json' \
  -d '{"password":"…"}' localhost:8080/api/v1/auth/login | jq
curl -s -b /tmp/lewnotes.jar localhost:8080/api/v1/index/status | jq

cd cli && go run ./cmd/lewnotes version --json

# Create a device token in the web UI at /settings/tokens, then:
cd cli && go run ./cmd/lewnotes login --server http://localhost:8080
cd cli && go run ./cmd/lewnotes note list --json
cd cli && go run ./cmd/lewnotes help --json | jq
```

Notes are plain markdown; a note's title is frontmatter `title` (new notes have no duplicate body H1), and the server adds an `id:` ULID to frontmatter on first scan. Drop a `.md` file in the vault or `POST /api/v1/index/rescan` (body `{"full": true}`) to pick up changes made outside the server.

## Whiteboards

Whiteboards are `.excalidraw` files addressed by vault-relative path (conventionally under `whiteboards/`). From `cli/`, `lewnotes` accepts a full path, a unique path suffix, or a unique basename; ambiguous refs exit `3`.

```bash
cd cli
go run ./cmd/lewnotes board list --json                     # indexed summaries
go run ./cmd/lewnotes board new whiteboards/Kitchen --json  # .excalidraw appended if omitted
go run ./cmd/lewnotes board show Kitchen --json             # {path, etag, scene}
go run ./cmd/lewnotes board info Kitchen --json             # metadata + etag, no scene
ETAG="$(go run ./cmd/lewnotes board info Kitchen --json | jq -r .data.etag)"

# Replace the whole scene. --file and --stdin are mutually exclusive; --etag is required.
go run ./cmd/lewnotes board replace Kitchen --file scene.excalidraw --etag "$ETAG" --json
cat scene.excalidraw | go run ./cmd/lewnotes board replace Kitchen --stdin --etag "$ETAG" --json

# Move or rename; inbound wikilinks/embeds are rewritten by default (--no-rewrite skips that).
go run ./cmd/lewnotes board mv Kitchen whiteboards/Hall --json

# Soft-delete: moves the file to .lewnotes/trash. --yes is required when stdin is not a terminal.
go run ./cmd/lewnotes board rm Kitchen --yes --json
```

`board list` returns indexed summaries (`path`, `etag`, `size`, `element_count`, `has_files`, `updated_at`); `board new` writes the canonical empty scene and refuses to overwrite an existing file (a duplicate exits `5`). `board mv` moves the file atomically, updates the index, and rewrites inbound embeds by default, returning `{moved, whiteboard, links_rewritten, warnings}`; `--no-rewrite` leaves links untouched. `board replace` validates the scene (`type: "excalidraw"` and an `elements` array) and writes atomically with `If-Match`, returning `{path, etag, scene}`. A missing or stale ETag fails with HTTP `428`/`412` (stale exits `5`) and leaves the file untouched; re-read the board before retrying. `board rm` also sends the board's current ETag, moves the file to `.lewnotes/trash/`, removes its index row, and returns `{deleted, trash_path}`; a conflicting delete exits `5` instead of removing the board.

### Web editor and command palette

Open a board from the sidebar, by navigating to `/w/<path>`, or by clicking an inline `![[*.excalidraw]]` embed in a note (the embed is read-only, fits the drawing to the preview frame, and centers it). The editor fills the main area with Excalidraw and shows the board title, path, save-status badge, and a **Save** button.

- **Autosave:** changes save 1.5 seconds after you stop editing. Each save sends the ETag the editor loaded with `If-Match`, and the status badge moves from `Unsaved changes` to `Saving…` to `Saved`. Navigating away with unsaved changes tries to save first and keeps you on the board if the save fails; a browser `beforeunload` warning covers reloads and tab closes.
- **Rename:** double-click the board title to edit it inline; Enter or blur commits and Esc cancels. Unsaved changes are saved first. Renaming moves the board and rewrites inbound embeds, then updates the URL to `/w/<new-path>`.
- **Conflicts and remote changes:** a `412` opens a banner with **Reload server version** (discard local edits after confirming) and **Overwrite with mine** (save your scene over the server's current ETag); another concurrent change updates the banner. If the board changes over SSE while you have local edits, the editor offers **Review difference** or **Reload server version**, and it refreshes automatically when there are no local edits. A board moved or deleted elsewhere shows a notice and keeps the last drawing visible for reference.
- **Command palette:** open with `⌘K` on macOS or `Alt-K` elsewhere (or `/` when not typing in a field), or use the Search button. Typing searches notes, todos, and whiteboards; selecting a whiteboard opens its editor. The **New whiteboard** action asks for a parent (only `inbox/` and its subfolders are offered), then a name, creates the `.excalidraw` file, and opens it. The **Rename** action lists notes, whiteboards, and folders; choosing a whiteboard and entering a new name moves it and rewrites inbound embeds, updating the open editor's URL when needed. Use ↑/↓ to select, Enter to run or continue, and Esc to close.

## Tests

```bash
cd server && gofmt -l . && go vet ./... && go test -race ./...
cd cli && go test ./...
cd web && npm run check
cd .. && bash scripts/build-web.sh
sh -n scripts/install.sh

# Browser acceptance for command palette, typed wikilink autocomplete, sidebar archive/delete, and trash restore/purge, including attachments (headless Chromium, throwaway server)
cd web && npm run test:browser
# Optional: capture screenshots of menus/dialogs during acceptance
# LEWNOTES_SCREENSHOT_DIR=/tmp/lewnotes-review cd web && npm run test:browser

# Live API smoke against a running server (setup/login, notes, links, ghost create, directories, rename, search, delete)
LEWNOTES_URL=http://127.0.0.1:8080 server/testdata/scripts/notes.sh
```

The CLI live smoke (`cd cli && bash testdata/scripts/cli.sh`) also exercises `lewnotes attach rm` and removes uploaded attachments; only empty smoke folders remain. The live script uses the server directly; the UI is served by the same binary or by Vite during development. `npm run test:browser` builds `lewnotes-core` from the tree, serves the embedded SPA with a temporary vault, and drives it with system Chromium, covering command palette whiteboard search/navigation, typed wikilink autocomplete, sidebar archive/delete (including folders and attachments), collapsed-folder defaults, and trash restore/purge flows; set `LEWNOTES_CHROMIUM` to point at another Chromium/Chrome executable, and `LEWNOTES_SCREENSHOT_DIR` to save screenshots of the menus and dialogs.

## License

TBD (see spec §18.16).
