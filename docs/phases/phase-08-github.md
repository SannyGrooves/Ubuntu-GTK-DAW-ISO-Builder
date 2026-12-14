# Phase 8: GitHub apps and desktop bundles

## Goal
Search GitHub, pin selections to a commit, place the zips on every new user's desktop.

## Scope
`internal/github`, `internal/bundle`, `internal/netretry`, first-login fallback script.

## What's done
- [x] `GET /search/repositories` with `Accept: application/vnd.github+json` and `X-GitHub-Api-Version: 2026-03-10`, falling back to `2022-11-28` on a version error; 10-minute cache.
- [x] Rate limits: `Retry-After` and `x-ratelimit-reset`; a far reset is reported at once with the time and the token hint.
- [x] Token only in the OS keyring; never logged; error bodies redacted (D-015).
- [x] Zip at the pinned SHA, sha256, 200 MB cap, `manifest.json`; warnings for archived, no licence, oversize; localized-desktop fallback script.
- [x] Retries with backoff, jitter, a cap and a total budget (`internal/netretry`).

## Errors encountered
| Symptom | Cause | Fix |
|---|---|---|
| `TestTokenNeverLogged` failed: the token appeared in an error | a server echoed request headers into a 422 body, which went into the error text | `github.Redact` on every error body. |

## Test evidence
`go test ./internal/github ./internal/bundle ./internal/netretry ./internal/recipe` (httptest 200/400-version/403/429/5xx, token scan, manifest, cap, fallback script with a localized desktop).

## Open items
- Live GitHub search not exercised from this session.

## Exit criteria
Met with fakes; a live run is open.
