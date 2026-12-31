#!/usr/bin/env bash
# Live CLI smoke for every non-auth lewnotes command.
#
#   cd cli && bash testdata/scripts/cli.sh
#   LEWNOTES_BIN=/path/to/lewnotes LEWNOTES_CONFIG=/path/to/config.toml \
#     bash cli/testdata/scripts/cli.sh
#
# Uses the already logged-in instance (config file, or LEWNOTES_SERVER/LEWNOTES_TOKEN).
# login and logout are deliberately not exercised. Every note, todo file, and
# whiteboard the run creates is removed at the end (soft-delete, so trash keeps
# them); uploaded attachments are removed with `attach rm`, while empty smoke
# folders remain because the CLI has no directory delete command.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
if [[ -n "${LEWNOTES_BIN:-}" ]]; then
	LE="$LEWNOTES_BIN"
elif [[ -x "$SCRIPT_DIR/../../lewnotes" ]]; then
	LE="$SCRIPT_DIR/../../lewnotes"
else
	LE="lewnotes"
fi

if ! command -v jq >/dev/null 2>&1; then
	echo "jq is required" >&2
	exit 2
fi
if [[ ! -x "$LE" ]]; then
	echo "lewnotes binary not executable: $LE (set LEWNOTES_BIN)" >&2
	exit 2
fi
LE="$(cd "$(dirname "$LE")" && pwd)/$(basename "$LE")"

TMP="$(mktemp -d)"
RUN="smoke-$(date -u +%Y%m%d%H%M%S)-$$"
NOTE_DIR="inbox/$RUN"
TAG="cli-$RUN"
ALPHA_TITLE="Alpha $RUN"
ALPHA_PATH="$NOTE_DIR/$ALPHA_TITLE.md"
BETA_TITLE="Beta $RUN"
BETA_PATH="$NOTE_DIR/$BETA_TITLE.md"
BETA_MOVED_TITLE="Beta-Moved $RUN"
BETA_MOVED_PATH="$NOTE_DIR/$BETA_MOVED_TITLE.md"
TODO_FILE="todos/$RUN.md"
BOARD_DIR="whiteboards/$RUN"
BOARD_NAME="Board-$RUN"
BOARD_PATH="$BOARD_DIR/$BOARD_NAME.excalidraw"
BOARD_MOVED_PATH="$BOARD_DIR/Moved-$RUN.excalidraw"
ATTACHMENT_PATH=""
ATTACHMENT_PATHS=()
CLEANUP_PATHS=()
BOARD_CLEANUP_PATHS=()

pass() {
	PASS=$((PASS + 1))
	printf 'ok - %s\n' "$1"
}

fail() {
	FAIL=$((FAIL + 1))
	printf 'FAIL: %s\n' "$1" >&2
}

register_cleanup() {
	CLEANUP_PATHS+=("$1")
}

cleanup() {
	if ((${#CLEANUP_PATHS[@]})); then
		local path
		for path in "${CLEANUP_PATHS[@]}"; do
			"$LE" note rm "$path" --yes --json >/dev/null 2>&1 </dev/null || true
		done
	fi
	if ((${#BOARD_CLEANUP_PATHS[@]})); then
		local board_path
		for board_path in "${BOARD_CLEANUP_PATHS[@]}"; do
			"$LE" board rm "$board_path" --yes --json >/dev/null 2>&1 </dev/null || true
		done
	fi
	if ((${#ATTACHMENT_PATHS[@]})); then
		local attachment_path
		for attachment_path in "${ATTACHMENT_PATHS[@]}"; do
			"$LE" attach rm "$attachment_path" --yes --json >/dev/null 2>&1 </dev/null || true
		done
	fi
	rm -rf "$TMP"
}
trap cleanup EXIT

PASS=0
FAIL=0
LAST_OUT=""
LAST_ERR=""
LAST_CODE=0

run() {
	LAST_OUT="$("$LE" "$@" 2>"$TMP/stderr" </dev/null)"
	LAST_CODE=$?
	LAST_ERR="$(cat "$TMP/stderr")"
	return 0
}

run_stdin() {
	local input="$1"
	shift
	LAST_OUT="$(printf '%s' "$input" | "$LE" "$@" 2>"$TMP/stderr")"
	LAST_CODE=$?
	LAST_ERR="$(cat "$TMP/stderr")"
	return 0
}

check_eq() {
	if [[ "$2" == "$3" ]]; then
		pass "$1"
	else
		fail "$1 (got [$2], want [$3])"
	fi
}

check_contains() {
	if [[ "$2" == *"$3"* ]]; then
		pass "$1"
	else
		fail "$1 (missing [$3] in [$2])"
	fi
}

check_not_contains() {
	if [[ "$2" != *"$3"* ]]; then
		pass "$1"
	else
		fail "$1 (unexpectedly found [$3])"
	fi
}

must_json() {
	local desc="$1"
	shift
	run "$@" --json
	if ((LAST_CODE != 0)); then
		fail "$desc: lewnotes $* exited $LAST_CODE: $LAST_ERR $LAST_OUT"
		exit 1
	fi
	if [[ "$(jq -r '.ok // false' <<<"$LAST_OUT" 2>/dev/null)" != "true" ]]; then
		fail "$desc: envelope is not ok: $LAST_OUT"
		exit 1
	fi
	pass "$desc"
}

must_stdin_json() {
	local desc="$1" input="$2"
	shift 2
	run_stdin "$input" "$@" --json
	if ((LAST_CODE != 0)); then
		fail "$desc: lewnotes $* exited $LAST_CODE: $LAST_ERR $LAST_OUT"
		exit 1
	fi
	if [[ "$(jq -r '.ok // false' <<<"$LAST_OUT" 2>/dev/null)" != "true" ]]; then
		fail "$desc: envelope is not ok: $LAST_OUT"
		exit 1
	fi
	pass "$desc"
}

expect_exit() {
	local desc="$1" want="$2"
	shift 2
	run "$@"
	check_eq "$desc" "$LAST_CODE" "$want"
}

file_mode() {
	stat -c '%a' "$1" 2>/dev/null || stat -f '%Lp' "$1" 2>/dev/null || echo "?"
}

wait_index_idle() {
	local desc="$1" i
	for i in $(seq 1 80); do
		run index status --json
		if ((LAST_CODE == 0)) && [[ "$(jq -r '.data.state' <<<"$LAST_OUT" 2>/dev/null)" != "scanning" ]]; then
			pass "$desc"
			return 0
		fi
		sleep 0.25
	done
	fail "$desc (index stayed scanning)"
	return 1
}

printf 'lewnotes live CLI smoke: %s\n' "$RUN"
printf 'binary: %s\n' "$LE"

# --- version, help, whoami -------------------------------------------------

must_json "version --json" version
check_eq "version reports dev build" "$(jq -r '.data.version' <<<"$LAST_OUT")" "dev"
VERSION_OUT="$LAST_OUT"
run version
check_eq "version human exit" "$LAST_CODE" 0
check_eq "version human output" "$LAST_OUT" "dev"
run version --no-color
check_eq "version --no-color exit" "$LAST_CODE" 0
run version --timeout 10s
check_eq "version --timeout exit" "$LAST_CODE" 0
run version --quiet
check_eq "version --quiet exit" "$LAST_CODE" 0
check_eq "version --quiet suppresses output" "$LAST_OUT" ""
expect_exit "version rejects unknown flag" 2 version --bogus --json
check_eq "version unknown flag error code" "$(jq -r '.error.code' <<<"$LAST_OUT")" "usage"
expect_exit "version rejects positional arg" 2 version extra --json
expect_exit "help rejects unknown flag" 2 help --bogus --json
expect_exit "help rejects unknown command" 2 help bogus --json

must_json "help --json" help
check_eq "help catalogue schema" "$(jq -r '.data.schema' <<<"$LAST_OUT")" "lewnotes.cli.v1"
HELP_CATALOGUE="$LAST_OUT"
for command in version login logout whoami config note attach board todo search index skills completion help; do
	if jq -e --arg c "$command" '.data.commands[] | select(.name == $c)' <<<"$HELP_CATALOGUE" >/dev/null 2>&1; then
		pass "catalogue lists $command"
	else
		fail "catalogue missing $command"
	fi
done
run help --json
check_eq "help --json exit" "$LAST_CODE" 0
check_eq "--help --json matches help --json" "$LAST_OUT" "$HELP_CATALOGUE"
run --help --json
check_eq "--help --json exit" "$LAST_CODE" 0
check_eq "--help --json matches help --json (flag form)" "$LAST_OUT" "$HELP_CATALOGUE"
run help
check_eq "help human exit" "$LAST_CODE" 0
check_contains "help human shows usage" "$LAST_OUT" "Usage:"
run note new --help --json
check_eq "subcommand --help --json exit" "$LAST_CODE" 0
check_eq "subcommand --help --json name" "$(jq -r '.data.name' <<<"$LAST_OUT")" "new"
run todo --help
check_eq "todo --help exit" "$LAST_CODE" 0
check_contains "todo --help lists children" "$LAST_OUT" "Commands:"
expect_exit "unknown command is usage" 2 frobnicate --json
check_eq "unknown command error code" "$(jq -r '.error.code' <<<"$LAST_OUT")" "usage"

must_json "whoami --json" whoami
check_eq "whoami auth is token" "$(jq -r '.data.auth' <<<"$LAST_OUT")" "token"
WHOAMI_OUT="$LAST_OUT"
check_eq "whoami username present" "$(jq -r 'if (.data.username // "") != "" then "yes" else "no" end' <<<"$LAST_OUT")" "yes"
run whoami
check_eq "whoami human exit" "$LAST_CODE" 0
check_contains "whoami human output" "$LAST_OUT" "via token"
expect_exit "whoami rejects unknown flag" 2 whoami --bogus --json
expect_exit "whoami rejects positional arg" 2 whoami extra --json

# --- config ----------------------------------------------------------------

must_json "config get --json" config get
check_eq "config reports token stored" "$(jq -r '.data.token_set' <<<"$LAST_OUT")" "true"
CFG_PATH="$(jq -r '.data.config_path' <<<"$LAST_OUT")"
ORIGINAL_SERVER="$(jq -r '.data.server' <<<"$LAST_OUT")"
ORIGINAL_DEVICE="$(jq -r '.data.device_name' <<<"$LAST_OUT")"
if [[ -f "$CFG_PATH" ]]; then
	pass "config file exists at $CFG_PATH"
else
	fail "config file missing at $CFG_PATH"
fi
must_json "config get server" config get server
check_eq "config get server value" "$(jq -r '.data.server' <<<"$LAST_OUT")" "$ORIGINAL_SERVER"
must_json "config get device_name" config get device_name
check_eq "config get device_name value" "$(jq -r '.data.device_name' <<<"$LAST_OUT")" "$ORIGINAL_DEVICE"
run config get token --json
check_eq "config get token refused exit" "$LAST_CODE" 2
check_eq "config get token refused code" "$(jq -r '.error.code' <<<"$LAST_OUT")" "usage"
expect_exit "config get unknown key is usage" 2 config get bogus --json
expect_exit "config set token is refused" 2 config set token x --json
expect_exit "config set unknown key is usage" 2 config set bogus value --json
expect_exit "config set invalid server is usage" 2 config set server not-a-url --json
expect_exit "config set empty device_name is usage" 2 config set device_name '' --json

if [[ -f "$CFG_PATH" ]]; then
	CFG_COPY="$TMP/config-copy.toml"
	cp "$CFG_PATH" "$CFG_COPY"
	chmod 600 "$CFG_COPY"
	must_json "config copy get" config get --config "$CFG_COPY"
	check_eq "config copy points at copy" "$(jq -r '.data.config_path' <<<"$LAST_OUT")" "$CFG_COPY"
	must_json "config set device_name on copy" config set device_name "$RUN-device" --config "$CFG_COPY"
	check_eq "config set device_name output" "$(jq -r '.data.value' <<<"$LAST_OUT")" "$RUN-device"
	must_json "config get device_name after set" config get device_name --config "$CFG_COPY"
	check_eq "config set persisted device_name" "$(jq -r '.data.device_name' <<<"$LAST_OUT")" "$RUN-device"
	check_eq "config set preserves 0600 mode" "$(file_mode "$CFG_COPY")" "600"
	must_json "config set server on copy" config set server https://cli-smoke.invalid/ --config "$CFG_COPY"
	check_eq "config set server reports normalized origin" "$(jq -r '.data.value' <<<"$LAST_OUT")" "https://cli-smoke.invalid"
	must_json "config get server after set" config get server --config "$CFG_COPY"
	check_eq "config set persisted server" "$(jq -r '.data.server' <<<"$LAST_OUT")" "https://cli-smoke.invalid"
	must_json "config get on original still unchanged" config get device_name
	check_eq "original config untouched" "$(jq -r '.data.device_name' <<<"$LAST_OUT")" "$ORIGINAL_DEVICE"
fi

# --- notes: create, list, show, append, edit -------------------------------

ALPHA_BODY="# ${ALPHA_TITLE}

See [[${BETA_TITLE}]] and [[Ghost ${RUN}]].
"
must_json "note new Alpha (--folder --body)" note new "$ALPHA_TITLE" --folder "$RUN" --body "$ALPHA_BODY"
register_cleanup "$ALPHA_PATH"
ALPHA_ID="$(jq -r '.data.id' <<<"$LAST_OUT")"
check_eq "note new Alpha path" "$(jq -r '.data.path' <<<"$LAST_OUT")" "$ALPHA_PATH"
check_eq "note new Alpha title" "$(jq -r '.data.title' <<<"$LAST_OUT")" "$ALPHA_TITLE"
if [[ "$ALPHA_ID" =~ ^[0-9A-HJKMNP-TV-Z]{26}$ ]]; then
	pass "note new Alpha assigned a ULID"
else
	fail "note new Alpha id is not a ULID: $ALPHA_ID"
fi
check_eq "note new Alpha etag present" "$(jq -r 'if (.data.etag // "") != "" then "yes" else "no" end' <<<"$LAST_OUT")" "yes"
check_contains "note new Alpha content" "$(jq -r '.data.content' <<<"$LAST_OUT")" "See [[${BETA_TITLE}]] and [[Ghost ${RUN}]]"

BETA_BODY="---
tags: [${TAG}]
---
# ${BETA_TITLE}

Unique marker beta-${RUN} lives here.
"
must_stdin_json "note new Beta (--stdin frontmatter)" "$BETA_BODY" note new "$BETA_TITLE" --folder "$RUN" --stdin
register_cleanup "$BETA_PATH"
BETA_ID="$(jq -r '.data.id' <<<"$LAST_OUT")"
check_eq "note new Beta path" "$(jq -r '.data.path' <<<"$LAST_OUT")" "$BETA_PATH"
check_contains "note new Beta body from stdin" "$(jq -r '.data.content' <<<"$LAST_OUT")" "Unique marker beta-${RUN}"
check_eq "note new Beta tags parsed" "$(jq -r --arg t "$TAG" '.data.tags | index($t) != null' <<<"$LAST_OUT")" "true"
expect_exit "note new outside inbox is usage" 2 note new "Root $RUN" --path "Root-$RUN.md" --json

must_json "note list --path-prefix --json" note list --path-prefix "$NOTE_DIR" --limit 50
check_eq "note list scoped to smoke notes" "$(jq '.data | length' <<<"$LAST_OUT")" "2"
check_eq "note list contains Alpha" "$(jq -r --arg p "$ALPHA_PATH" '[.data[].path] | index($p) != null' <<<"$LAST_OUT")" "true"
check_eq "note list contains Beta" "$(jq -r --arg p "$BETA_PATH" '[.data[].path] | index($p) != null' <<<"$LAST_OUT")" "true"
must_json "note list --tag --json" note list --path-prefix "$NOTE_DIR" --tag "$TAG" --json
check_eq "note list --tag returns only Beta" "$(jq -r '[.data[].path] | join(",")' <<<"$LAST_OUT")" "$BETA_PATH"
must_json "note list --sort path" note list --path-prefix "$NOTE_DIR" --sort path
check_eq "note list --sort path first" "$(jq -r '.data[0].path' <<<"$LAST_OUT")" "$ALPHA_PATH"
must_json "note list --limit 1" note list --path-prefix "$NOTE_DIR" --limit 1
check_eq "note list --limit 1 length" "$(jq '.data | length' <<<"$LAST_OUT")" "1"
run note list --path-prefix "$NOTE_DIR" --json=lines
check_eq "note list --json=lines exit" "$LAST_CODE" 0
check_eq "note list --json=lines item count" "$(jq -s 'length' <<<"$LAST_OUT" 2>/dev/null)" "2"
check_eq "note list --json=lines paths" "$(jq -sr '[.[].path]|sort|join(",")' <<<"$LAST_OUT" 2>/dev/null)" "$ALPHA_PATH,$BETA_PATH"
run note list --path-prefix "$NOTE_DIR"
check_eq "note list human exit" "$LAST_CODE" 0
check_contains "note list human shows Alpha" "$LAST_OUT" "$ALPHA_PATH"
check_contains "note list human shows Beta" "$LAST_OUT" "$BETA_PATH"

must_json "note show by title" note show "$ALPHA_TITLE"
check_eq "note show by title id" "$(jq -r '.data.id' <<<"$LAST_OUT")" "$ALPHA_ID"
check_contains "note show by title content" "$(jq -r '.data.content' <<<"$LAST_OUT")" "See [[${BETA_TITLE}]]"
must_json "note show by path" note show "$ALPHA_PATH"
check_eq "note show by path id" "$(jq -r '.data.id' <<<"$LAST_OUT")" "$ALPHA_ID"
must_json "note show by id" note show "$ALPHA_ID"
check_eq "note show by id path" "$(jq -r '.data.path' <<<"$LAST_OUT")" "$ALPHA_PATH"
run note show "$ALPHA_TITLE"
check_eq "note show human exit" "$LAST_CODE" 0
check_contains "note show human content" "$LAST_OUT" "# ${ALPHA_TITLE}"
run note show "No-Such-Note-$RUN" --json
check_eq "note show missing exit" "$LAST_CODE" 1
check_eq "note show missing error code" "$(jq -r '.error.code' <<<"$LAST_OUT")" "error"
check_contains "note show missing message" "$(jq -r '.error.message' <<<"$LAST_OUT")" "no note matches"
expect_exit "note show rejects extra arg" 2 note show "$ALPHA_TITLE" extra --json
run note links "$ALPHA_TITLE" extra --json
check_eq "note links rejects extra arg" "$LAST_CODE" 2
run note backlinks "$ALPHA_TITLE" extra --json
check_eq "note backlinks rejects extra arg" "$LAST_CODE" 2
run note rm "$ALPHA_TITLE" extra --json
check_eq "note rm rejects extra arg" "$LAST_CODE" 2
run note edit "$ALPHA_TITLE" extra --json
check_eq "note edit rejects extra arg" "$LAST_CODE" 2
run note mv "$ALPHA_TITLE" "$NOTE_DIR/x.md" extra --json
check_eq "note mv rejects extra arg" "$LAST_CODE" 2

must_json "note append positional" note append "$ALPHA_TITLE" "Positional line $RUN"
check_contains "note append positional content" "$(jq -r '.data.content' <<<"$LAST_OUT")" "Positional line $RUN"
must_stdin_json "note append --stdin" "Stdin line $RUN"$'\n' note append "$ALPHA_TITLE" --stdin
check_contains "note append stdin content" "$(jq -r '.data.content' <<<"$LAST_OUT")" "Stdin line $RUN"

EDITOR_SCRIPT="$TMP/editor.sh"
cat >"$EDITOR_SCRIPT" <<EOF
#!/usr/bin/env bash
printf '\nEdited by editor %s\n' "$RUN" >> "\$1"
EOF
chmod +x "$EDITOR_SCRIPT"
export EDITOR="$EDITOR_SCRIPT"
unset VISUAL
must_json "note edit via \$EDITOR" note edit "$ALPHA_TITLE"
check_contains "note edit content saved" "$(jq -r '.data.content' <<<"$LAST_OUT")" "Edited by editor $RUN"
unset EDITOR VISUAL
run note edit "$ALPHA_TITLE" --json
check_eq "note edit without editor is usage" "$LAST_CODE" 2
check_eq "note edit without editor error code" "$(jq -r '.error.code' <<<"$LAST_OUT")" "usage"

# --- links, backlinks, move ------------------------------------------------

must_json "note links Alpha" note links "$ALPHA_TITLE"
check_eq "note links beta resolved" "$(jq -r --arg t "$BETA_TITLE" '.data | map(select((.target // "") == $t and (.resolution == "exact" or .resolution == "suffix"))) | length' <<<"$LAST_OUT")" "1"
check_eq "note links ghost unresolved" "$(jq -r --arg t "Ghost $RUN" '.data | map(select((.target // "") == $t and .resolution == "unresolved")) | length' <<<"$LAST_OUT")" "1"
run note links "$ALPHA_TITLE" --json=lines
check_eq "note links --json=lines exit" "$LAST_CODE" 0
check_eq "note links --json=lines non-empty" "$(jq -s 'length > 0' <<<"$LAST_OUT" 2>/dev/null)" "true"

must_json "note backlinks Beta" note backlinks "$BETA_TITLE"
check_eq "note backlinks includes Alpha" "$(jq -r --arg p "$ALPHA_PATH" '[.data[].path] | index($p) != null' <<<"$LAST_OUT")" "true"
run note backlinks "$BETA_TITLE" --json=lines
check_eq "note backlinks --json=lines exit" "$LAST_CODE" 0
check_eq "note backlinks --json=lines non-empty" "$(jq -s 'length > 0' <<<"$LAST_OUT" 2>/dev/null)" "true"

must_json "note mv rewrites inbound links" note mv "$BETA_TITLE" "$BETA_MOVED_PATH"
register_cleanup "$BETA_MOVED_PATH"
check_eq "note mv moved flag" "$(jq -r '.data.moved' <<<"$LAST_OUT")" "true"
check_eq "note mv new path" "$(jq -r '.data.note.path' <<<"$LAST_OUT")" "$BETA_MOVED_PATH"
check_eq "note mv rewrote at least one link" "$(jq -r '.data.links_rewritten >= 1' <<<"$LAST_OUT")" "true"
must_json "note show Alpha after move" note show "$ALPHA_TITLE"
check_contains "link rewritten to moved title" "$(jq -r '.data.content' <<<"$LAST_OUT")" "[[${BETA_MOVED_TITLE}]]"
check_not_contains "old link target gone" "$(jq -r '.data.content' <<<"$LAST_OUT")" "[[${BETA_TITLE}]]"
must_json "note backlinks moved Beta" note backlinks "$BETA_MOVED_TITLE"
check_eq "moved Beta backlink path" "$(jq -r --arg p "$ALPHA_PATH" '[.data[].path] | index($p) != null' <<<"$LAST_OUT")" "true"
must_json "note links Alpha after move" note links "$ALPHA_TITLE"
check_eq "moved link resolves" "$(jq -r --arg t "$BETA_MOVED_TITLE" '.data | map(select((.target // "") == $t and (.resolution == "exact" or .resolution == "suffix"))) | length' <<<"$LAST_OUT")" "1"

NOREWRITE_TITLE="NoRewrite $RUN"
NOREWRITE_PATH="$NOTE_DIR/$NOREWRITE_TITLE.md"
NOREWRITE_MOVED="$NOTE_DIR/NoRewrite-Moved $RUN.md"
must_json "note new NoRewrite" note new "$NOREWRITE_TITLE" --folder "$RUN" --body "# $NOREWRITE_TITLE"
register_cleanup "$NOREWRITE_PATH"
register_cleanup "$NOREWRITE_MOVED"
must_json "note mv --no-rewrite" note mv "$NOREWRITE_TITLE" "$NOREWRITE_MOVED" --no-rewrite
check_eq "note mv --no-rewrite new path" "$(jq -r '.data.note.path' <<<"$LAST_OUT")" "$NOREWRITE_MOVED"
check_eq "note mv --no-rewrite count" "$(jq -r '.data.links_rewritten // 0' <<<"$LAST_OUT")" "0"

# --- ambiguous refs, delete ------------------------------------------------

must_json "note new duplicate A" note new "Dup $RUN" --folder "$RUN/a" --body "# Dup $RUN"$'\n'
DUP_A="$NOTE_DIR/a/Dup $RUN.md"
register_cleanup "$DUP_A"
must_json "note new duplicate B" note new "Dup $RUN" --folder "$RUN/b" --body "# Dup $RUN"$'\n'
DUP_B="$NOTE_DIR/b/Dup $RUN.md"
register_cleanup "$DUP_B"
run note show "Dup $RUN" --json
check_eq "ambiguous title exits 3" "$LAST_CODE" 3
check_eq "ambiguous title error code" "$(jq -r '.error.code' <<<"$LAST_OUT")" "ambiguous_ref"
check_contains "ambiguous error lists A" "$(jq -r '.error.message' <<<"$LAST_OUT")" "$DUP_A"
check_contains "ambiguous error lists B" "$(jq -r '.error.message' <<<"$LAST_OUT")" "$DUP_B"
must_json "note show disambiguates by path" note show "$DUP_A"
check_eq "note show path picked A" "$(jq -r '.data.path' <<<"$LAST_OUT")" "$DUP_A"

SCRATCH_TITLE="Scratch $RUN"
SCRATCH_PATH="$NOTE_DIR/$SCRATCH_TITLE.md"
must_json "note new Scratch" note new "$SCRATCH_TITLE" --folder "$RUN" --body "# $SCRATCH_TITLE"
register_cleanup "$SCRATCH_PATH"
expect_exit "note rm without --yes is usage" 2 note rm "$SCRATCH_TITLE" --json
check_eq "note rm without --yes error code" "$(jq -r '.error.code' <<<"$LAST_OUT")" "usage"
must_json "note show Scratch still exists" note show "$SCRATCH_TITLE"
must_json "note rm --yes" note rm "$SCRATCH_TITLE" --yes
SCRATCH_TRASH="$(jq -r '.data.trash_path' <<<"$LAST_OUT")"
check_eq "note rm deleted flag" "$(jq -r '.data.deleted' <<<"$LAST_OUT")" "true"
check_contains "note rm reports trash path" "$SCRATCH_TRASH" ".lewnotes/trash/"
run note show "$SCRATCH_TITLE" --json
check_eq "deleted note show exit" "$LAST_CODE" 1
check_eq "deleted note show error code" "$(jq -r '.error.code' <<<"$LAST_OUT")" "error"
check_contains "deleted note show message" "$(jq -r '.error.message' <<<"$LAST_OUT")" "no note matches"

# --- search ----------------------------------------------------------------

must_json "search marker text" search "beta-${RUN}" --limit 10
check_eq "search finds moved Beta" "$(jq -r --arg p "$BETA_MOVED_PATH" '[.data[].path] | index($p) != null' <<<"$LAST_OUT")" "true"
check_eq "search hit has type note" "$(jq -r --arg p "$BETA_MOVED_PATH" '.data[] | select(.path == $p) | .type' <<<"$LAST_OUT")" "note"
must_json "search tag filter" search "tag:${TAG}" --limit 10
check_eq "search tag finds Beta" "$(jq -r --arg p "$BETA_MOVED_PATH" '[.data[].path] | index($p) != null' <<<"$LAST_OUT")" "true"
must_json "search path filter" search "path:${NOTE_DIR}" --limit 50
check_eq "search path finds Alpha" "$(jq -r --arg p "$ALPHA_PATH" '[.data[].path] | index($p) != null' <<<"$LAST_OUT")" "true"
must_json "search is:unresolved" search "is:unresolved" --limit 50
check_eq "search is:unresolved finds Alpha" "$(jq -r --arg p "$ALPHA_PATH" '[.data[].path] | index($p) != null' <<<"$LAST_OUT")" "true"
must_json "search --limit 1" search "beta-${RUN}" --limit 1
check_eq "search --limit 1 result count" "$(jq '.data | length' <<<"$LAST_OUT")" "1"
run search "beta-${RUN}" --limit 10 --json=lines
check_eq "search --json=lines exit" "$LAST_CODE" 0
check_eq "search --json=lines path" "$(jq -sr --arg p "$BETA_MOVED_PATH" 'map(select(.path == $p)) | length' <<<"$LAST_OUT" 2>/dev/null)" "1"
run search "beta-${RUN}" --limit 10
check_eq "search human exit" "$LAST_CODE" 0
check_contains "search human shows path" "$LAST_OUT" "$BETA_MOVED_PATH"
run search "bogus:value" --json
check_eq "search invalid filter exit" "$LAST_CODE" 1
check_eq "search invalid filter code" "$(jq -r '.error.code' <<<"$LAST_OUT")" "error"
check_eq "search invalid filter status" "$(jq -r '.error.status' <<<"$LAST_OUT")" "400"
expect_exit "search missing query is usage" 2 search --json

# --- index -----------------------------------------------------------------

must_json "index status" index status
check_eq "index status has state" "$(jq -r 'if (.data.state // "") != "" then "yes" else "no" end' <<<"$LAST_OUT")" "yes"
check_eq "index status files reported" "$(jq -r '(.data.files_total | type) == "number" and (.data.notes | type) == "number"' <<<"$LAST_OUT")" "true"
must_json "index rescan incremental" index rescan
check_eq "index rescan full false" "$(jq -r '.data.full' <<<"$LAST_OUT")" "false"
wait_index_idle "index returns to idle after incremental rescan"
must_json "index rescan --full" index rescan --full
check_eq "index rescan --full true" "$(jq -r '.data.full' <<<"$LAST_OUT")" "true"
wait_index_idle "index returns to idle after full rescan"
must_json "index status after full rescan" index status
check_eq "index idle after rescan" "$(jq -r '.data.state' <<<"$LAST_OUT")" "idle"
check_eq "index has smoke notes after rescan" "$(jq -r '.data.notes >= 2' <<<"$LAST_OUT")" "true"
must_json "search still works after rescan" search "beta-${RUN}" --limit 10
check_eq "search finds Beta after rescan" "$(jq -r --arg p "$BETA_MOVED_PATH" '[.data[].path] | index($p) != null' <<<"$LAST_OUT")" "true"

# --- attachments -----------------------------------------------------------

PNG_FILE="$TMP/smoke-${RUN}.png"
printf '%s' 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/p9sAAAAASUVORK5CYII=' | base64 -d >"$PNG_FILE"
PNG_SIZE="$(wc -c <"$PNG_FILE" | tr -d ' ')"
PNG_SHA="$(sha256sum "$PNG_FILE" | awk '{print $1}')"

must_json "attach upload" attach "$PNG_FILE" --folder "$RUN"
ATTACHMENT_PATH="$(jq -r '.data.path' <<<"$LAST_OUT")"
ATTACHMENT_PATHS+=("$ATTACHMENT_PATH")
ATTACHMENT_MARKDOWN="$(jq -r '.data.markdown' <<<"$LAST_OUT")"
check_eq "attach path" "$ATTACHMENT_PATH" "attachments/$RUN/smoke-$RUN.png"
check_eq "attach markdown embed" "$ATTACHMENT_MARKDOWN" "![[$ATTACHMENT_PATH]]"
check_eq "attach mime" "$(jq -r '.data.mime' <<<"$LAST_OUT")" "image/png"
check_eq "attach size" "$(jq -r '.data.size' <<<"$LAST_OUT")" "$PNG_SIZE"
check_eq "attach sha256" "$(jq -r '.data.sha256' <<<"$LAST_OUT")" "$PNG_SHA"
run attach "$PNG_FILE" --folder "$RUN"
check_eq "attach human exit" "$LAST_CODE" 0
check_contains "attach human prints upload line" "$LAST_OUT" "Uploaded attachments/$RUN/"
check_contains "attach human prints mime" "$LAST_OUT" "image/png"
check_contains "attach human prints markdown" "$LAST_OUT" "![[attachments/$RUN/"
# The human run uploads a second copy (collision suffix -1); record it for the summary.
SECOND_ATTACHMENT_PATH="$(printf '%s\n' "$LAST_OUT" | sed -n 's/^!\[\[\(.*\)\]\]$/\1/p' | head -n 1)"
if [[ -n "$SECOND_ATTACHMENT_PATH" && "$SECOND_ATTACHMENT_PATH" != "$ATTACHMENT_PATH" ]]; then
	ATTACHMENT_PATHS+=("$SECOND_ATTACHMENT_PATH")
fi

must_json "attach list all" attach list
check_eq "attach list includes uploaded path" "$(jq -r --arg p "attachments/$RUN/smoke-$RUN.png" '[.data[].path] | index($p) != null' <<<"$LAST_OUT")" "true"
check_eq "attach list marks unreferenced orphaned" "$(jq -r --arg p "attachments/$RUN/smoke-$RUN.png" '[.data[] | select(.path == $p) | .orphaned] | first' <<<"$LAST_OUT")" "true"
must_json "attach list --orphaned" attach list --orphaned
check_eq "attach list --orphaned includes upload" "$(jq -r --arg p "attachments/$RUN/smoke-$RUN.png" '[.data[].path] | index($p) != null' <<<"$LAST_OUT")" "true"
run attach list --json=lines
check_eq "attach list --json=lines exit" "$LAST_CODE" 0
check_eq "attach list --json=lines non-empty" "$(jq -s 'length > 0' <<<"$LAST_OUT" 2>/dev/null)" "true"

must_json "note append attachment embed" note append "$ALPHA_TITLE" "$ATTACHMENT_MARKDOWN"
check_contains "Alpha references attachment" "$(jq -r '.data.content' <<<"$LAST_OUT")" "$ATTACHMENT_MARKDOWN"
must_json "attach list after embed" attach list
check_eq "referenced attachment no longer orphaned" "$(jq -r --arg p "attachments/$RUN/smoke-$RUN.png" '[.data[] | select(.path == $p) | .orphaned] | first' <<<"$LAST_OUT")" "false"
must_json "attach list --orphaned after embed" attach list --orphaned
check_eq "referenced attachment excluded from orphan filter" "$(jq -r --arg p "attachments/$RUN/smoke-$RUN.png" '[.data[].path] | index($p) == null' <<<"$LAST_OUT")" "true"

expect_exit "attach directory is usage" 2 attach "$TMP" --json
run attach "$PNG_FILE" --folder "../escape" --json
check_eq "attach traversal folder exit" "$LAST_CODE" 1
check_eq "attach traversal folder status" "$(jq -r '.error.status' <<<"$LAST_OUT")" "400"
run attach "$TMP/does-not-exist.png" --json
check_eq "attach missing file exit" "$LAST_CODE" 1

expect_exit "attach rm without --yes is usage" 2 attach rm "$ATTACHMENT_PATH" --json
check_eq "attach rm without --yes error code" "$(jq -r '.error.code' <<<"$LAST_OUT")" "usage"
must_json "attach rm --yes" attach rm "$ATTACHMENT_PATH" --yes
check_eq "attach rm deleted flag" "$(jq -r '.data.deleted' <<<"$LAST_OUT")" "true"
check_eq "attach rm path" "$(jq -r '.data.path' <<<"$LAST_OUT")" "$ATTACHMENT_PATH"
check_contains "attach rm reports trash path" "$(jq -r '.data.trash_path' <<<"$LAST_OUT")" ".lewnotes/trash/"
must_json "attach list after rm" attach list
check_eq "attach rm removed upload from list" "$(jq -r --arg p "$ATTACHMENT_PATH" '[.data[].path] | index($p) == null' <<<"$LAST_OUT")" "true"
run attach rm "$ATTACHMENT_PATH" --yes --json
check_eq "attach rm missing exit" "$LAST_CODE" 1
if [[ -n "$SECOND_ATTACHMENT_PATH" && "$SECOND_ATTACHMENT_PATH" != "$ATTACHMENT_PATH" ]]; then
	must_json "attach rm by unique filename" attach rm "$(basename "$SECOND_ATTACHMENT_PATH")" --yes
	check_eq "attach rm unique filename deleted" "$(jq -r '.data.deleted' <<<"$LAST_OUT")" "true"
fi

# --- todos -----------------------------------------------------------------

FIRST_TEXT="(A) Call plumber +home @errands due:2026-01-12"
SECOND_TEXT="Second task +work @office due:2026-02-01"
INSERTED_TEXT="Inserted above second +misc"

must_json "todo add first (creates file)" todo add "$FIRST_TEXT" --file "$TODO_FILE"
register_cleanup "$TODO_FILE"
FIRST_ADD_LINE="$(jq -r '.data.todo.line' <<<"$LAST_OUT")"
check_eq "todo add first path" "$(jq -r '.data.todo.path' <<<"$LAST_OUT")" "$TODO_FILE"
check_eq "todo add first raw" "$(jq -r '.data.todo.raw' <<<"$LAST_OUT")" "$FIRST_TEXT"
check_eq "todo add first priority" "$(jq -r '.data.todo.fields.priority' <<<"$LAST_OUT")" "A"
check_eq "todo add first project" "$(jq -r '.data.todo.fields.projects | index("home") != null' <<<"$LAST_OUT")" "true"
check_eq "todo add first context" "$(jq -r '.data.todo.fields.contexts | index("errands") != null' <<<"$LAST_OUT")" "true"
check_eq "todo add first due" "$(jq -r '.data.todo.fields.due' <<<"$LAST_OUT")" "2026-01-12"
check_eq "todo add first etag present" "$(jq -r 'if (.data.etag // "") != "" then "yes" else "no" end' <<<"$LAST_OUT")" "yes"

must_json "todo add second" todo add "$SECOND_TEXT" --file "$TODO_FILE"
SECOND_ADD_LINE="$(jq -r '.data.todo.line' <<<"$LAST_OUT")"
check_eq "todo add second path" "$(jq -r '.data.todo.path' <<<"$LAST_OUT")" "$TODO_FILE"
if ((SECOND_ADD_LINE > FIRST_ADD_LINE)); then
	pass "todo add appends after first"
else
	fail "todo add second line $SECOND_ADD_LINE not after $FIRST_ADD_LINE"
fi

must_json "todo add --above --line" todo add "$INSERTED_TEXT" --file "$TODO_FILE" --line "$SECOND_ADD_LINE" --above
check_eq "todo add --above line position" "$(jq -r '.data.todo.line' <<<"$LAST_OUT")" "$SECOND_ADD_LINE"
check_eq "todo add --above raw" "$(jq -r '.data.todo.raw' <<<"$LAST_OUT")" "$INSERTED_TEXT"

must_json "todo list --status all" todo list --file "$TODO_FILE" --status all
check_eq "todo list all count" "$(jq '.data | length' <<<"$LAST_OUT")" "3"
check_eq "todo list item keys" "$(jq -r '.data[0] | has("path") and has("line") and has("line_hash") and has("raw") and has("fields")' <<<"$LAST_OUT")" "true"
FIRST_LINE="$(jq -r --arg t "$FIRST_TEXT" '.data[] | select(.raw == $t) | .line' <<<"$LAST_OUT")"
FIRST_HASH="$(jq -r --arg t "$FIRST_TEXT" '.data[] | select(.raw == $t) | .line_hash' <<<"$LAST_OUT")"
SECOND_LINE="$(jq -r --arg t "$SECOND_TEXT" '.data[] | select(.raw == $t) | .line' <<<"$LAST_OUT")"
SECOND_HASH="$(jq -r --arg t "$SECOND_TEXT" '.data[] | select(.raw == $t) | .line_hash' <<<"$LAST_OUT")"
INSERTED_LINE="$(jq -r --arg t "$INSERTED_TEXT" '.data[] | select(.raw == $t) | .line' <<<"$LAST_OUT")"
INSERTED_HASH="$(jq -r --arg t "$INSERTED_TEXT" '.data[] | select(.raw == $t) | .line_hash' <<<"$LAST_OUT")"
for value in "$FIRST_LINE" "$FIRST_HASH" "$SECOND_LINE" "$SECOND_HASH" "$INSERTED_LINE" "$INSERTED_HASH"; do
	[[ -n "$value" ]] || {
		fail "todo list did not return a line/hash for every task"
		exit 1
	}
done

must_json "todo list default open" todo list --file "$TODO_FILE"
check_eq "todo list default is open" "$(jq '.data | length' <<<"$LAST_OUT")" "3"
must_json "todo list --status done empty" todo list --file "$TODO_FILE" --status done
check_eq "todo list done empty" "$(jq '.data | length' <<<"$LAST_OUT")" "0"
must_json "todo list --project" todo list --file "$TODO_FILE" --project home
check_eq "todo list --project home" "$(jq -r '[.data[].raw] | join("|")' <<<"$LAST_OUT")" "$FIRST_TEXT"
must_json "todo list --context" todo list --file "$TODO_FILE" --context errands
check_eq "todo list --context errands" "$(jq -r '[.data[].raw] | join("|")' <<<"$LAST_OUT")" "$FIRST_TEXT"
must_json "todo list --priority" todo list --file "$TODO_FILE" --priority A
check_eq "todo list --priority A" "$(jq -r '[.data[].raw] | join("|")' <<<"$LAST_OUT")" "$FIRST_TEXT"
must_json "todo list --due-before" todo list --file "$TODO_FILE" --due-before 2026-01-20
check_eq "todo list --due-before" "$(jq -r '[.data[].raw] | join("|")' <<<"$LAST_OUT")" "$FIRST_TEXT"
must_json "todo list --q" todo list --file "$TODO_FILE" --q plumber
check_eq "todo list --q plumber" "$(jq -r '[.data[].raw] | join("|")' <<<"$LAST_OUT")" "$FIRST_TEXT"
run todo list --file "$TODO_FILE" --status all --json=lines
check_eq "todo list --json=lines exit" "$LAST_CODE" 0
check_eq "todo list --json=lines count" "$(jq -s 'length' <<<"$LAST_OUT" 2>/dev/null)" "3"
run todo list --file "$TODO_FILE"
check_eq "todo list human exit" "$LAST_CODE" 0
check_contains "todo list human shows target" "$LAST_OUT" "$TODO_FILE:$FIRST_LINE"

must_json "todo done" todo done "$TODO_FILE:$FIRST_LINE" --line-hash "$FIRST_HASH"
check_eq "todo done line" "$(jq -r '.data.todo.line' <<<"$LAST_OUT")" "$FIRST_LINE"
check_eq "todo done completed" "$(jq -r '.data.todo.fields.completed' <<<"$LAST_OUT")" "true"
DONE_RAW="$(jq -r '.data.todo.raw' <<<"$LAST_OUT")"
if [[ "$DONE_RAW" =~ ^x\ [0-9]{4}-[0-9]{2}-[0-9]{2}\  ]]; then
	pass "todo done prepends completion marker/date"
else
	fail "todo done raw lacks completion prefix: $DONE_RAW"
fi
check_eq "todo done strips priority" "$(jq -r '.data.todo.fields.priority // ""' <<<"$LAST_OUT")" ""
check_contains "todo done keeps description tokens" "$DONE_RAW" "+home"
DONE_HASH="$(jq -r '.data.todo.line_hash' <<<"$LAST_OUT")"
if [[ -n "$DONE_HASH" && "$DONE_HASH" != "$FIRST_HASH" ]]; then
	pass "todo done changes line hash"
else
	fail "todo done did not change line hash"
fi
must_json "todo list --status done finds it" todo list --file "$TODO_FILE" --status done
check_eq "todo list done count" "$(jq '.data | length' <<<"$LAST_OUT")" "1"
must_json "todo list --status open excludes done" todo list --file "$TODO_FILE" --status open
check_eq "todo list open count after done" "$(jq '.data | length' <<<"$LAST_OUT")" "2"

run todo done "$TODO_FILE:$FIRST_LINE" --line-hash "stale-hash-$RUN" --json
check_eq "stale line hash exit" "$LAST_CODE" 5
check_eq "stale line hash code" "$(jq -r '.error.code' <<<"$LAST_OUT")" "conflict"
check_eq "stale line hash status" "$(jq -r '.error.status' <<<"$LAST_OUT")" "409"
check_contains "stale line hash message has candidates" "$(jq -r '.error.message' <<<"$LAST_OUT")" "current candidates: $FIRST_LINE:"

must_json "todo undone" todo undone "$TODO_FILE:$FIRST_LINE" --line-hash "$DONE_HASH"
check_eq "todo undone completed" "$(jq -r '.data.todo.fields.completed' <<<"$LAST_OUT")" "false"
check_not_contains "todo undone removes x marker" "$(jq -r '.data.todo.raw' <<<"$LAST_OUT")" "x 20"
UNDONE_HASH="$(jq -r '.data.todo.line_hash' <<<"$LAST_OUT")"

must_json "todo edit fields" todo edit "$TODO_FILE:$FIRST_LINE" --line-hash "$UNDONE_HASH" \
	--set due=2026-03-01 --set priority=B
check_eq "todo edit due" "$(jq -r '.data.todo.fields.due' <<<"$LAST_OUT")" "2026-03-01"
check_eq "todo edit priority" "$(jq -r '.data.todo.fields.priority' <<<"$LAST_OUT")" "B"
check_contains "todo edit raw due" "$(jq -r '.data.todo.raw' <<<"$LAST_OUT")" "due:2026-03-01"
check_contains "todo edit raw priority" "$(jq -r '.data.todo.raw' <<<"$LAST_OUT")" "(B)"
EDIT_FIELDS_HASH="$(jq -r '.data.todo.line_hash' <<<"$LAST_OUT")"

must_json "todo edit projects/contexts" todo edit "$TODO_FILE:$FIRST_LINE" --line-hash "$EDIT_FIELDS_HASH" \
	--add-project garden --rm-project home --add-context yard --rm-context errands
check_eq "todo edit added project" "$(jq -r '.data.todo.fields.projects | index("garden") != null' <<<"$LAST_OUT")" "true"
check_eq "todo edit removed project" "$(jq -r '.data.todo.fields.projects | index("home") == null' <<<"$LAST_OUT")" "true"
check_eq "todo edit added context" "$(jq -r '.data.todo.fields.contexts | index("yard") != null' <<<"$LAST_OUT")" "true"
check_eq "todo edit removed context" "$(jq -r '.data.todo.fields.contexts | index("errands") == null' <<<"$LAST_OUT")" "true"
check_contains "todo edit raw garden" "$(jq -r '.data.todo.raw' <<<"$LAST_OUT")" "+garden"
check_contains "todo edit raw yard" "$(jq -r '.data.todo.raw' <<<"$LAST_OUT")" "@yard"
EDIT_PROJECTS_HASH="$(jq -r '.data.todo.line_hash' <<<"$LAST_OUT")"

must_json "todo edit --set completed=true" todo edit "$TODO_FILE:$INSERTED_LINE" --line-hash "$INSERTED_HASH" \
	--set completed=true
check_eq "todo edit set completed true" "$(jq -r '.data.todo.fields.completed' <<<"$LAST_OUT")" "true"
INSERTED_COMPLETED_HASH="$(jq -r '.data.todo.line_hash' <<<"$LAST_OUT")"
must_json "todo edit --set completed=false" todo edit "$TODO_FILE:$INSERTED_LINE" --line-hash "$INSERTED_COMPLETED_HASH" \
	--set completed=false
check_eq "todo edit set completed false" "$(jq -r '.data.todo.fields.completed' <<<"$LAST_OUT")" "false"
INSERTED_UNDONE_HASH="$(jq -r '.data.todo.line_hash' <<<"$LAST_OUT")"
must_json "todo edit --set description" todo edit "$TODO_FILE:$INSERTED_LINE" --line-hash "$INSERTED_UNDONE_HASH" \
	--set "description=Fresh description $RUN"
check_eq "todo edit description" "$(jq -r '.data.todo.fields.description' <<<"$LAST_OUT")" "Fresh description $RUN"

must_json "todo projects" todo projects
check_eq "todo projects includes garden" "$(jq -r '[.data[] | select(.name == "garden")] | length' <<<"$LAST_OUT")" "1"
check_eq "todo projects includes work" "$(jq -r '[.data[] | select(.name == "work")] | length' <<<"$LAST_OUT")" "1"
must_json "todo contexts" todo contexts
check_eq "todo contexts includes yard" "$(jq -r '[.data[] | select(.name == "yard")] | length' <<<"$LAST_OUT")" "1"
check_eq "todo contexts includes office" "$(jq -r '[.data[] | select(.name == "office")] | length' <<<"$LAST_OUT")" "1"
run todo projects --json=lines
check_eq "todo projects --json=lines exit" "$LAST_CODE" 0
check_eq "todo projects --json=lines non-empty" "$(jq -s 'length > 0' <<<"$LAST_OUT" 2>/dev/null)" "true"
run todo contexts
check_eq "todo contexts human exit" "$LAST_CODE" 0
check_contains "todo contexts human shows office" "$LAST_OUT" "office"

expect_exit "todo done target without line is usage" 2 todo done "$TODO_FILE" --json
expect_exit "todo edit with no changes is usage" 2 todo edit "$TODO_FILE:$SECOND_LINE" --json
expect_exit "todo edit unknown --set key is usage" 2 todo edit "$TODO_FILE:$SECOND_LINE" --set bogus=1 --json
run todo list --file "$TODO_FILE" --status bogus --json
check_eq "todo list invalid status exit" "$LAST_CODE" 1
check_eq "todo list invalid status status" "$(jq -r '.error.status' <<<"$LAST_OUT")" "400"

must_json "note rm todo file" note rm "$TODO_FILE" --yes
must_json "todo list after file removal is empty" todo list --file "$TODO_FILE" --status all
check_eq "todo list removed file empty" "$(jq '.data | length' <<<"$LAST_OUT")" "0"

# --- whiteboards -----------------------------------------------------------

must_json "board list" board list
check_eq "board list data type" "$(jq -r '.data | type' <<<"$LAST_OUT")" "array"
must_json "board new" board new "$BOARD_DIR/$BOARD_NAME"
BOARD_CLEANUP_PATHS+=("$BOARD_PATH")
check_eq "board new appends .excalidraw" "$(jq -r '.data.path' <<<"$LAST_OUT")" "$BOARD_PATH"
check_eq "board new element_count" "$(jq -r '.data.element_count' <<<"$LAST_OUT")" "0"
check_eq "board new etag present" "$(jq -r 'if (.data.etag // "") != "" then "yes" else "no" end' <<<"$LAST_OUT")" "yes"
BOARD_ETAG="$(jq -r '.data.etag' <<<"$LAST_OUT")"
run board new "$BOARD_DIR/$BOARD_NAME" --json
check_eq "duplicate board new exit" "$LAST_CODE" "5"
check_eq "duplicate board new code" "$(jq -r '.error.code' <<<"$LAST_OUT")" "conflict"

must_json "board list includes new board" board list
check_eq "board list contains board" "$(jq -r --arg p "$BOARD_PATH" '[.data[].path] | index($p) != null' <<<"$LAST_OUT")" "true"
run board list --json=lines
check_eq "board list --json=lines exit" "$LAST_CODE" "0"
check_eq "board list --json=lines contains board" "$(jq -sr --arg p "$BOARD_PATH" 'map(select(.path == $p)) | length' <<<"$LAST_OUT" 2>/dev/null)" "1"

must_json "board show" board show "$BOARD_NAME"
check_eq "board show path" "$(jq -r '.data.path' <<<"$LAST_OUT")" "$BOARD_PATH"
check_eq "board show etag matches list" "$(jq -r '.data.etag' <<<"$LAST_OUT")" "$BOARD_ETAG"
check_eq "board show scene type" "$(jq -r '.data.scene.type' <<<"$LAST_OUT")" "excalidraw"
run board show "$BOARD_NAME"
check_eq "board show human exit" "$LAST_CODE" "0"
check_contains "board show human scene" "$LAST_OUT" '"type": "excalidraw"'
expect_exit "board show rejects extra arg" 2 board show "$BOARD_NAME" extra --json

must_json "board info" board info "$BOARD_NAME"
check_eq "board info path" "$(jq -r '.data.path' <<<"$LAST_OUT")" "$BOARD_PATH"
check_eq "board info etag matches list" "$(jq -r '.data.etag' <<<"$LAST_OUT")" "$BOARD_ETAG"
check_eq "board info element_count" "$(jq -r '.data.element_count' <<<"$LAST_OUT")" "0"
check_eq "board info omits scene" "$(jq -r 'if (.data | has("scene")) then "no" else "yes" end' <<<"$LAST_OUT")" "yes"
run board info "$BOARD_NAME"
check_eq "board info human exit" "$LAST_CODE" "0"
check_contains "board info human path" "$LAST_OUT" "$BOARD_PATH"
check_contains "board info human etag" "$LAST_OUT" "etag: $BOARD_ETAG"
expect_exit "board info rejects extra arg" 2 board info "$BOARD_NAME" extra --json

BOARD_SCENE_FILE="$TMP/board-scene.excalidraw"
printf '%s' '{"type":"excalidraw","version":2,"source":"smoke-replace","elements":[{"id":"smoke","type":"rectangle"}],"appState":{},"files":{}}' >"$BOARD_SCENE_FILE"
expect_exit "board replace without --etag is usage" 2 board replace "$BOARD_PATH" --file "$BOARD_SCENE_FILE" --json
expect_exit "board replace with both inputs is usage" 2 board replace "$BOARD_PATH" --file "$BOARD_SCENE_FILE" --stdin --etag "$BOARD_ETAG" --json
run board replace "$BOARD_PATH" --file "$BOARD_SCENE_FILE" --etag '"stale-smoke"' --json
check_eq "board replace stale etag exit" "$LAST_CODE" "5"
check_eq "board replace stale etag code" "$(jq -r '.error.code' <<<"$LAST_OUT")" "conflict"
check_eq "board replace stale etag status" "$(jq -r '.error.status' <<<"$LAST_OUT")" "412"
check_eq "board replace stale leaves etag" "$(jq -r 'if (.error.message // "") != "" then "yes" else "no" end' <<<"$LAST_OUT")" "yes"

must_json "board replace --file" board replace "$BOARD_PATH" --file "$BOARD_SCENE_FILE" --etag "$BOARD_ETAG"
BOARD_ETAG2="$(jq -r '.data.etag' <<<"$LAST_OUT")"
check_eq "board replace path" "$(jq -r '.data.path' <<<"$LAST_OUT")" "$BOARD_PATH"
check_eq "board replace scene source" "$(jq -r '.data.scene.source' <<<"$LAST_OUT")" "smoke-replace"
check_eq "board replace scene elements" "$(jq -r '.data.scene.elements | length' <<<"$LAST_OUT")" "1"
if [[ -n "$BOARD_ETAG2" && "$BOARD_ETAG2" != "$BOARD_ETAG" ]]; then
	pass "board replace changes etag"
else
	fail "board replace did not change etag (was [$BOARD_ETAG], now [$BOARD_ETAG2])"
fi
run board replace "$BOARD_PATH" --file "$BOARD_SCENE_FILE" --etag "$BOARD_ETAG" --json
check_eq "board replace old etag now stale exit" "$LAST_CODE" "5"

BOARD_STDIN_SCENE='{"type":"excalidraw","version":2,"source":"smoke-stdin","elements":[],"appState":{},"files":{}}'
must_stdin_json "board replace --stdin" "$BOARD_STDIN_SCENE" board replace "$BOARD_PATH" --stdin --etag "$BOARD_ETAG2"
BOARD_ETAG3="$(jq -r '.data.etag' <<<"$LAST_OUT")"
check_eq "board replace stdin scene source" "$(jq -r '.data.scene.source' <<<"$LAST_OUT")" "smoke-stdin"
must_json "board show after replace" board show "$BOARD_PATH"
check_eq "board show reflects replace" "$(jq -r '.data.scene.source' <<<"$LAST_OUT")" "smoke-stdin"
check_eq "board show etag after replace" "$(jq -r '.data.etag' <<<"$LAST_OUT")" "$BOARD_ETAG3"
must_json "board info after replace" board info "$BOARD_NAME"
check_eq "board info etag after replace" "$(jq -r '.data.etag' <<<"$LAST_OUT")" "$BOARD_ETAG3"

must_json "board mv" board mv "$BOARD_PATH" "$BOARD_MOVED_PATH"
check_eq "board mv moved flag" "$(jq -r '.data.moved' <<<"$LAST_OUT")" "true"
check_eq "board mv path" "$(jq -r '.data.whiteboard.path' <<<"$LAST_OUT")" "$BOARD_MOVED_PATH"
BOARD_CLEANUP_PATHS+=("$BOARD_MOVED_PATH")
run board show "$BOARD_PATH" --json
check_eq "old board path gone after mv" "$LAST_CODE" "1"
must_json "board show moved" board show "$BOARD_MOVED_PATH"
check_eq "moved board scene preserved" "$(jq -r '.data.scene.source' <<<"$LAST_OUT")" "smoke-stdin"

expect_exit "board rm without --yes is usage" 2 board rm "$BOARD_MOVED_PATH" --json
check_eq "board rm without --yes error code" "$(jq -r '.error.code' <<<"$LAST_OUT")" "usage"
must_json "board rm --yes" board rm "$BOARD_MOVED_PATH" --yes
check_eq "board rm deleted flag" "$(jq -r '.data.deleted' <<<"$LAST_OUT")" "true"
BOARD_TRASH="$(jq -r '.data.trash_path' <<<"$LAST_OUT")"
check_contains "board rm reports trash path" "$BOARD_TRASH" ".lewnotes/trash/"
run board show "$BOARD_MOVED_PATH" --json
check_eq "deleted board show exit" "$LAST_CODE" "1"
check_eq "deleted board show code" "$(jq -r '.error.code' <<<"$LAST_OUT")" "error"

# --- skills and completion -------------------------------------------------

must_json "skills print" skills print
check_eq "skills print name" "$(jq -r '.data.name' <<<"$LAST_OUT")" "lewnotes-cli"
check_contains "skills print content" "$(jq -r '.data.content' <<<"$LAST_OUT")" "name: lewnotes-cli"
run skills print
check_eq "skills print human exit" "$LAST_CODE" 0
check_contains "skills print human frontmatter" "$LAST_OUT" "name: lewnotes-cli"
run skills print extra --json
check_eq "skills print rejects extra arg" "$LAST_CODE" 2

SKILL_DIR="$TMP/skills"
must_json "skills install --dir" skills install --dir "$SKILL_DIR"
SKILL_PATH="$(jq -r '.data.path' <<<"$LAST_OUT")"
check_eq "skills install path" "$SKILL_PATH" "$SKILL_DIR/lewnotes-cli/SKILL.md"
if [[ -f "$SKILL_PATH" ]] && grep -q 'name: lewnotes-cli' "$SKILL_PATH"; then
	pass "skills install wrote SKILL.md"
else
	fail "skills install did not write SKILL.md"
fi

must_json "completion bash" completion bash
check_contains "completion bash script" "$(jq -r '.data.script' <<<"$LAST_OUT")" "complete -F _lewnotes lewnotes"
check_contains "completion bash board subcommands" "$(jq -r '.data.script' <<<"$LAST_OUT")" "list new show info replace mv rm"
must_json "completion zsh" completion zsh
check_contains "completion zsh script" "$(jq -r '.data.script' <<<"$LAST_OUT")" "compdef _lewnotes lewnotes"
must_json "completion fish" completion fish
check_contains "completion fish script" "$(jq -r '.data.script' <<<"$LAST_OUT")" "complete -c lewnotes"
run completion bash
check_eq "completion human exit" "$LAST_CODE" 0
check_contains "completion human script" "$LAST_OUT" "_lewnotes"
expect_exit "completion unknown shell is usage" 2 completion powershell --json
expect_exit "completion rejects extra arg" 2 completion bash extra --json

printf '\n%d checks passed, %d failed\n' "$PASS" "$FAIL"
if ((FAIL > 0)); then
	exit 1
fi
