# CLI update command and server compatibility checks

**Status:** complete · **Started:** 2027-01-01

Goal: let `lewnotes update` fetch the latest CLI release from GitHub, verify it,
and replace the running binary, while checking the authenticated server's
version/features for compatibility before upgrading.

## Decisions

- **Server advertises compatibility in existing discovery endpoints.**
  `/api/v1/health` gains `compatibility: {api_version, min_cli_version,
  breaking_changes}` so clients can check before authenticating; `/api/v1/meta`
  carries the same block plus its `features` list (now including `projects`).
  `MinCLIVersion` and `BreakingChanges` live in `server/internal/version` and
  are updated with future server releases.
- **CLI owns the compatibility messages.** It compares its version and known
  feature set with the server's `min_cli_version`, `features`,
  `breaking_changes`, and candidate release version:
  - server has features the CLI does not → suggest upgrading;
  - CLI older than `min_cli_version`/breaking changes reported → warn that the
    server has breaking changes and to run `lewnotes update`;
  - candidate CLI newer than server or CLI features missing on server → warn
    that the update introduces incompatible features/commands, link the
    README upgrade instructions, and require confirmation (or `--yes`).
- **Update source is GitHub Releases.** `LEWNOTES_UPDATE_BASE` overrides the
  default `https://github.com/caleblewallen/lewnotes/releases` (used by tests
  and mirrors). Latest tag resolves from the `/latest` redirect; archives and
  `checksums.txt` are downloaded from `/download/<tag>/`, SHA-256 verified, and
  the executable replaced by temp-file + rename.
- **Confirmation.** Interactive updates ask before replacing the binary when
  the server may be incompatible; non-interactive or `--json` runs require
  `--yes`. `--check` reports status without installing.
- **Warnings are surfaced.** The CLI JSON envelope's `warnings` array is now
  populated for update compatibility warnings, and human output prints them to
  stderr.

## Steps

| Step | Status |
|---|---|
| Server compatibility fields in health/meta, OpenAPI, tests | ✅ |
| CLI client `Meta` and `Compatibility` types | ✅ |
| CLI `update` command, downloader, compatibility checks, catalogue, test | ✅ |
| Skill and docs (README, spec) updated | ✅ |
| Refresh goldens; run server/CLI tests | ✅ |
| Walkthrough | ✅ |

## Done when

- `cd server && gofmt -l . && go vet ./... && go test ./...` passes.
- `cd cli && gofmt -l . && go test ./...` passes, including update tests.
- `lewnotes update --check --json` reports current/latest/server versions and
  compatibility warnings without modifying the binary.
- `lewnotes update` replaces the executable after checksum verification and
  warns/asks when the server is behind the candidate CLI or the current CLI is
  older than the server's compatibility floor.
