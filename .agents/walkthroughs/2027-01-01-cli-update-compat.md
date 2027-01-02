# Walkthrough: CLI update command and server compatibility checks

**Date:** 2027-01-01 · **Plan:** [CLI update/compat](../plans/2027-01-01-cli-update-compat.md)

## What changed

- **Server compatibility metadata:** `server/internal/version` now declares
  `APIVersion`, `MinCLIVersion` (`0.2.0`), and `BreakingChanges`. Both
  `GET /api/v1/health` (public) and authenticated `GET /api/v1/meta` return a
  `compatibility: {api_version, min_cli_version, breaking_changes?}` block;
  `meta.features` now includes `projects`. `api.Options` accepts
  `MinCLIVersion`/`BreakingChanges` overrides for tests. OpenAPI schema/docs
  updated for both endpoints.
- **CLI client:** `client.Compatibility` plus `Health.Compatibility`,
  `client.Meta`, and `Client.Meta()`.
- **`lewnotes update [--check] [--yes] [--json]`:**
  - Resolves the latest release tag from the `releases/latest` redirect
    (`LEWNOTES_UPDATE_BASE` overrides the GitHub base), downloads the matching
    archive and `checksums.txt`, verifies SHA-256, extracts the binary, and
    replaces the executable atomically via temp file + rename.
  - When authenticated, reads health + meta and warns if the server has features
    the CLI lacks (`The CLI isn't compatible with all features running on the
    server…`) or reports `min_cli_version`/breaking changes newer than the CLI
    (`The server has been upgraded with breaking changes… Run lewnotes update`).
  - Warns when the candidate CLI is ahead of the server or expects features the
    server lacks (`The update will introduce features incompatible with the
    server…` with the README upgrade link), and requires interactive
    confirmation or `--yes` before installing. `--check` reports status without
    replacing anything.
  - Warnings are emitted in the JSON envelope `warnings` array and printed to
    stderr in human output.
- **Catalogue/goldens:** added the `update` command entry and refreshed
  `help.json`, `completion-bash.json`, `skills-print.json`.
- **Docs/skill:** `cli/skills/lewnotes-cli/SKILL.md`, `README.md`, and
  `lewnotes-spec.md` (§10.1 discovery, API table, §13.1 commands, §15.4
  install/update) updated.

## Verified

- `cd server && gofmt -l . && go vet ./... && go test ./...` passed, including
  `TestHealthReportsCompatibilityOverrides` and meta feature/compatibility
  assertions.
- `cd cli && gofmt -l . && go test ./...` passed, including update tests for
  install + checksum verification, checksum mismatch leaving the binary intact,
  ahead-of-server warning + `--yes` requirement, breaking-change warnings,
  missing CLI/server feature warnings, unauthenticated check, version compare
  table, and refreshed JSON goldens.

## Learned / caveats

- The running process does not change its embedded version after replacing the
  binary, so `lewnotes update --check` in the same process still reports the old
  version; the next invocation uses the new binary.
- Replacing a running executable via rename works on Unix; on Windows the rename
  is expected to fail while the binary is running and surfaces the OS error.
- Server maintainers must update `MinCLIVersion`/`BreakingChanges` in
  `server/internal/version` when a server release breaks older CLIs, and keep
  `cliFeatures` in sync with the server feature list when adding a feature.
- Existing installed agent skills on other machines still need
  `lewnotes skills install` (or the installer) to pick up the update section.

## Next

- Consider surfacing compatibility warnings on normal CLI commands (not just
  `update`) so an old CLI notices server breaking changes immediately.
- Publish the next release so the `update` command exists in a released binary
  and the release notes can mention it.
