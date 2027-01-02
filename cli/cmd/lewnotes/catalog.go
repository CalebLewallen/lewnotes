package main

// FileInfo is one argument or flag in the machine-readable command catalogue.
type ArgInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required,omitempty"`
}

// FlagInfo is one flag in the machine-readable command catalogue.
type FlagInfo struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Default     string `json:"default,omitempty"`
	Description string `json:"description"`
	Required    bool   `json:"required,omitempty"`
}

// CommandInfo is one node in the command tree. It is the single source of
// truth for human help and `--help --json`.
type CommandInfo struct {
	Name     string        `json:"name"`
	Summary  string        `json:"summary"`
	Usage    string        `json:"usage,omitempty"`
	Args     []ArgInfo     `json:"args,omitempty"`
	Flags    []FlagInfo    `json:"flags,omitempty"`
	Output   []string      `json:"output,omitempty"`
	Examples []string      `json:"examples,omitempty"`
	Mutating bool          `json:"mutating"`
	Children []CommandInfo `json:"children,omitempty"`
}

// Catalogue is the stable schema returned by `lewnotes help --json`.
type Catalogue struct {
	Schema      string         `json:"schema"`
	Version     string         `json:"version"`
	GlobalFlags []FlagInfo     `json:"global_flags"`
	ExitCodes   map[string]int `json:"exit_codes"`
	Commands    []CommandInfo  `json:"commands"`
}

var globalFlags = []FlagInfo{
	{Name: "--server", Type: "string", Description: "Server origin, overriding LEWNOTES_SERVER and the config file."},
	{Name: "--token", Type: "string", Description: "Device token, overriding LEWNOTES_TOKEN and the config file. Prefer env/stored credentials."},
	{Name: "--config", Type: "string", Description: "Config file path. Defaults to the user config directory."},
	{Name: "--json", Type: "bool|lines", Default: "false", Description: "Emit the stable JSON envelope; --json=lines emits one JSON object per list item."},
	{Name: "--timeout", Type: "duration", Default: "30s", Description: "HTTP timeout."},
	{Name: "--quiet", Type: "bool", Default: "false", Description: "Suppress human-readable success output."},
	{Name: "--verbose", Type: "bool", Default: "false", Description: "Include extra detail in human-readable errors."},
	{Name: "--no-color", Type: "bool", Default: "false", Description: "Disable color. Output is uncolored today; accepted for scripts."},
}

var exitCodes = map[string]int{
	"ok":            0,
	"error":         1,
	"usage":         2,
	"ambiguous_ref": 3,
	"auth":          4,
	"conflict":      5,
	"unreachable":   6,
}

var catalog = []CommandInfo{
	{
		Name:    "version",
		Summary: "Print the CLI version.",
		Usage:   "lewnotes version [--json]",
		Output:  []string{"version", "os", "arch"},
	},
	{
		Name:    "update",
		Summary: "Update the CLI to the latest release after checking server compatibility.",
		Usage:   "lewnotes update [--check] [--yes] [--json]",
		Flags: []FlagInfo{
			{Name: "--check", Type: "bool", Default: "false", Description: "Report the latest release and server compatibility without installing."},
			{Name: "--yes", Type: "bool", Default: "false", Description: "Update without prompting even when the server may be incompatible."},
		},
		Output: []string{"current_version", "latest_version", "update_available", "updated", "path", "server_version", "cancelled"},
		Examples: []string{
			"lewnotes update",
			"lewnotes update --check --json",
			"lewnotes update --yes --json",
		},
		Mutating: true,
	},
	{
		Name:    "setup",
		Summary: "Create the owner account and store the first device token without a browser.",
		Usage:   "lewnotes setup [server] [--instance-name NAME] [--device-name NAME] [--password-stdin] [--json]",
		Args:    []ArgInfo{{Name: "server", Description: "Server origin. Defaults to --server, LEWNOTES_SERVER, or an interactive prompt."}},
		Flags: []FlagInfo{
			{Name: "--instance-name", Type: "string", Default: "lewnotes", Description: "Instance name shown in the UI and CLI."},
			{Name: "--device-name", Type: "string", Description: "Device name for the first token. Defaults to the hostname."},
			{Name: "--password-stdin", Type: "bool", Default: "false", Description: "Read the owner password from stdin (required when stdin is not a terminal)."},
		},
		Output:   []string{"server", "username", "instance_name", "device_name", "auth"},
		Mutating: true,
		Examples: []string{
			"lewnotes setup https://notes.example.com",
			"printf '%s' \"$PASSWORD\" | lewnotes setup --server http://localhost:8080 --password-stdin --json",
		},
	},
	{
		Name:    "login",
		Summary: "Approve this device in the browser and store the issued token.",
		Usage:   "lewnotes login [server] [--no-browser] [--device-name NAME] [--token-stdin] [--json]",
		Args:    []ArgInfo{{Name: "server", Description: "Server origin. Needed only on the first login from this machine."}},
		Flags: []FlagInfo{
			{Name: "--no-browser", Type: "bool", Default: "false", Description: "Print a short code and poll instead of opening a local browser."},
			{Name: "--device-name", Type: "string", Description: "Name shown on the approval page. Defaults to the hostname."},
			{Name: "--token-stdin", Type: "bool", Default: "false", Description: "Read an existing device token from stdin (CI and agent path)."},
			{Name: "--open", Type: "bool", Default: "false", Description: "Open the approval page even in a non-interactive shell."},
			{Name: "--no-open", Type: "bool", Default: "false", Description: "Alias for --no-browser."},
		},
		Output: []string{"server", "username", "instance_name", "device_name", "token_name", "auth"},
		Examples: []string{
			"lewnotes login https://notes.example.com",
			"lewnotes login --no-browser",
			"printf '%s' \"$LEWNOTES_TOKEN\" | lewnotes login --token-stdin --json",
		},
	},
	{
		Name:    "logout",
		Summary: "Forget the local device token, optionally revoking it server-side.",
		Usage:   "lewnotes logout [--revoke] [--json]",
		Flags: []FlagInfo{
			{Name: "--revoke", Type: "bool", Default: "false", Description: "Also revoke the token through the API."},
		},
		Output:   []string{"logged_out", "revoked"},
		Mutating: true,
	},
	{
		Name:    "whoami",
		Summary: "Show the authenticated account and token.",
		Usage:   "lewnotes whoami [--json]",
		Output:  []string{"username", "auth", "instance_name", "token"},
	},
	{
		Name:    "token",
		Summary: "List, create, and revoke device tokens.",
		Children: []CommandInfo{
			{
				Name:    "list",
				Summary: "List active device tokens.",
				Usage:   "lewnotes token list [--json]",
				Output:  []string{"tokens"},
			},
			{
				Name:     "create",
				Summary:  "Mint a device token; the secret is printed once.",
				Usage:    "lewnotes token create <name> [--json]",
				Args:     []ArgInfo{{Name: "name", Description: "Display name for the token.", Required: true}},
				Output:   []string{"token", "id", "name", "prefix", "scope", "created_at", "last_used_at"},
				Mutating: true,
				Examples: []string{"lewnotes token create laptop --json"},
			},
			{
				Name:     "revoke",
				Summary:  "Revoke one device token by id.",
				Usage:    "lewnotes token revoke <id> [--json]",
				Args:     []ArgInfo{{Name: "id", Description: "Token id from `lewnotes token list`.", Required: true}},
				Output:   []string{"revoked", "id"},
				Mutating: true,
				Examples: []string{"lewnotes token revoke 01JC8Z9K2M4N6P8Q0R2S4T6V8W --json"},
			},
		},
	},
	{
		Name:    "config",
		Summary: "Read or change local CLI settings.",
		Children: []CommandInfo{
			{
				Name:    "get",
				Summary: "Show local configuration (the token is never printed).",
				Usage:   "lewnotes config get [server|device_name] [--json]",
				Args:    []ArgInfo{{Name: "key", Description: "Setting to show; omit for all settings."}},
				Output:  []string{"server", "device_name", "token_set", "config_path"},
			},
			{
				Name:    "set",
				Summary: "Change a local setting.",
				Usage:   "lewnotes config set <server|device_name> <value> [--json]",
				Args: []ArgInfo{
					{Name: "key", Description: "Setting name.", Required: true},
					{Name: "value", Description: "New value.", Required: true},
				},
				Output:   []string{"key", "value", "config_path"},
				Mutating: true,
				Examples: []string{"lewnotes config set server https://notes.example.com"},
			},
		},
	},
	{
		Name:    "note",
		Summary: "List, read, create, edit, move, and delete notes.",
		Children: []CommandInfo{
			{
				Name:    "list",
				Summary: "List note summaries.",
				Usage:   "lewnotes note list [--limit N] [--sort updated|created|path|title] [--json[=lines]]",
				Flags: []FlagInfo{
					{Name: "--limit", Type: "int", Default: "50", Description: "Maximum notes to return."},
					{Name: "--cursor", Type: "string", Description: "Pagination cursor from a previous page."},
					{Name: "--path-prefix", Type: "string", Description: "Only notes whose path starts with this prefix."},
					{Name: "--tag", Type: "string", Description: "Only notes carrying this tag."},
					{Name: "--sort", Type: "string", Default: "updated", Description: "updated, created, path, or title."},
				},
				Output: []string{"notes", "total", "next_cursor"},
			},
			{
				Name:    "show",
				Summary: "Print a note by id, path, path suffix, or unique title.",
				Usage:   "lewnotes note show <ref> [--json]",
				Args:    []ArgInfo{{Name: "ref", Description: "Note reference.", Required: true}},
				Output:  []string{"note"},
				Examples: []string{
					"lewnotes note show Kitchen",
					"lewnotes note show notes/Kitchen.md --json",
				},
			},
			{
				Name:    "new",
				Summary: "Create a note.",
				Usage:   "lewnotes note new <title> [--folder DIR] [--body TEXT] [--stdin] [--json]",
				Args:    []ArgInfo{{Name: "title", Description: "Note title; used for the filename unless --path is set.", Required: true}},
				Flags: []FlagInfo{
					{Name: "--folder", Type: "string", Default: "inbox", Description: "Folder inside the inbox. Relative paths are under inbox/."},
					{Name: "--path", Type: "string", Description: "Exact note path; must be inside inbox/."},
					{Name: "--body", Type: "string", Description: "Note body. Defaults to a level-one heading."},
					{Name: "--stdin", Type: "bool", Default: "false", Description: "Read the note body from stdin."},
				},
				Output:   []string{"id", "path", "title", "etag"},
				Mutating: true,
				Examples: []string{
					"lewnotes note new Hello --body \"first note\" --json",
					"lewnotes note new Hello --folder projects --json",
				},
			},
			{
				Name:    "append",
				Summary: "Append text to a note using a conflict-checked patch.",
				Usage:   "lewnotes note append <ref> [text] [--stdin] [--json]",
				Args: []ArgInfo{
					{Name: "ref", Description: "Note reference.", Required: true},
					{Name: "text", Description: "Text to append; use --stdin for multiline input."},
				},
				Flags: []FlagInfo{
					{Name: "--stdin", Type: "bool", Default: "false", Description: "Read the appended text from stdin."},
				},
				Output:   []string{"note"},
				Mutating: true,
			},
			{
				Name:     "edit",
				Summary:  "Open a note in $VISUAL or $EDITOR and save it with If-Match.",
				Usage:    "lewnotes note edit <ref> [--json]",
				Args:     []ArgInfo{{Name: "ref", Description: "Note reference.", Required: true}},
				Output:   []string{"note"},
				Mutating: true,
			},
			{
				Name:    "rm",
				Summary: "Soft-delete a note into .lewnotes/trash.",
				Usage:   "lewnotes note rm <ref> --yes [--json]",
				Args:    []ArgInfo{{Name: "ref", Description: "Note reference.", Required: true}},
				Flags: []FlagInfo{
					{Name: "--yes", Type: "bool", Default: "false", Description: "Confirm deletion when stdin is not a terminal."},
				},
				Output:   []string{"deleted", "trash_path"},
				Mutating: true,
				Examples: []string{"lewnotes note rm 'Old idea' --yes --json"},
			},
			{
				Name:    "mv",
				Summary: "Move or rename a note, rewriting inbound links by default.",
				Usage:   "lewnotes note mv <ref> <new-path> [--no-rewrite] [--json]",
				Args: []ArgInfo{
					{Name: "ref", Description: "Note reference.", Required: true},
					{Name: "new-path", Description: "Destination vault-relative path.", Required: true},
				},
				Flags: []FlagInfo{
					{Name: "--no-rewrite", Type: "bool", Default: "false", Description: "Do not rewrite inbound wikilinks."},
				},
				Output:   []string{"moved", "note", "links_rewritten", "warnings"},
				Mutating: true,
			},
			{
				Name:    "links",
				Summary: "List outgoing links and their resolution state.",
				Usage:   "lewnotes note links <ref> [--json[=lines]]",
				Args:    []ArgInfo{{Name: "ref", Description: "Note reference.", Required: true}},
				Output:  []string{"links"},
			},
			{
				Name:    "backlinks",
				Summary: "List notes that link to this note.",
				Usage:   "lewnotes note backlinks <ref> [--json[=lines]]",
				Args:    []ArgInfo{{Name: "ref", Description: "Note reference.", Required: true}},
				Output:  []string{"backlinks"},
			},
		},
	},
	{
		Name:    "attach",
		Summary: "Upload, list, and delete files in the attachments folder.",
		Usage:   "lewnotes attach <file> [--folder DIR] [--json]",
		Args:    []ArgInfo{{Name: "file", Description: "Local file to upload.", Required: true}},
		Flags: []FlagInfo{
			{Name: "--folder", Type: "string", Description: "Subfolder inside the configured attachments folder."},
		},
		Output:   []string{"path", "markdown", "sha256", "size", "mime"},
		Mutating: true,
		Examples: []string{
			"lewnotes attach ./sketch.png --folder notes/kitchen --json",
			"lewnotes attach ./report.pdf --json",
		},
		Children: []CommandInfo{
			{
				Name:    "list",
				Summary: "List attachments with metadata and orphan state.",
				Usage:   "lewnotes attach list [--orphaned] [--json[=lines]]",
				Flags: []FlagInfo{
					{Name: "--orphaned", Type: "bool", Default: "false", Description: "Only show attachments that no note references."},
				},
				Output:   []string{"path", "sha256", "size", "mime", "orphaned"},
				Examples: []string{"lewnotes attach list --orphaned --json"},
			},
			{
				Name:    "rm",
				Summary: "Soft-delete an attachment into .lewnotes/trash.",
				Usage:   "lewnotes attach rm <path> --yes [--json]",
				Args: []ArgInfo{
					{Name: "path", Description: "Vault-relative attachment path, unique path suffix, or unique filename.", Required: true},
				},
				Flags: []FlagInfo{
					{Name: "--yes", Type: "bool", Default: "false", Description: "Confirm deletion when stdin is not a terminal."},
				},
				Output:   []string{"deleted", "path", "trash_path", "warnings"},
				Mutating: true,
				Examples: []string{"lewnotes attach rm attachments/notes/kitchen/sketch.png --yes --json"},
			},
		},
	},
	{
		Name:    "board",
		Summary: "List, create, show, inspect, replace, move, and delete Excalidraw whiteboards.",
		Children: []CommandInfo{
			{
				Name:     "list",
				Summary:  "List indexed whiteboards with element and file counts.",
				Usage:    "lewnotes board list [--json[=lines]]",
				Output:   []string{"whiteboards", "path", "etag", "size", "element_count", "has_files", "updated_at", "total"},
				Examples: []string{"lewnotes board list --json"},
			},
			{
				Name:     "new",
				Summary:  "Create an empty .excalidraw scene.",
				Usage:    "lewnotes board new <path> [--json]",
				Args:     []ArgInfo{{Name: "path", Description: "Vault-relative path; .excalidraw is appended when omitted.", Required: true}},
				Output:   []string{"path", "etag", "size", "element_count", "has_files", "updated_at"},
				Mutating: true,
				Examples: []string{"lewnotes board new whiteboards/Kitchen --json"},
			},
			{
				Name:    "show",
				Summary: "Print a whiteboard scene by path, path suffix, or unique basename.",
				Usage:   "lewnotes board show <ref> [--json]",
				Args:    []ArgInfo{{Name: "ref", Description: "Whiteboard reference.", Required: true}},
				Output:  []string{"path", "etag", "scene"},
				Examples: []string{
					"lewnotes board show whiteboards/Kitchen.excalidraw --json",
					"lewnotes board show Kitchen --json",
				},
			},
			{
				Name:    "info",
				Summary: "Show whiteboard metadata and ETag without downloading the scene.",
				Usage:   "lewnotes board info <ref> [--json]",
				Args:    []ArgInfo{{Name: "ref", Description: "Whiteboard reference.", Required: true}},
				Output:  []string{"path", "etag", "size", "element_count", "has_files", "updated_at"},
				Examples: []string{
					"lewnotes board info whiteboards/Kitchen.excalidraw --json",
					"lewnotes board info Kitchen --json",
				},
			},
			{
				Name:    "replace",
				Summary: "Replace a whiteboard scene with an If-Match conflict check.",
				Usage:   "lewnotes board replace <ref> (--file PATH | --stdin) --etag ETAG [--json]",
				Args:    []ArgInfo{{Name: "ref", Description: "Whiteboard reference.", Required: true}},
				Flags: []FlagInfo{
					{Name: "--file", Type: "string", Description: "Read the replacement scene from a local file."},
					{Name: "--stdin", Type: "bool", Default: "false", Description: "Read the replacement scene from stdin."},
					{Name: "--etag", Type: "string", Description: "ETag from board show; a stale value exits 5.", Required: true},
				},
				Output:   []string{"path", "etag", "scene"},
				Mutating: true,
				Examples: []string{
					"lewnotes board replace Kitchen --file scene.excalidraw --etag '\"abc...\"' --json",
					"cat scene.excalidraw | lewnotes board replace Kitchen --stdin --etag \"$ETAG\" --json",
				},
			},
			{
				Name:    "mv",
				Summary: "Move or rename a whiteboard, rewriting inbound embeds by default.",
				Usage:   "lewnotes board mv <ref> <new-path> [--no-rewrite] [--json]",
				Args: []ArgInfo{
					{Name: "ref", Description: "Whiteboard reference.", Required: true},
					{Name: "new-path", Description: "Destination vault-relative path; .excalidraw is appended when omitted.", Required: true},
				},
				Flags: []FlagInfo{
					{Name: "--no-rewrite", Type: "bool", Default: "false", Description: "Do not rewrite inbound wikilinks/embeds."},
				},
				Output:   []string{"moved", "whiteboard", "links_rewritten", "warnings"},
				Mutating: true,
				Examples: []string{
					"lewnotes board mv whiteboards/Kitchen whiteboards/Hall --json",
					"lewnotes board mv Kitchen inbox/Hall --json",
				},
			},
			{
				Name:    "rm",
				Summary: "Soft-delete a whiteboard into .lewnotes/trash.",
				Usage:   "lewnotes board rm <ref> --yes [--json]",
				Args:    []ArgInfo{{Name: "ref", Description: "Whiteboard reference.", Required: true}},
				Flags: []FlagInfo{
					{Name: "--yes", Type: "bool", Default: "false", Description: "Confirm deletion when stdin is not a terminal."},
				},
				Output:   []string{"deleted", "trash_path"},
				Mutating: true,
				Examples: []string{"lewnotes board rm Kitchen --yes --json"},
			},
		},
	},
	{
		Name:    "project",
		Summary: "Create, mark, unmark, and list project hub notes.",
		Children: []CommandInfo{
			{
				Name:     "list",
				Summary:  "List notes with frontmatter project: <key> and their open/done todo counts.",
				Usage:    "lewnotes project list [--json[=lines]]",
				Output:   []string{"key", "id", "path", "title", "open", "done"},
				Examples: []string{"lewnotes project list --json"},
			},
			{
				Name:    "new",
				Summary: "Create a project hub note with project: <key> frontmatter and a starter brief.",
				Usage:   "lewnotes project new <title> [--key KEY] [--folder DIR] [--path PATH] [--body TEXT] [--stdin] [--json]",
				Args:    []ArgInfo{{Name: "title", Description: "Hub title; used for the filename and default project key.", Required: true}},
				Flags: []FlagInfo{
					{Name: "--key", Type: "string", Description: "Project key used by +key todo tokens; defaults to a lowercase slug of the title."},
					{Name: "--folder", Type: "string", Default: "projects", Description: "Folder inside the inbox. Relative paths are under inbox/."},
					{Name: "--path", Type: "string", Description: "Exact note path; must be inside inbox/."},
					{Name: "--body", Type: "string", Description: "Hub body, replacing the default brief template."},
					{Name: "--stdin", Type: "bool", Default: "false", Description: "Read the hub body from stdin."},
				},
				Output:   []string{"id", "path", "title", "etag", "frontmatter"},
				Mutating: true,
				Examples: []string{
					"lewnotes project new 'Kitchen Renovation' --json",
					"lewnotes project new Garden --key garden --folder projects --json",
				},
			},
			{
				Name:    "mark",
				Summary: "Mark an existing note as a project hub by setting frontmatter project: <key>.",
				Usage:   "lewnotes project mark <ref> <key> [--json]",
				Args: []ArgInfo{
					{Name: "ref", Description: "Note reference.", Required: true},
					{Name: "key", Description: "Project key used by +key todo tokens.", Required: true},
				},
				Output:   []string{"id", "path", "title", "etag", "frontmatter"},
				Mutating: true,
				Examples: []string{"lewnotes project mark 'Existing brief' kitchen --json"},
			},
			{
				Name:     "unmark",
				Summary:  "Remove the project role from a note.",
				Usage:    "lewnotes project unmark <ref> [--json]",
				Args:     []ArgInfo{{Name: "ref", Description: "Note reference.", Required: true}},
				Output:   []string{"id", "path", "title", "etag", "frontmatter"},
				Mutating: true,
				Examples: []string{"lewnotes project unmark 'Existing brief' --json"},
			},
		},
	},
	{
		Name:    "todo",
		Summary: "List and edit todo.txt lines in configured todo files.",
		Children: []CommandInfo{
			{
				Name:    "list",
				Summary: "List todo lines with parsed fields and line hashes.",
				Usage:   "lewnotes todo list [--status open|done|all] [--project P] [--context C] [--priority A] [--due-before DATE] [--file FILE] [--q TEXT] [--json[=lines]]",
				Flags: []FlagInfo{
					{Name: "--status", Type: "string", Default: "open", Description: "open, done, or all."},
					{Name: "--project", Type: "string", Description: "Only lines carrying this +project."},
					{Name: "--context", Type: "string", Description: "Only lines carrying this @context."},
					{Name: "--priority", Type: "string", Description: "Only lines with this priority letter."},
					{Name: "--due-before", Type: "string", Description: "Only lines with due: before YYYY-MM-DD."},
					{Name: "--file", Type: "string", Description: "Only this todo file."},
					{Name: "--q", Type: "string", Description: "Case-insensitive substring filter on the raw line."},
				},
				Output: []string{"path", "line", "line_hash", "raw", "fields"},
				Examples: []string{
					"lewnotes todo list --project home --json",
					"lewnotes todo list --status all --file todo.md --json=lines",
				},
			},
			{
				Name:    "add",
				Summary: "Append a todo line to a todo file, creating it if needed.",
				Usage:   "lewnotes todo add <text> [--file todo.md] [--line N] [--above] [--note REF] [--json]",
				Args:    []ArgInfo{{Name: "text", Description: "Todo line text, including +project, @context, and key:value tokens.", Required: true}},
				Flags: []FlagInfo{
					{Name: "--file", Type: "string", Default: "todo.md", Description: "Todo file; must match todos.globs."},
					{Name: "--line", Type: "int", Description: "Insert relative to this existing line."},
					{Name: "--above", Type: "bool", Default: "false", Description: "Insert above --line, or at the top when --line is omitted."},
					{Name: "--note", Type: "string", Description: "Link a description note by id or vault-relative path (writes note:<ref>)."},
				},
				Output:   []string{"todo", "etag"},
				Mutating: true,
				Examples: []string{
					"lewnotes todo add 'Call plumber +home @errands due:2026-01-12' --json",
					"lewnotes todo add 'Fix sink +home' --note notes/sink.md --json",
					"lewnotes todo add 'Ship release' --file todos/work.md --json",
				},
			},
			{
				Name:    "done",
				Summary: "Mark a todo line complete (prepends x <today> and strips priority).",
				Usage:   "lewnotes todo done <file>:<line> [--line-hash HASH] [--json]",
				Args:    []ArgInfo{{Name: "target", Description: "Todo file and line number, e.g. todo.md:4.", Required: true}},
				Flags: []FlagInfo{
					{Name: "--line-hash", Type: "string", Description: "Expected line hash; stale hashes exit 5 with candidates."},
				},
				Output:   []string{"todo", "etag"},
				Mutating: true,
				Examples: []string{"lewnotes todo done todo.md:4 --json"},
			},
			{
				Name:    "undone",
				Summary: "Reopen a completed todo line.",
				Usage:   "lewnotes todo undone <file>:<line> [--line-hash HASH] [--json]",
				Args:    []ArgInfo{{Name: "target", Description: "Todo file and line number, e.g. todo.md:4.", Required: true}},
				Flags: []FlagInfo{
					{Name: "--line-hash", Type: "string", Description: "Expected line hash; stale hashes exit 5 with candidates."},
				},
				Output:   []string{"todo", "etag"},
				Mutating: true,
			},
			{
				Name:    "edit",
				Summary: "Edit a todo line's fields, projects, and contexts in place.",
				Usage:   "lewnotes todo edit <file>:<line> [--set KEY=VALUE]... [--note REF] [--clear-note] [--add-project P] [--rm-project P] [--add-context C] [--rm-context C] [--line-hash HASH] [--json]",
				Args:    []ArgInfo{{Name: "target", Description: "Todo file and line number, e.g. todo.md:4.", Required: true}},
				Flags: []FlagInfo{
					{Name: "--set", Type: "string", Description: "Repeatable KEY=VALUE: completed, priority, due, description, note."},
					{Name: "--note", Type: "string", Description: "Link a description note by id or vault-relative path (writes note:<ref>)."},
					{Name: "--clear-note", Type: "bool", Default: "false", Description: "Remove the note:<ref> metadata token."},
					{Name: "--add-project", Type: "string", Description: "Add a +project token; repeatable."},
					{Name: "--rm-project", Type: "string", Description: "Remove a +project token; repeatable."},
					{Name: "--add-context", Type: "string", Description: "Add an @context token; repeatable."},
					{Name: "--rm-context", Type: "string", Description: "Remove an @context token; repeatable."},
					{Name: "--line-hash", Type: "string", Description: "Expected line hash; stale hashes exit 5 with candidates."},
				},
				Output:   []string{"todo", "etag"},
				Mutating: true,
				Examples: []string{
					"lewnotes todo edit todo.md:4 --set due=2026-01-12 --add-context errands --json",
					"lewnotes todo edit todo.md:4 --note notes/sink.md --json",
				},
			},
			{
				Name:    "projects",
				Summary: "List distinct +project tokens and counts.",
				Usage:   "lewnotes todo projects [--json[=lines]]",
				Output:  []string{"name", "count"},
			},
			{
				Name:    "contexts",
				Summary: "List distinct @context tokens and counts.",
				Usage:   "lewnotes todo contexts [--json[=lines]]",
				Output:  []string{"name", "count"},
			},
		},
	},
	{
		Name:    "search",
		Summary: "Search notes or todos with the shared query grammar.",
		Usage:   "lewnotes search <query> [--limit N] [--json[=lines]]",
		Args:    []ArgInfo{{Name: "query", Description: "Free text plus tag:, path:, is:, has:, todo:open|done|overdue, project:, context:, and -negation.", Required: true}},
		Flags: []FlagInfo{
			{Name: "--limit", Type: "int", Default: "50", Description: "Maximum hits to return."},
			{Name: "--cursor", Type: "string", Description: "Pagination cursor from a previous page."},
		},
		Output: []string{"hits", "total", "next_cursor"},
		Examples: []string{
			"lewnotes search 'tag:project is:unresolved' --json",
			"lewnotes search 'todo:open project:home' --json",
		},
	},
	{
		Name:    "index",
		Summary: "Inspect or rebuild the server's SQLite index.",
		Children: []CommandInfo{
			{
				Name:    "status",
				Summary: "Show scan state and counts.",
				Usage:   "lewnotes index status [--json]",
				Output:  []string{"state", "mode", "files_total", "files_done", "notes", "warnings"},
			},
			{
				Name:    "rescan",
				Summary: "Start a background index scan.",
				Usage:   "lewnotes index rescan [--full] [--json]",
				Flags: []FlagInfo{
					{Name: "--full", Type: "bool", Default: "false", Description: "Rehash and reindex every file."},
				},
				Output:   []string{"state", "full"},
				Mutating: true,
			},
		},
	},
	{
		Name:    "skills",
		Summary: "Print or install the lewnotes agent skill.",
		Children: []CommandInfo{
			{
				Name:    "print",
				Summary: "Write the lewnotes-cli skill to stdout.",
				Usage:   "lewnotes skills print [--json]",
				Output:  []string{"name", "content"},
			},
			{
				Name:    "install",
				Summary: "Install the skill under <dir>/lewnotes-cli/SKILL.md.",
				Usage:   "lewnotes skills install [--dir .agents/skills] [--json]",
				Flags: []FlagInfo{
					{Name: "--dir", Type: "string", Default: ".agents/skills", Description: "Skills directory."},
				},
				Output:   []string{"path"},
				Mutating: true,
			},
		},
	},
	{
		Name:    "completion",
		Summary: "Print a shell completion script.",
		Usage:   "lewnotes completion <bash|zsh|fish>",
		Args:    []ArgInfo{{Name: "shell", Description: "bash, zsh, or fish.", Required: true}},
		Output:  []string{"shell", "script"},
	},
	{
		Name:    "help",
		Summary: "Show human help or the machine-readable command catalogue.",
		Usage:   "lewnotes help [command ...] [--json]",
		Args:    []ArgInfo{{Name: "command", Description: "Optional command path."}},
		Output:  []string{"schema", "version", "commands", "global_flags", "exit_codes"},
	},
}
