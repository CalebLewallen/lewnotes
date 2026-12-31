# Walkthrough: S10 — install, Docker, CI, and release

**Date:** 2026-12-31
**Plan:** `.agents/plans/2026-12-31-s10-install-release.md`

## What changed

- **Single container, built from source.** `docker/Dockerfile` now uses a
  multi-stage `node:26 → golang:1.26 → distroless` build: it runs `npm ci` and
  `npm run build` from `web/`, copies the fresh static output over
  `server/internal/webui/dist`, and cross-compiles a static `lewnotes-core`.
  `.dockerignore` keeps local data, node_modules, and the checked-in dist out of
  the build context.
- **Compose install path.** `docker/docker-compose.yml` pulls
  `ghcr.io/caleblewallen/lewnotes:latest` with a named `lewnotes-data` volume
  and environment overrides for public URL, proxy trust, cookie security, and
  web enablement. Local builds moved to `docker/docker-compose.dev.yml`.
- **Optional web UI.** Added `server.web` (TOML default `true`),
  `LEWNOTES_WEB`, and `-no-web`. The SPA remains embedded; when disabled,
  non-API routes return `404 problem+json`. Added CSP, frame denial, and
  permissions-policy headers in the API middleware.
- **Headless bootstrap.** `POST /api/v1/auth/setup` accepts optional
  `device_name` and returns a one-time `device_token` while keeping browser
  setup unchanged. Added CLI `setup` (interactive or `--password-stdin`) and
  `token list|create|revoke`. Setup validates the device name and public URL
  before creating the owner. OpenAPI, catalogue, completions, skill, and
  golden outputs were updated.
- **CLI installer and skills.** Added `scripts/install.sh`: detects OS/arch,
  downloads a GitHub release archive and `checksums.txt`, verifies SHA-256,
  installs atomically to `~/.local/bin` (or `--bin-dir`), and offers an
  interactive agent skill prompt through `/dev/tty` so `curl | sh` works.
  Choices cover Claude (`~/.claude/skills`), Antigravity
  (`~/.gemini/config/skills`), Aider Desk (`~/.aider-desk/skills`), and the
  shared `~/.agents/skills` used by OpenAI/Codex, Freebuff, OpenCode, Pi, and
  other `.agents`-compatible agents. Non-interactive flags: `--agents`,
  `--no-skills`, `--yes`, `--version`.
- **CI and release.** Added `.github/workflows/ci.yml` (server/CLI format, vet,
  race tests; web check/tests/build; Docker build) and
  `.github/workflows/release.yml` (verify, build Linux/macOS/Windows
  amd64/arm64 CLI archives with checksums, publish GitHub release with the
  installer, and push multi-arch GHCR images tagged `vX.Y.Z` and `latest`).
- **Docs.** Updated README install instructions, `lewnotes.example.toml`, the
  spec's locked decisions/first-run/CLI/deployment sections, `AGENTS.md`, and
  the build-slice plan status.

## What was verified

- `cd server && go vet ./... && go test ./...` — passed. New tests cover the
  setup device token, overlong name rejection before owner creation, web
  disablement, and security headers. `config` tests cover `LEWNOTES_WEB`.
- `cd cli && go test ./...` — passed, including `setup`, `token` commands,
  regenerated help/completion/skill goldens, and the existing agent flow.
- `cd web && npm run check && npm test` — passed (0 errors/warnings, 44 tests).
- Installer smoke with a local HTTP release mirror: verified archive install,
  version output, skill writes to `.agents`, `.claude`, and `.gemini/config`,
  and abort on checksum mismatch. `sh -n scripts/install.sh` passed.
- Live throwaway server smoke on random ports:
  - `LEWNOTES_WEB=false`: `/` → 404; `lewnotes setup --password-stdin` stored a
    token without printing it; `whoami` authenticated via token; `token
    create` and `token list` worked.
  - Web enabled: `/` served the SPA with CSP and `X-Frame-Options: DENY`.
- `docker compose config` passed for both compose files; workflow and compose
  YAML parsed with the repo's `yaml` package.
- Simulated the Docker build stages locally: fresh web build → temp server tree
  → static `linux/amd64` and `linux/arm64` binaries, both reporting the test
  version. `npm run build` emitted the pre-existing chunk/directive warnings.

## Not verified / limitations

- **Docker image build and container runtime were not run on this host**:
  `/var/run/docker.sock` returned permission denied. The Dockerfile and compose
  files were validated by config parsing and a stage-by-stage local simulation,
  not by a real `docker build`/`docker run`.
- CI and release workflows were not executed; only parsed locally.
- No first release/tag has been published. GHCR visibility may need to be set to
  public for anonymous pulls after the first image push.
- No browser visual pass was performed (no web UI change in this slice).

## Next steps

1. On a Docker-capable host, run
   `docker build -f docker/Dockerfile -t lewnotes:test .` and
   `docker compose -f docker/docker-compose.yml up -d`, then verify setup, notes,
   and CLI login through the container.
2. Tag `vX.Y.Z` to run the release workflow; then test the published installer:
   `curl -fsSL https://raw.githubusercontent.com/caleblewallen/lewnotes/main/scripts/install.sh | sh`.
3. Confirm GHCR package visibility is public (or document `docker login ghcr.io`
   for private pulls).
4. Complete the owner's manual browser acceptance for S4–S8.
