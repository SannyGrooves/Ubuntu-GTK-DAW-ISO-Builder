# v2 U2: Correct, fast resume (per-stage hashing)

## Goal
After this phase, a resumed build reruns only the stages whose script, helpers or inputs changed, and a changed option can never leave the old option's packages behind in the image. Closes P1 (O1).

## Scope
- `internal/build/stagehash.go` (new): the per-stage hash;
- `internal/build/build.go`: `Uses`, `Reads` and `WritesRoot` per stage, `restartIndex`, dropping stale checkpoints;
- `internal/build/stagehash_test.go` (new): declaration check and resume tests;
- `docs/decisions.md` (D-029).

## What's done
- [x] Each stage's checkpoint hash covers the previous stage's hash, its ID and arguments, its script, `lib.sh`, `lib/jget.py`, the helpers it declares (`Uses`) and the inputs it declares (`Reads`). The single hash over every engine file is gone (D-029).
- [x] `Reads` takes `build.json` keys (a key covers everything under it), `*` (the whole input), `@overlay`, `@overlay:<prefix>` and `@bundles`.
- [x] `TestStageDeclarations` fails when a script calls a `lib/` helper, `jget`s a key, reads `$INPUT` whole, or reads the overlay or bundles without declaring it. `TestDeclarationCheckCatchesPlantedDependency` plants a missing dependency and expects the failure.
- [x] Unit tests: an audio change rehashes only audio onward; the theme hash ignores overlay files outside the schema directory; `restartIndex` for all-done, boot changed, audio changed and audio never finished.
- [x] When a stage runs, its checkpoint and every later one are dropped first.
- [x] The `mustDown` rule is kept: a resume that needs chroot stages runs `chroot-up` first.

## Errors encountered
| Symptom | Cause | Fix |
|---|---|---|
| First build on main: "project changed since build-recipe.yml was confirmed" (exit 13) | PRs 8 and 9 changed the recipe output, so the scratch project's confirmation no longer matched | `generate --confirm` on the scratch project (intended behaviour, rule 3) |
| An audio change restarted at `theme` | `theme` declared every overlay file | `theme` reads only `@overlay:root/usr/share/glib-2.0/schemas/`, the only overlay files `10-theme.sh` compiles |
| After `audio.rtirq` was turned off, the resumed build reran `audio` but `rtirq-init` stayed installed | The root from the earlier run is kept and a stage only adds packages | See below |

## Incompatibilities found and the fallback chosen
- **Deviation from the plan (rule 14).** The plan says a change to `audio.*` restarts at `audio`. That keeps packages the old settings installed. Stages that change the root (`theme`, `audio`, `legacy`, `wine`, `yabridge-ilok`, `apps`) now restart from a fresh `extract` when their inputs changed after an earlier finish. A stage that never finished (crash or cancel) still resumes in place. A change to a later stage (manifest, live layer, boot, squash, iso, verify) still restarts at that stage. Cost: measured below, an audio change took 6.5 to 10 minutes this way against 9.5 minutes in place, because squashing the image dominates either way; the source check and analysis are still skipped.
- **v1 build states** have no per-stage hashes, so the first v2 resume of an old work dir reruns everything once.

## Open items
- WSL2: same code path, **not run** until U8.

## Test evidence
Real 24.04.5.1 work dir, project `studio-desk` (U0 settings), CLI built from this branch. Times are wall clock without boot tests unless stated. Logs are in `docs/evidence/v2/u2/`.

| Test | Expected | Result | Time |
|---|---|---|---|
| Seed: full build (`u2-seed.txt`) | everything runs | 12 passed, 0 failed | 10 min 36 s |
| Only `70-boot.sh` changed (`u2-a-boot.txt`) | restart at `boot` | verify-source to live-layer skipped; boot, squash, iso, verify ran; 12 passed | 4 min 10 s (saves about 6.5 min) |
| `audio.rtirq` off, before the extract fix (`u2-c-audio.txt`) | restart at `audio` (plan) | verify-source to theme skipped, audio onward ran; **`rtirq-init` still installed**, which found the flaw | 9 min 35 s |
| `audio.rtirq` back on, with the fix (`u2-d-extract.txt`) | restart at `extract` | verify-source and analyze skipped, extract onward ran; `rtirq-init` installed | 9 min 46 s |
| `audio.rtirq` off, with the fix (`u2-e-rtirq-off.txt`) | restart at `extract`, package gone | verify-source and analyze skipped; `rtirq-init` **not** in the image's dpkg status | 6 min 28 s |
| `lib.sh` changed (a comment appended), boot tests on (`u2-b-lib.txt`) | everything reruns | no stage skipped; 22 stages ran; **112 passed, 0 failed, 13 not run** (`u2-b-lib-verify.txt`) | image in 7 min 2 s; with four boots 52 min 8 s |

**After merging main (b7e51eb).** Main gained 26.x release support, the icon pack and vendored wallpapers while U2 was open. `TestStageDeclarations` found three new undeclared dependencies (`lib/iconpack.py` fed the whole input, the vendored images, `wine.options.ilok`); they are now declared, and the test also checks vendored file names and helpers that receive the whole input (`helperInput`, verified against the helper's source by `TestHelperInputKeys`). The tests above ran on the engine before the merge; on the merged engine:

| Test | Expected | Result | Time |
|---|---|---|---|
| Resume after the merge (`u2-f-merged.txt`) | everything reruns (main changed `lib.sh`) | no stage skipped; 12 passed, 0 failed | 7 min 5 s |
| Resume again, nothing changed (`u2-g-nochange.txt`) | every stage skipped | 18 of 18 skipped; verification 12 passed, 0 failed | under 1 min |

Boot tests were **not run** on the merged engine; the four-boot run above is on the engine before the merge.

## Exit criteria
| Criterion | Status |
|---|---|
| The three resume cases behave as stated on a real 24.04 work dir | **Met** for boot and `lib.sh`; audio **met with the deviation above** (restart at extract) |
| Time saved is recorded | **Met** (table above) |
| Rule 12 holds | **Met.** U0 and U1 ran two boots: 62 passed, 0 failed, 7 not run. This run added the two low-RAM boots (`--floor-boot` default): 112 passed, 0 failed, 13 not run, which is 12 structure checks plus 25 passed and 3 not run per boot, the same per boot as U0. Boots took 571 s / 571 s (U0: 511 s / 511 s) and 771 s / 720 s at the floor. The not-run checks are the same hardware-only ones (governor, PipeWire quantum, latency) and the installer (P14). |
| Declaration-drift test fails on a planted dependency | **Met** (`TestDeclarationCheckCatchesPlantedDependency`) |
