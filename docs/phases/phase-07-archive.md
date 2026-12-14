# Phase 7: Ubuntu package data and search

## Goal
Fast, verified, offline-capable search of installable packages from the three locked suites.

## Scope
`internal/archive`, `internal/search`.

## What's done
- [x] `InRelease` signature check against the embedded Ubuntu archive keyring; every `Packages.xz` checked against the `Release` hashes; deb822 parser; dpkg version comparison.
- [x] Cache with conditional GET, 24 h refresh, stale marking and stale fallback; unverified data is never used, cached or not.
- [x] Search index: newest version per name, exact > prefix > substring > summary > fuzzy; optional trigram index; `compat.Index` adapter (`Lookup`).
- [x] Latency budget 50 ms p95 at 100 000 packages (D-012).

## Errors encountered
| Symptom | Cause | Fix |
|---|---|---|
| First latency run: p95 118 ms | built a full result per hit and a map per query | score rows as integers, build results only for the top `limit`. |

## Test evidence
`go test ./internal/archive ./internal/search`: real `InRelease` verifies; tampered index and foreign signature rejected; offline search from the real `noble-updates` multiverse index; latency p95 15 ms (9 ms with trigram).

## Exit criteria
Met.
