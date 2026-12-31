# CLI attachment delete and light/narrow visual review

**Status:** complete · 2026-12-29 · **Spec:** [`../../lewnotes-spec.md`](../../lewnotes-spec.md)

## Goal

1. Add `lewnotes attach rm <path> --yes [--json]` over the attachment
   info/delete API, with path resolution, conflict checks, docs, and tests.
2. Review the attachment row menu and collapsed-by-default sidebar in light
   preference and narrow viewports.

## Slices

| # | Slice | Done when |
|---|---|---|
| 1 | CLI client + `attach rm` | Client methods call `GET`/`DELETE /api/v1/attachments/{path...}` with `If-Match`; command resolves exact path, unique path suffix, or unique filename; `--yes` guard, `428`/`412` mapping, catalog entry, and tests are in place. |
| 2 | Docs, goldens, smoke script | `lewnotes attach rm` help/catalog, skill, README, live smoke cleanup, and golden files reflect the new command; CLI tests pass. |
| 3 | Light/narrow visual review | Attachment menu and collapsed sidebar are exercised in an emulated light color scheme and at narrow viewport widths; screenshots are inspected and any real defects recorded/fixed. |

## Status

| Slice | Status |
|---|---|
| 1 | ✅ complete |
| 2 | ✅ complete |
| 3 | ✅ complete (no light theme exists yet; recorded as a finding) |

## Verified 2026-12-29

- `cd cli && go test ./... && go vet ./...` — passed; golden files refreshed for
  help, skills, and completion.
- `bash -n cli/testdata/scripts/cli.sh` — passed; live smoke not run against an
  owner instance.
- Temporary CDP visual review with emulated `prefers-color-scheme: light` at
  1280×900, 390×844, and 320×568: folders start collapsed, attachment menu and
  delete dialog stay within the viewport, no horizontal page scroll, no browser
  exceptions. Light preference is ignored because the app hardcodes dark mode.
  Temporary script and screenshots removed.

## Invariants

- Delete is soft (`.lewnotes/trash`) and sends the attachment's current ETag.
- Notes and whiteboards still use their dedicated delete paths.
- No changes to owner live server or unrelated files; work remains uncommitted.
