# v2 U4: Repeatable packages and an offline cache (apt snapshot, Wine)

## Goal
After this phase, building the same project twice installs the same Ubuntu packages, and the Wine, yabridge and theme downloads come from a cache that is checked before every use and can be moved between machines as one file. Every Wine and yabridge claim rests on a check in the booted ISO. Closes P3 (O3) and P10 (O10). Decision record: D-031.

## Scope
- `internal/project`, `internal/recipe`, `internal/build/input.go`, `internal/workflow`: `packages.snapshot` (set when the recipe is first generated, shown at the gate, validated), the `aptrepo` pin kind, the `wine-sample-exe` pin;
- `engine/20-chroot-up.sh`: the build's apt sources point at `snapshot.ubuntu.com` (restored by `59-chroot-down.sh`); `60-manifest.sh` records `apt_snapshot`;
- `engine/lib/aptcache.py` (new): fetch, verify and serve a signed apt repository's packages from the cache;
- `engine/15-fetch.sh`: the `aptrepo` kind, the cached WineHQ key, and a refusal (exit 14) when a cached file or git checkout no longer matches its pin;
- `engine/50-wine.sh`: WineHQ packages only from the cache;
- `engine/cache.sh` (new), `isobuilder-cli cache export|import`;
- `engine/97-boot-test.sh`, `engine/lib/boot-check.sh`, `internal/verify`: the booted Wine checks;
- `docs/decisions.md` (D-031), `docs/v2-plan.md` (O3, O10).

## What's done
- [x] `packages.snapshot` (UTC, `YYYYMMDDTHHMMSSZ`) defaults to the time the recipe is first generated, is saved with the project and shown in the recipe at the gate. The build checks that the snapshot has the suite, `-updates` and `-security`, and uses it for the build only; the image keeps Ubuntu's normal sources. `components.json` records it.
- [x] WineHQ's packages are fetched through WineHQ's signed index (gpgv against the pinned key, Release SHA256, exact-version dependencies resolved) and stored by sha256. `50-wine.sh` installs only from a local repository made from the verified cache.
- [x] A cached file, index or git checkout that does not match its pin stops the build (exit 14) instead of being fetched again silently.
- [x] `isobuilder-cli cache export|import --project DIR FILE`: one tar archive with `CACHE-SHA256SUMS`; import checks every sum and refuses links out of the archive and unlisted files.
- [x] Booted Wine checks: `wine --version`, a pinned sample `.exe` (7-Zip 26.00 `7zr.exe`, LGPL, boot-test copy only) run as the live user, `yabridgectl` present, `yabridgectl status` as the live user, and `/opt/wine-9.4/bin/wine --version` when iLok is on.

## Errors encountered
| Symptom | Cause | Fix |
|---|---|---|
| `aptcache.py verify` failed with "bad signature" on a good cache | `gpgv` read a relative keyring path from `~/.gnupg` | The keyring path is made absolute |
| After a tampered `.deb`, `fetch` downloaded the file again and passed | The first version refetched on any mismatch | A mismatch now stops with exit 14; the message names the folder to remove |
| `TestStageDeclarations` failed | The new code read `packages`, `wine.options` and `lib/aptcache.py` without declaring them | Declared on `chroot-up`, `fetch-pinned`, `wine` and the boot stages |

## Incompatibilities found and the fallback chosen
- The plan's fallback for the snapshot (pin exact versions) was **not needed**: `snapshot.ubuntu.com` serves noble, plucky and resolute with `-updates` and `-security`, and its Release files have no `Valid-Until` (checked 2026-12-21).
- WineHQ publishes `Packages`, `.gz` and `.bz2` indexes but no `.xz`; `aptcache.py` reads `.gz`.
- The sample `.exe` is a 32-bit console program. It ran on 24.04 (WineHQ staging 9.21 with i386). On 26.04 (stable 11, amd64 only) it relies on Wine's new WoW64 mode: **not run** in this phase.

## Open items
- **iLok:** the Wine 9.4 build for iLok compiles Wine from source and was not built in this phase, so `ilok-wine` has unit tests only (**not run** on a booted ISO). Launching iLok License Manager stays **not run** in every build: PACE's installer is not bundled (SC7).
- **26.04 with Wine:** not built in this phase (**not run**).
- **Network fully off:** the WineHQ, yabridge, theme and sample downloads were taken from an imported cache with the network removed (`unshare -n`, no interfaces). Ubuntu's own packages still come from the snapshot over the network by design, so a whole build with no network at all is **not run**.
- WSL2: same engine path, **not run** until U8.

## Test evidence
Logs in `docs/evidence/v2/u4/` (only the `apt_snapshot` line of each `components.json` is kept, since the file names third-party artwork the host-scope check refuses in the repository). Project `studio-wine`: 24.04.5.1, the U0 project with Wine (staging 9.21) and yabridge on, iLok off; apt snapshot `20261221T095846Z`.

| Test | Result |
|---|---|
| Build with both boots (`--floor-boot=false`) | **71 passed, 0 failed, 7 not run**; boots 771 s (BIOS) and 700 s (UEFI), TCG. The 7 not-run checks are the same as in U0 and U3 |
| `wine --version` in the booted ISO | `wine-9.21 (Staging)` on both firmwares |
| Sample `.exe` (`wine 7zr.exe i` as the live user) | `7-Zip (r) 26.00 (x86) … exit=0` on both firmwares |
| `yabridgectl status` as the live user | lists the VST2, VST3 and CLAP chainloaders and both `yabridge-host` programs, `exit=0`, on both firmwares |
| iLok License Manager | **not run** (PACE's installer is not bundled, SC7) |
| Cache export | 17 690 files, 793 MiB, one archive |
| Tampered archive (one byte changed in a WineHQ `.deb`) | refused: "sha256 mismatch in the imported cache", **exit 14** |
| Fetch from the imported cache with no network (`unshare -n`) | all 14 pins "cached", WineHQ "4 packages verified", exit 0 |
| Second build from a fresh work folder and the imported cache (`--resume=false`) | package manifests **identical** to the first build (`diff -r`: 2 070, 2 070 and 2 181 lines) |

## Exit criteria
| Criterion | Status |
|---|---|
| The same project built twice gives identical package manifests | **Met** |
| A Wine build with the network off succeeds from an imported cache | **Met for the cached inputs** (WineHQ, yabridge, themes, sample `.exe`); Ubuntu packages still need the snapshot service |
| A tampered cache file is rejected (exit 14) | **Met** |
| Every Wine, yabridge and iLok claim rests on a booted-ISO check | **Met** for Wine and yabridge; iLok is **not run** and says so |
| Rule 12 (no regressions) | **Met**: 0 failed; 63 non-Wine checks passed, as in the U3 24.04 build (63 passed), plus 8 Wine checks; the same 7 not run |
