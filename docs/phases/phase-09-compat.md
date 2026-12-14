# Phase 9: Compatibility checks

## Goal
The thirteen checks of section 11 with severity, message, fixes and one-click fixes.

## Scope
`internal/compat`, CLI `check [--simulate]`, `engine/sim-apt.sh`.

## What's done
- [x] Static checks 1, 3–13 with one-click fixes (omit blur, login screen off, eggs off, mitigations on, quantum 256, Wine proposal, remove app, un-remove package or snap).
- [x] Check 2: `apt-get -s install` in a fresh stock root under `<work>-simulate` (D-017); unmet dependencies, conflicts and removals become findings; held-package changes are errors.

## Test evidence
`go test ./internal/compat ./internal/workflow` (scenarios, one-click fixes clear errors, apt output parsing, simulate flow against the fake engine).

## Open items
- None for the checker itself. `check --simulate` ran on the real 24.04.5.1 ISO (2026-12-14): "apt can install the selection in the stock image".

## Exit criteria
Met.
