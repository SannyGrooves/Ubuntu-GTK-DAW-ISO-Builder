# v2 U5: Trustworthy, faster boot tests

## Goal
After this phase, a boot test waits for the live session instead of a fixed delay, says "not ready" when the session never came up (never "failed"), runs boots side by side when the machine has room, and returns exit 0 in a VM when only hardware-only or manual checks could not run. Closes P5 (O5), P6 (O6) and P14 (O14). Decision record: D-035. Two defects found on the boot screenshots were fixed in their own PR (#21, D-037).

## Scope
- `engine/lib/boot-check.sh`: the readiness gate; one extension query with a bounded repeat; extension states, the user's disabled list and extensions that are enabled but not loaded; package-lock holders and portals; Windows-apps checks (D-032) in one shared Wine prefix; no Wine prefix created at login.
- `engine/97-boot-test.sh`: one `boot-test` stage, the test copy built once, the boot scheduler, `boot-matrix.json`; `ISOBUILDER_BOOT_READY_TIMEOUT` and `ISOBUILDER_BOOT_PLANT_SLOW_SHELL` for the not-ready test.
- `internal/build`: the four boot stages become one.
- `internal/verify`: the policy table (required, hardware-only, manual), `not ready`, `fw:ready`, `extensions-active`, `extensions-loaded`, `no-wine-at-login`, the Windows-apps checks, the rtcqs swappiness note.
- `internal/workflow`, `internal/exitcode`, `docs/exit-codes.md`: exit 22 only for required checks.
- `internal/legacy`, `engine/58-apps.sh`: the adaptive-effects script runs as a user unit before the Shell starts (V7).
- `frontend/app/main.js`: the "not ready" badge and the "needs real hardware" / "manual check" notes.
- `docs/decisions.md` (D-035), `docs/legacy-hardware.md`, `docs/v2-plan.md`.

## What's done
- [x] Readiness gate: `graphical.target`, the live user's bus, `org.gnome.Shell` on the bus, the Shell's extensions finished loading (every extension has a state, one is ACTIVE, two answers 5 s apart match), `IsSessionRunning`, the adaptive-effects stamp. One deadline (900 s). The 150 s sleep and the "Failed to connect" retry loop are gone.
- [x] `not ready` is its own status. When the gate times out, every check that needs the session is marked not ready.
- [x] Boot scheduler: a boot starts when memory (plus 2 GiB) and vCPUs allow. KVM when `/dev/kvm` is writable. `boot-<id>.json` records accelerator, vCPUs and boots side by side; `boot-matrix.json` the wall time.
- [x] Verification policy and exit codes: governor, PipeWire quantum and latency are hardware-only; the installer test and iLok License Manager are manual.
- [x] V7 explained and fixed (see below).
- [x] rtcqs's swappiness warning under zram is explained on the result page and in `docs/legacy-hardware.md`.

## Investigations
- **V7, the stock extensions in ERROR.** The adaptive-effects autostart disabled extensions after the Shell had loaded them; GNOME Shell 46 then disables and re-enables every later extension, and Ubuntu's extensions threw in `disable()`. Fixed: a user unit before `graphical-session-pre.target` writes `disabled-extensions`. All stock extensions are ACTIVE on every boot of the final run.
- **V7, `ding` not loaded.** Ubuntu's design: the livecd-rootfs live layer ships `disabled-extensions=['ding@rastersoft.com']` for the installer-only session, and `ubuntu-desktop-installer.service` enables it again when the installer closes. The new `extensions-loaded` check accepts an enabled-but-not-loaded extension only when the live user disabled it.
- **Extensions still loading when the checks ran.** GNOME Shell loads its extensions one after another after it is on the bus; under TCG this takes minutes. On 24.04 at the floor `gnome-extensions list` first answered with nothing (first run: `one-dock` failed on both floor boots). On 26.04 at the floor `gnome-extensions` kept failing with "Failed to connect to GNOME Shell" while a direct `ListExtensions` call answered; and with the direct call, GNOME Shell 50 showed the extension being loaded as ERROR ("Default to error, we set success as the last step" in its `extensionSystem.js`) and the ones not reached yet without a state. Fixed: the extension states come from the Shell's `ListExtensions` (Python and GIO, 60 s timeout); the gate waits until every extension has a state, one is ACTIVE and two answers 5 s apart match; the query is repeated while one is still switching on; an empty answer gives "not run", never "failed".
- **"Unable to lock" at the 4096 MiB floor (build 4).** Not seen in U5's floor boots (two runs, four floor boots). At check time the only package-lock candidates were `unattended-upgrade-shutdown --wait-for-signal` (waits, holds no lock) and, on the 6144 MiB boots, `packagekitd`. The notice is most likely PackageKit's start-up refresh holding the lock for a moment; not reproduced, so not fixed.
- **Light installer window at the floor.** The installer is light on the floor boots and dark on the others in the final run. The portals were active at check time on all four. Hypothesis, not verified: at the floor the installer starts before the settings portal answers and falls back to the light style. Cosmetic; left for U6, which drives the installer.
- **Screenshots (PR 21, D-037).** The top-bar Logo Menu showed WhiteSur's `start-here` icon, another vendor's logo; and `yabridgectl sync`'s setup check opened Wine's Mono installer at login. Both fixed; checks `neutral-start-here` (structure) and `no-wine-at-login` (boot) added.

## Errors encountered
| Symptom | Cause | Fix |
|---|---|---|
| First real boot: gate "not ready" | `org.gnome.Shell.Extensions` is a D-Bus-activated name of the prefs app, not owned by the Shell | Call the interface on `org.gnome.Shell` |
| Second `gnome-extensions` call empty under load | Two calls, the second timed out | One `list --enabled --details` call |
| Floor boots: `one-dock` failed | The Shell returned an empty list | Repeat, gate on a listed extension, empty = not run |
| 6 required checks not run in the first run | iLok License Manager counted as required | iLok is a manual check (PACE's installer is not bundled, SC7) |
| Main boots slower than build 4 (941 s against 562 s) | Three Wine prefixes created per boot under TCG | One shared prefix: Wine checks 170–235 s, main boots about 600 s |
| 26.04 floor boots: 3 required checks not run, exit 22 (first 26.04 run) | `gnome-extensions` could not connect to the busy Shell | Read `ListExtensions` directly (`docs/evidence/v2/u5/26.04-first/`) |
| 26.04: `extensions-active` failed on all 4 boots (second run) | Shell 50 still loading; the extension being loaded shows ERROR | Gate on finished loading (`docs/evidence/v2/u5/26.04-second/`) |
| After the planted run (BIOS and UEFI only), `isobuilder-cli verify` reported 174 passed: it also read the floor boots' results left from the run before | `verify` took the boot list from the project, and old results stayed in the report folder | `97-boot-test.sh` removes every earlier boot result first; `verify` uses the boots listed in `boot-matrix.json`. Checked by rewriting the list to BIOS and UEFI: 98 checks instead of 182. The planted run's in-build result (90 passed, 0 failed, 7 not run, 10 not ready) is in its `build.txt`; its later `verify.json` is kept as `verify-mixed-with-earlier-floor-results.json` |
| A full disk made the 24.04 test-copy `xorriso` fail; the retry then failed on `md5sum.txt` | The test copy swaps files in the ISO tree; a failure left them swapped, and the retry's `rm -rf` of its work folder deleted the saved product live layer | `restore_tree` runs on any exit until the swap is undone and before a new attempt; the contaminated tree was rebuilt from extract. The failure path was hit once by accident, not tested on purpose |
| A 5 s planted timeout gave "ready" | The session was already up when the check started | Plant a slow Shell start in the test copy |

## Test evidence
Project `studio-wine` (24.04.5.1, Wine Staging 9.21, Windows apps, yabridge, iLok on; build 4's legacy settings with floor boots), TCG on 4 CPUs and 15 GiB. Files in `docs/evidence/v2/u5/` (`24.04/`, `26.04/`, `planted-slow-shell/`; earlier runs that found problems in `26.04-first/`, `26.04-second/` and the top-level logs).

| Test | Result |
|---|---|
| 24.04 4-boot matrix, final code | BIOS 601 s, UEFI 601 s, both floors side by side 951 s and 991 s; **wall time 2206 s** against build 4's 2704 s sequential (562+571+791+780). The two 4-vCPU boots run one after the other: on 4 CPUs under TCG they would only slow each other down |
| Readiness | ready on all four, 13 to 66 s after the check started; the extension list answered on the first attempt on every boot |
| Whole verification | **182 passed, 0 failed, 0 not ready, 17 not run** (hardware-only or manual); `isobuilder-cli verify` exit **0** |
| Floor boots at 2 vCPU without the old retry loop | passed (BIOS and UEFI) |
| Planted slow Shell start (Shell delayed 420 s, gate 30 s, BIOS and UEFI) | gate "not ready: org.gnome.Shell did not appear on the session bus" on both; **90 passed, 0 failed, 7 not run, 10 not ready** (8 required); exit **22**. No check was reported failed |
| Policy unit tests | `TestPolicy`, `TestNotReady`, `TestReportCodePolicy`, `TestExtensionsLoaded`, `TestEmptyExtensionList`, `TestNoWineAtLogin` pass |
| 26.04.1 studio26 (build 5 settings: zram, floor boots), final code | BIOS 611 s, UEFI 571 s, floors side by side 801 s and 871 s, **wall 2065 s**; ready on all four (2 to 4 min after the check started: the Shell was still loading extensions); all 9 extensions ACTIVE; **130 passed, 0 failed, 0 not ready, 13 not run** (hardware-only or manual); `isobuilder-cli verify` exit **0** |
| KVM | **not run**: no `/dev/kvm` on the test machine |

## Not run
- KVM boots: the test machine has no `/dev/kvm`. The code path is one `if`.
- WSL2: U8.
