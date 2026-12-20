# v2 U3: Release profile (one place for release differences)

## Goal
After this phase, only `engine/lib/analyze.py` knows how Ubuntu releases differ. The stages read a release profile (the `layout` block in `analysis.json`), and an ISO whose layout matches no known profile stops at `analyze` with exit code 17 instead of being guessed at. Closes P4 (O4).

## Scope
- `engine/lib/analyze.py`: shapes, `layout()`, `facts` and `layout` modes, the accepted release list;
- `engine/00-analyze.sh`: layer names from the shape check, kernel-config layer, `layout-facts.json`;
- `engine/lib.sh`: `need_layout` and `lget` (the layout reader);
- `engine/10-extract.sh`, `20-chroot-up.sh`, `60-manifest.sh`, `80-squash.sh`, `95-verify.sh`, `97-boot-test.sh`, `lib/install_sources.py`;
- `internal/exitcode` (17), `internal/errcat` (SRC-LAYOUT), `internal/release` test, `docs/exit-codes.md`, `docs/errors.md`;
- `testdata/layouts/` and `engine/layout_test.go`;
- `docs/decisions.md` (D-030; D-021 and D-022 marked superseded).

## What's done
- [x] `analysis.json` has a `layout` block: shape, layer names and order, kernel-config layer, manifest format and `.manifest.full`, `install-sources.yaml` form, language layers, extra layer families, the casper files to drop, apt sources to park, GNOME Shell major (D-030).
- [x] The stages read the layout through `lget`; none names a layer or release. `TestNoReleaseBranchesOutsideTheProfile` enforces this (the `grep` exit criterion as a test).
- [x] Unknown layouts stop at `analyze` with "unknown ISO layout: …", SRC-LAYOUT, exit **17**.
- [x] Fixtures from the real ISOs' file names (`analyze.py facts`; no ISO content): `24.04.5.1` and `26.04.1` give their recorded layouts; `unknown-single-filesystem` and `unknown-layer-family` stop with exit 3 from the helper (17 from the build). The facts file the real 26.04 build wrote is identical to the fixture.
- [x] D-021 and D-022 are marked "superseded by the release profile (D-030)".

## Errors encountered
| Symptom | Cause | Fix |
|---|---|---|
| First 24.04 build: extract failed with ENV-DISK (exit 20) | The session's disk was full with the 26.04 work dir still present | Removed that scratch work dir after saving its evidence and resumed; extract onward reran (`first-try-disk-full.txt`). The 24.04 boot tests were then stopped once by a restart of this session's environment and resumed at `boot-bios` |
| The 24.04.5.1 fixture stopped with "diff manifests without the .manifest.full lists" | The plan (and D-021) assumed only 26.04 writes diff manifests; 24.04.5.1 does too, without full lists | `manifest_full` is its own layout field; diffs without full lists are a known form |

## Incompatibilities found and the fallback chosen
Three things v1 did on 26.04 were wrong, found while moving them into the profile (rule 14):
- **The installer's encryption option installed stock Ubuntu.** 26.04 keeps `variations` inside each `install-sources.yaml` source, and `install_sources.py` only removed a top-level key, so the `enhanced-secureboot` variation stayed and pointed at Ubuntu's unchanged layer. It is now removed; subiquity falls back to the source's own `path` and `size` (read in `subiquity/models/source.py`, 2026-12-20). Choosing TPM-backed encryption is therefore no longer offered for a remastered image, which matches SC10.
- **Stale layers shipped.** The `enhanced-secureboot` layers and the language layers' `.manifest.full` files stayed on the 26.04 ISO. The squash stage now drops exactly the files the layout lists (152 on 26.04.1, 54 on 24.04.5.1). New check `no-stale-layers`.
- **Manifests were written in a different format from the source.** Both releases ship diff manifests; v1 wrote full lists. The manifest stage now writes the source's own format (and the full lists on 26.04.1). Subiquity does not read these files.

## Open items
- WSL2: same engine path, **not run** until U8.
- 24.10, 25.04, 25.10 and 26.10 are accepted by the profile from their published file lists (D-027) but have no fixture and no build: **not run**.

## Test evidence
Logs in `docs/evidence/v2/u3/`. Boot tests ran on both firmwares; floor boots were off (`--floor-boot=false`), as in the baselines.

| Release | Baseline | U3 result | Notes |
|---|---|---|---|
| 26.04.1 (`studio26`) | build 5: 60 passed, 0 failed, 7 not run; boots 670 s / 690 s | **63 passed, 0 failed, 7 not run**; boots 661 s / 641 s; 13 structure checks | +1 structure check (`no-stale-layers`), +2 zram checks added in D-020 after build 5. Same 7 not-run checks. 152 files dropped; `install-sources.yaml` has one source and no `variations`; `cdrom.sources` parked from the layout and restored. ISO 6 402 398 208 bytes (build 5: 6 390 632 448) |
| 24.04.5.1 (`studio-desk`) | U0: 62 passed, 0 failed, 7 not run; boots 511 s / 511 s | **63 passed, 0 failed, 7 not run**; boots 711 s / 690 s; 13 structure checks | +1 structure check (`no-stale-layers`); same 7 not-run checks. 54 language files dropped; `install-sources.yaml` keeps the list form with one source; no apt source parked (the layout's list is empty). ISO 6 225 108 992 bytes. Boots were slower than U0 on this machine in U2 too (571 s); no boot check failed |

## Exit criteria
| Criterion | Status |
|---|---|
| Both fixtures give the expected layout | **Met** (`TestLayoutFixtures`, `TestLayoutReleaseDifferences`) |
| An unknown fixture stops with the new code | **Met** (`TestUnknownLayoutsStop`, `TestUnknownLayoutExitCode`: exit 17) |
| A real build of both releases meets rule 12 | **Met**: 0 failed on both, and every check that passed in the baselines passed again |
| No release-specific branches outside `analyze.py` and the layout reader | **Met** (`TestNoReleaseBranchesOutsideTheProfile`) |
| D-021 and D-022 marked superseded | **Met** |
