# Plan: live CLI smoke script and fixes

**Status:** complete · **Started:** 2026-12-24 · **Spec:** §13 (CLI)

Goal: prove the rebuilt `lewnotes` CLI works end to end against the logged-in
instance for every command except the login/logout auth flow, and fix whatever
the smoke finds.

## Scope

In:

- Add `cli/testdata/scripts/cli.sh`: a repeatable live smoke that uses the
  existing login config and exercises every non-auth CLI command (`version`,
  `help`, `whoami`, `config get|set`, `note *`, `attach`, `todo *`, `search`,
  `index *`, `skills *`, `completion`) with JSON/exit-code assertions.
- Run it against the configured instance; fix CLI bugs surfaced; rerun until
  green.
- Record findings, fixes, and verification in a walkthrough; update the build
  plan status/next action if warranted.

Out:

- `login`/`logout` (auth flow) live coverage.
- Web UI, server schema/index work, new commands (e.g. `todo move`).

## Status

| Step | Status |
|---|---|
| Write live CLI smoke script | ✅ |
| Run smoke against logged-in instance | ✅ |
| Fix CLI failures found | ✅ |
| Fix server bearer rate limiter found by smoke | ✅ |
| Rerun checks (CLI + server + live smoke) | ✅ |
| Walkthrough + plan status update | ✅ |

## Findings fixed

- `cli/cmd/lewnotes`: `version`, `whoami`, `skills print`, `help`, `completion`
  and the single-ref note commands now reject stray args/flags with usage exit
  `2`; previously several ignored them.
- `cli/cmd/lewnotes`: `config set` reports the normalized server origin and
  trimmed device name.
- `cli/cmd/lewnotes`: `stdinIsTerminal` now uses `golang.org/x/term`; the old
  char-device check treated `/dev/null` as a terminal, so `note rm` skipped the
  required `--yes` guard under scripted stdin and `login` could treat a
  non-TTY as interactive.
- `server/internal/api`: `VerifyLimiter` (30/min/IP) is charged only for failed
  bearer verifications; previously every valid bearer request counted, capping
  CLI/agent traffic at 30 requests/min and making the 600/min general limiter
  unreachable. Added a regression test.

## Remaining observation (not changed)

- `note list` / `search` accept `--cursor`, but their JSON `data` is a bare
  array and does not expose `total`/`next_cursor`; the command catalogue lists
  those response keys. Changing the established array shape is a separate
  contract decision.
