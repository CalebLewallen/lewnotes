# Walkthrough — CLI login stays on the server page

**Date:** 2026-12-23 · **Related plan:** [S5b handoff](../plans/2026-11-25-cli-login-handoff.md) · **Status:** complete

## What changed

- `cli/cmd/lewnotes/login.go` no longer binds a local `127.0.0.1:0` listener or sends
  `redirect_uri` when creating a login request. The browser is not redirected to
  `http://127.0.0.1:<port>/cb` after approval.
- After Approve, `/cli/authorize` stays on the server's own origin and shows its existing
  in-page "Device approved" outcome. The CLI still completes through its poll loop and
  decrypts the handoff with its per-login key.
- Browser mode is now `!noBrowser && (interactive || forceOpen)`, so `--open` actually works
  in a non-interactive shell as documented. Device-code mode is unchanged.
- The server still accepts an optional loopback `redirect_uri` and returns `redirect_url` for
  API compatibility; no server or OpenAPI change was needed.
- Updated §4.1 of the S5b plan with the 2026-12-23 decision note.

## Verification

- `cd cli && gofmt -l . && go vet ./... && go test ./...` — pass; rebuilt `bin/lewnotes`.
- Live against a throwaway server on `127.0.0.1:8099` (temporary vault/data/config, owner setup,
  PTY with a stubbed `xdg-open`):
  - `lewnotes login http://127.0.0.1:8099 --device-name cli-live` printed the server-hosted
    approve URL and opened no local listener.
  - `POST /api/v1/cli/login/{id}/approve` returned `{"status":"approved","redirect_url":"",...}`.
  - The CLI exited `0` through polling, wrote the `0600` config, and `whoami --json` succeeded.

## What we learned

- The loopback callback was only a browser confirmation page; the poll loop never depended on
  it. Removing it fixes remote/SSH cases where `127.0.0.1` on the browser host is not the CLI
  host, and removes the confusing localhost redirect for remote servers.
- The `/cli/authorize` page already had the no-redirect outcome state, so no web change was
  needed.

## Next

- Rebuild/redeploy the remote server (`lewnotes-core`) with the current SPA embed so approval
  lands on the updated page, and rebuild the CLI on machines using it (`bin/lewnotes` is
  gitignored).
