# Walkthrough: live CLI smoke and fixes

**Date:** 2026-12-24 · **Plan:** [cli live smoke](../plans/2026-12-24-cli-live-smoke.md) · **Spec:** §13 (CLI)

## What changed

- Added `cli/testdata/scripts/cli.sh`, a self-cleaning live smoke for every
  non-auth CLI command: `version`, `help`, `whoami`, `config get|set`,
  `note list|show|new|append|edit|rm|mv|links|backlinks`, `attach` /
  `attach list`, `todo list|add|done|undone|edit|projects|contexts`, `search`,
  `index status|rescan`, `skills print|install`, `completion`, plus usage and
  conflict exit codes (`2`, `3`, `5`), `--json=lines`, filters, and a temp copy
  of the config for `config set`. It cleans up created notes/todo files via
  soft delete; attachments and empty smoke folders remain (no delete endpoint).
- CLI fixes:
  - `version`, `whoami`, `skills print`, `help`, `completion`, and single-ref
    note commands reject stray arguments/flags with usage exit `2`.
  - `config set` outputs the normalized origin / trimmed device name.
  - `stdinIsTerminal` uses `golang.org/x/term.IsTerminal`; `/dev/null` and
    pipes no longer look like terminals. This restores the `--yes` guard on
    `note rm` in scripts and keeps `login` non-interactive without a TTY.
    Added `golang.org/x/term v0.38.0` (Go 1.25 kept).
- Server fix found while sweeping:
  - `authMiddleware` charged the `VerifyLimiter` (30/min/IP) on every bearer
    request, so a normal CLI command run hit `429` and the 600/min general
    limiter was never reached. It now charges only failed token verifications.
  - Added `TestBearerVerifyLimitCountsFailedVerificationsOnly` in
    `server/internal/api/auth_test.go`: a 40-request valid burst succeeds,
    invalid attempts get `401` x30 then `429` with `Retry-After`, a valid token
    still works during the bad-attempt block, and recovery after a minute.

## Verified

- `cd cli && gofmt -l . && go vet ./... && go test ./...` — pass; rebuilt
  `cli/lewnotes`.
- `cd server && gofmt -l . && go vet ./... && go test ./...` — pass; built a
  disposable server binary.
- Full live smoke against a clean disposable server on `127.0.0.1:8099`
  (fresh vault/data/config, owner setup and token created via API): **337
  checks passed, 0 failed**, no server errors.
- The configured remote instance also had two leftover smoke notes from the
  earlier aborted run; removed them via `lewnotes note rm --yes` and confirmed
  only `inbox/My Note.md` remains, with no todos or attachments.

## What we learned

- The first smoke run hung because the interactive `$EDITOR` was restored
  before testing the "no editor" path; the script now unsets `EDITOR`/`VISUAL`
  explicitly. Any script testing editor flows must neutralize ambient editors.
- `os.Stdin.Stat().Mode()&os.ModeCharDevice` is not a TTY check: `/dev/null`
  is a character device, and `os.Stdin.Name()` is `/dev/stdin`, so checking the
  name cannot identify `/dev/null`. Use `golang.org/x/term`.
- The smoke needed >30 authenticated requests/min, which exposed the bearer
  rate-limiter bug. `VerifyLimiter` must count failures, not valid traffic;
  valid traffic belongs to `GeneralLimiter`.
- Todo line conflicts return candidates as `<line>:<hash>` (no filename), and
  attachment collisions get `-1` suffixes; the script asserts those shapes.

## Remote verification (follow-up)

- The configured instance (`https://omarchy-dev.homelab.lewallen.io`) was
  relaunched from the current `server/` source at 22:00:26 (after the limiter
  fix landed; `bin/lewnotes-core` also rebuilt from the same source).
- Live confirmation on that instance: 35/35 valid bearer `whoami` requests
  succeeded in a burst (old limiter would have returned `429` at #31), and the
  full `cli/testdata/scripts/cli.sh` run reported **337 checks passed, 0
  failed**. Post-run cleanup left only `inbox/My Note.md`, no todo files, and
  the two smoke attachments the script notes it leaves behind.

## Next

- Rebuild/redeploy `lewnotes-core` whenever server source changes (the current
  instance already runs the limiter fix).
- Remaining S6/S7 work: web paste/drop and `/todos` views, attachment metadata
  index/rebuild, todo index tables and `todo:` search filters.
- Revisit list JSON pagination (`next_cursor`/`total`) in a separate contract
  change if agents need cursor paging.
