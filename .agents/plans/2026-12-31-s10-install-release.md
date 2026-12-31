# S10 — Install, Docker, CI, and release

**Status:** code complete · local checks pass · live Docker build and first release tag pending · **Started:** 2026-12-31 · **Spec:** [`../../lewnotes-spec.md`](../../lewnotes-spec.md) §15, §16

Goal: make lewnotes installable the way people actually run it — `lewnotes-core`
plus the embedded web UI in one container from Docker Compose, and the CLI from
a curl installer backed by GitHub release binaries. The installer also offers to
install the `lewnotes-cli` skill for the user's agents.

## Decisions

- **One image.** Multi-stage `node → go → distroless`; the Docker build compiles
  the SPA from `web/` and embeds it, rather than trusting the checked-in dist.
- **Web is optional at runtime.** `server.web` / `LEWNOTES_WEB` defaults to true;
  `-no-web` overrides it. The assets stay embedded, but non-API paths return
  `404 problem+json` when disabled.
- **Headless bootstrap through the CLI.** `POST /api/v1/auth/setup` accepts an
  optional `device_name`; when present it also returns a one-time device token
  (`device_token`), letting `lewnotes setup` create the owner and store a
  credential without a browser. Existing browser setup callers are unchanged.
- **Token management from the CLI.** `lewnotes token list|create|revoke` makes a
  web-less instance manageable after first setup. Tokens are still full-access
  and shown once.
- **Published compose file.** `docker/docker-compose.yml` pulls the GHCR image
  and uses a named data volume; local builds use `docker/docker-compose.dev.yml`.
- **Curl installer with skill prompt.** `scripts/install.sh` detects OS/arch,
  verifies `checksums.txt`, installs to `~/.local/bin` by default, then prompts
  (through `/dev/tty`, so `curl | sh` works) for agent skill destinations:
  Claude (`~/.claude/skills`), Antigravity (`~/.gemini/config/skills`), and the
  universal `~/.agents/skills` used by Codex/OpenAI, Freebuff, OpenCode, Pi and
  most other `.agents`-compatible agents. It can also be driven with
  `--agents` / `--no-skills` and `--version`.
- **Tag-driven releases.** A `vX.Y.Z` tag runs the test suite, publishes static
  CLI archives for Linux/macOS/Windows on amd64/arm64 plus `checksums.txt`, and
  pushes multi-arch `linux/amd64` + `linux/arm64` images to GHCR tagged
  `vX.Y.Z` and `latest`.
- **Security headers.** Add a conservative CSP compatible with the static SPA
  and Excalidraw, plus frame denial and permissions policy.

## Steps

| Step | Status |
|---|---|
| Plan and decisions | ✅ |
| Server web toggle, CSP, setup device-token issuance, OpenAPI/tests | ✅ |
| CLI `setup` and `token list|create|revoke`, catalogue, skill, tests | ✅ |
| `scripts/install.sh` with checksum verification and agent skill prompt | ✅ |
| Multi-stage Dockerfile, release compose, dev compose, `.dockerignore` | ✅ |
| GitHub Actions CI and tag release workflows | ✅ |
| README, spec, example config, slice status, walkthrough | ✅ |
| Run server/CLI/web tests, installer smoke, simulated image build | ✅ |
| Live `docker build` / compose run on a Docker-capable host | ⬜ blocked locally (socket permission denied) |

## Done when

- `cd server && gofmt -l . && go vet ./... && go test ./...` passes.
- `cd cli && gofmt -l . && go test ./...` passes.
- `cd web && npm run check && npm test` passes and the embedded SPA is rebuilt.
- A local installer smoke installs a built archive, verifies checksums, and
  writes the skill to the selected agent directories.
- `docker build -f docker/Dockerfile .` succeeds and the image serves the SPA and
  API; `LEWNOTES_WEB=false` returns a 404 for `/`.
- CI/release workflow YAML is valid and covers tests, CLI archives/checksums,
  multi-arch GHCR image, and release publishing.

## Verification notes (2026-12-31)

Passed: server `go vet` + tests; CLI `go test ./...` with regenerated goldens;
web check/tests (44 tests); installer smoke against a local release mirror
(checksum verification, checksum mismatch rejection, skill copies for Claude,
Antigravity, and universal `.agents`); live headless server smoke (`setup`,
`whoami`, `token create/list`, web-disabled `/` returns 404); web enabled `/`
serves the SPA with CSP and `X-Frame-Options: DENY`; compose config validation;
workflow/compose YAML parsing; simulated multi-stage build produced static
linux/amd64 and arm64 binaries with the fresh web build embedded.

Could not run on this host: `docker build` because `/var/run/docker.sock` is not
accessible to the current user. A Docker-capable host should run the image build
and compose smoke, then push the first `vX.Y.Z` tag to exercise the release
workflow.
