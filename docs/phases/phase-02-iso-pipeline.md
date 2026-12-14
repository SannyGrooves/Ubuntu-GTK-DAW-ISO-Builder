# Phase 2: ISO pipeline engine

## Goal
Turn the Phase 0 spike into product engine scripts that remaster a stock Ubuntu Desktop ISO without loop mounts.

## Scope
`engine/` (bash, embedded with `go:embed`), `engine/lib/*.py`, `internal/isoinfo`, `internal/build` (input file, stage graph, runner).

## What's done
- [x] `05-verify.sh` (SHA-256 against `SHA256SUMS`, `gpgv` on `SHA256SUMS.gpg`), `00-analyze.sh` (xorriso reports, release, suite, layers, Shell major, kernel config from the live layer).
- [x] `10-extract.sh` (xorriso `-osirrox`, merge `minimal` + `minimal.standard` with whiteouts, live layer kept apart), `20-chroot-up.sh` / `59-chroot-down.sh` (plain chroot, `policy-rc.d`, fails if any mount is left).
- [x] `60-manifest.sh`, `65-live-layer.sh`, `70-boot.sh`, `80-squash.sh` (zstd, symlinked standard layer, language layers dropped, `install-sources.yaml` both forms), `90-iso.sh` (replays the source El Torito setup with our `-V`), `95-verify.sh`.
- [x] One input file `<work>/input/build.json`; progress lines `STAGE|STATUS|message`; scripts run as root (`sudo` on Linux, `wsl.exe -u root`).
- [x] `internal/isoinfo`: analysis model, support tiers, `VerifyISO`.

## Errors encountered
| Symptom | Cause | Fix |
|---|---|---|
| `missing input key: os.id` | `recipe.OS` had YAML tags only | JSON tags added (also `OverlayRef`, `Pin`, `Step`). |
| `manifest` stage: `TypeError: 'NoneType' object is not iterable` | Go writes empty lists as `null`; Python `.get(k, [])` returns `None` for a present null | `(x or [])` everywhere in the inline Python. |

## Incompatibilities found and the fallback chosen
- Language layers are dropped (C1-1); the installer then offers no language-pack download from the ISO.

## Open items
- 26.04.1 product build run (build 5): ISO built, both firmwares boot. Layout differences D-021 and D-022 were found and fixed on the way.

## Test evidence
- Product build 3 of `ubuntu-24.04.5.1-desktop-amd64.iso` (2026-12-13): every stage passed, `95-verify.sh` 12 structure checks passed. See `docs/test-report.md`.
- `shellcheck -x` clean on every engine script.

## Exit criteria
A stock 24.04 ISO is remastered into a bootable ISO by the engine alone: met (BIOS and UEFI boot in `docs/test-report.md`).
