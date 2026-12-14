# Phase 11: Full build and verification

## Goal
From a confirmed recipe to a verified ISO.

## Scope
`internal/build` (stage graph, checkpoints, resume, cancel), `internal/verify`, `engine/95-verify.sh`, `engine/97-boot-test.sh`, `engine/lib/boot-check.sh`.

## What's done
- [x] Stage graph with a hash chain over the inputs; resume skips finished stages and brings the chroot back up first; failure and cancel always run chroot-down with a fresh context.
- [x] Boot test copy (serial console + check unit in the live layer only); SeaBIOS and OVMF; accelerator, CPU, memory and time recorded; screendump.
- [x] Checks report passed / failed / not run with the reason; the installer and installed-system boot are reported as not run (manual checklist, `docs/manual-install-test.md`, U14).

## Errors encountered
| Symptom | Cause | Fix |
|---|---|---|
| Resume re-ran finished chroot stages | wrong skip condition | `Resume && done && !mustDown`. |

## Test evidence
Product build 3 on 24.04.5.1, build 4 (lean, floor boots) and build 5 on 26.04.1 (see `docs/test-report.md`).

## Open items
- A Wine build not run in this session (D-014).
- WSL2 not run (E-001 on the owner's machine).

## Exit criteria
Met on Linux for 24.04 and 26.04; WSL2 remains open.
