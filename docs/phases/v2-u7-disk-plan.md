# v2 U7: Disk plan and cleanup

## Goal
The build knows how much disk it needs before it starts, says so on the build page and in `preflight`, and stops at once when the work directory's disk is too small, instead of failing with ENV-DISK twenty minutes in. Each stage's disk use is recorded. Closes P7 (O7). Decision record: D-042.

## Scope
- `engine/00-analyze.sh`, `engine/lib/analyze.py`: `analysis.json` gets a `disk` object (ISO size, packed size of every file in `/casper`, unpacked size of each core layer from `unsquashfs -lls`, the bytes the build drops);
- `engine/10-extract.sh`: reuses every layer `00-analyze.sh` fetched (the standard layer too);
- `internal/preflight/diskplan.go` (new): `Plan`, `CheckBuildDisk`;
- `internal/build/disk.go` (new): per-stage disk record (`DiskLog`);
- `internal/workflow`: plan check before the first stage, `disk.json`, boot-test copy removed after a finished build (`--keep-work` keeps it);
- `cmd/isobuilder-cli`: `preflight --project`, `build --keep-work`;
- `internal/errcat` and `docs/errors.md` (ENV-DISK fix text), README, user guide, Windows FEATURES.

## What's done
- [x] The plan is computed from `analysis.json`: unpacked root (base plus standard, times 1.04 for the merge; base only for a lean build) plus what the stages add, the live layer, the cache, the ISO tree with the new layers, the ISO, and the boot-test copy. With no boot test and the output folder on the same disk (Linux), a copy of the ISO is counted instead. Margin: 5 % plus 1 GiB.
- [x] The build checks free disk against the plan minus what the work directory already holds (a resumed build) before the first stage. Too little stops the build with exit 10 and the computed number; the check is the `disk-plan` line on the build page.
- [x] `isobuilder-cli preflight --project <folder>` shows the same check; without `--project`, or for a project analyzed before U7, the fixed 60 GiB floor (D-007) stays.
- [x] Each stage's peak and end disk use go to `<project>/<os-id>/disk.json` with the plan and the difference.
- [x] After a finished build the boot test's copy of the ISO is deleted (about the size of the ISO), before the ISO is copied out, so the copy reuses that space. `--keep-work` keeps it. `97-boot-test.sh` writes it again when a boot test next runs.
- [x] "Delete the squashfs intermediates after verify": `10-extract.sh` already deletes the stock layers when it has unpacked them. The new layers in the ISO tree and the unpacked root are **kept**: the resume of D-029 needs them, and deleting them would make every later build rerun from squash or extract (rule 14, D-042).

## Errors encountered
| Symptom | Cause | Fix |
|---|---|---|
| `new` failed: "cannot list the minimal layer" | `00-analyze.sh` fetches the base layer only when the live layer has no kernel config | The size loop fetches any core layer that is not there yet |
| casper's `*.size` files gave 3.3 GB for a standard layer that unpacks to 1.7 GB | Those files are not the layer's own size (only the base layer's matched `du`) | Sizes come from `unsquashfs -lls`, files rounded to 4 KiB, hard-linked snaps counted once: within 2 % of `du` on all three layers |
| First plan: 44 GiB for a 31 GiB build | Guessed constants: 5 GiB added by the stages with Wine (measured 2.1 GiB), 10 % plus 2 GiB margin | Calibrated on this build (D-042) |
| The build session's machine restarted during squash | Environment, not the builder | The build was resumed; the finished stages were skipped and the peak (at the boot-test copy) came after the restart |

## Incompatibilities found and the fallback chosen
- A project analyzed before U7 has no sizes: the build runs as before, with no plan check, and `disk.json` says `"planned": false`.
- On WSL2 the ISO is copied to a Windows drive, so the copy is not counted against the distro's disk. Not run on Windows (U8).

## Open items
- 26.04 build with the plan: not run in this session (time and disk). The plan's inputs come from the ISO itself, so it applies; the constants were measured on 24.04 only.
- Floor boots were off in this build; they reuse the same test copy, so they do not change the peak.

## Test evidence
`docs/evidence/v2/u7/24.04.5.1/`: `verify.json` (**73 passed, 0 failed, 7 not run**; the 7 are the hardware-only checks and `install`, exit 22 as before U5), `disk.json`, `analysis-disk.json`, `build-stages.txt`, `peak-disk.txt`.

| Item | Measured | Plan (calibrated) |
|---|---|---|
| Peak disk, 24.04.5.1 with Wine, BIOS and UEFI boots | 31,545 MiB (builder), 31,364 MiB (2 s sampler) | 33,258 MiB before margin (+5.4 %), 35,945 MiB with margin |
| Peak disk, U0 baseline (Wine off) | 29,070 MiB | 27,923 MiB before margin (-3.9 %), 30,343 MiB with margin |
| ISO | 6,798,233,600 B | 7.2 GB |
| Squash / ISO / BIOS boot / UEFI boot | 341 s / 90 s / 691 s (with the test copy) / 641 s | — |

Unit tests: `internal/preflight` (plan, parse, planted low-disk case with the number in the message, df failure is `skipped`), `internal/build` (per-stage peak and end, df failure gives no numbers), `internal/workflow` (low disk stops before any stage with exit 10; the test copy is removed, or kept with `KeepWork`; no plan for an old analysis), `engine` (`analyze.py unpacked`).

## Exit criteria
| Criterion | Status |
|---|---|
| Predicted need within 10 % of the measured peak, both releases | **Met for 24.04** (+5.4 % with Wine, -3.9 % without); **26.04 not run** |
| Planted low-disk case fails preflight with the computed number | **Met** (unit tests) |
| Peak disk and prediction in the evidence | **Met** (`docs/evidence/v2/u7/`) |
| Rule 12 | **Met**: 73 passed, 0 failed, 7 not run (U4 baseline: 71, 0, 7) |
