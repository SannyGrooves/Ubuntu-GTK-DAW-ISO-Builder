# ISO builder update v2: from "built" to "rock solid"

## Role and goal

You are updating an existing, working project: the Ubuntu ISO builder in this repository (`main`). It remasters a stock Ubuntu Desktop ISO (24.04 LTS or 26.04 LTS) into a verified, bootable ISO with:
- the WhiteSur theme stack;
- a low-latency audio profile;
- a legacy-hardware profile;
- optional Wine.

It has a Wails wizard and a CLI that share one Go workflow and one bash engine.

Version 1 (`optimized-prompt.md`, phases 0 to 13) is **built and merged**. This update does three things:
1. It makes every build **safe, repeatable and fast to resume**.
2. It closes the **open verification gaps** (installer, Wine, Windows/WSL2, release).
3. It removes the **14 weak spots** (P1–P14) that `mainreport.md` found.

The target design is `docs/schematics/schematic-optimized.pdf`. Change only what a phase below asks for. Everything that works today must keep working.

## Starting state (read before doing anything)

| Where | What is there | Use |
|---|---|---|
| `optimized-prompt.md` | v1 brief: sources S1–S57, sections 1–15, rules 1–11 | **Still in force.** Its rules, sources and section numbers stay valid; this file adds to them. Cite v1 sources by their IDs; new sources start at **S58**. |
| `mainreport.md` | State of `main` on 2026-12-14: phase table, errors fixed, open items, problems **P1–P14**, proposed fixes **O1–O14** | The work list for this update. Each phase below names the P/O numbers it closes. |
| `docs/schematics/` | `schematic-current.pdf` (P markers), `schematic-optimized.pdf` (O markers), Graphviz sources `current.dot`, `optimized.dot` | Keep both up to date. At the end, `current.dot` must match the code and show no open P markers that this update closed. |
| `docs/decisions.md` | W-001, U1–U14, SC notes, P0-01…P0-12, D-001…D-022, E-001…E-003 | Append new entries as **D-023** onward and **E-004** onward. Never delete or renumber an entry. |
| `docs/test-report.md`, `docs/evidence/` | Builds 3 (24.04), 4 (24.04 lean + floor) and 5 (26.04.1), all 0 failed | The **regression baseline**. Every phase that touches the engine reruns at least one real build and compares. |
| `features.md` | Feature IDs and statuses | Update statuses in each phase; from U9 on they are generated. |
| PR #4 (`main-report`) | `mainreport.md`, schematics, fixed status docs | Must be merged before U0 starts (owner's call). |

**Known environment facts, carried over:**
- **E-001:** WSL2 did not start on the owner's Windows PC (VHDX locked). Fixing it needs an elevated `Restart-Service WslService` or a reboot. That is the owner's call.
- **E-003:** cloud Linux containers have no KVM, so QEMU runs in software (TCG) at about 10 to 13 minutes per boot. `dl.winehq.org` and `ubuntu.com` were blocked there. `snapshot.ubuntu.com`, `archive.ubuntu.com`, `releases.ubuntu.com`, GitHub, PyPI and the Go proxy were reachable on 2026-12-14.
- **Toolchain:** Go 1.27.5, Wails v2.17.2 (D-001). Engine: bash plus Python 3 helpers. CI: `windows-latest` and `ubuntu-latest`.

## Rules

**v1 rules 1 to 11 apply unchanged.** These are added:

12. **No regressions.** A phase may not lower any count in the latest `verify.json` of a baseline build. Passed may not drop; failed may not rise. "Not run" may only fall, unless the phase explains why it rose. Prove this with a real build on the release(s) the phase touches.
13. **One phase, one branch, one PR.** Branch `v2-uN-<slug>` from `main`. A PR's CI must be green on both hosts before the next phase builds on it. When phases depend on each other, stack the PRs (base = the previous phase's branch) and say so in the PR body.
14. **Proposals are hypotheses.** O1–O14 come from an analysis, not from tested code. If a phase finds that an O-item is wrong or does not fit, record why in `docs/decisions.md`. Then implement the better fix and update `schematic-optimized.dot`. Do not force the proposal.
15. **Root stays contained.** New engine code must work inside the sandbox runner from U1. No new step may write outside `<work>/` or the project's output folder.
16. **Evidence or "not run".** Each exit criterion has its evidence (log, `verify.json`, screenshot, CI link) in `docs/evidence/v2/uN/`, or is marked `not run` with the reason.

## How to work

- Do the phases in order: U0 to U9. U4 and U7 have no dependency on U3 and may run in parallel with it if two sessions are available.
- **Checkpoints:** stop and report to the owner after **U0**, after the **Wine check in U4**, and **before U8** (U8 needs the owner's Windows PC). A report covers what was found, what was decided, what is blocked, and the options. Between checkpoints, ask only if truly blocked. Otherwise take the recommended default and log it in `docs/decisions.md`.
- **Each phase doc** goes in `docs/phases/v2-uN-<slug>.md` with the v1 headings: Goal; Scope; What's done; Errors encountered (symptom, cause, fix); Incompatibilities and fallback; Open items; Test evidence; Exit criteria.
- **Real builds** use the CLI: `isobuilder-cli build --project <dir>`, with the floor boots on where the phase touches legacy or boot code. Record timings and peak disk next to the v1 numbers.
- **Unit tests:** after a failure, rerun only what failed while fixing it. Run the full suite before the PR.

## Facts to confirm before relying on them (rule 5)

| ID | Hypothesis | Source to read | Used in |
|---|---|---|---|
| V1 | `unshare --mount --pid --fork --propagation private` works as root in WSL2 (Ubuntu 24.04 distro) and in a plain Linux host. All mounts made inside are released when the process dies, including on SIGKILL. | util-linux `unshare(1)`, `mount_namespaces(7)` | U1 |
| V2 | `flock(1)` on a file on WSL2's ext4 work dir is honoured between two `wsl.exe` invocations | `flock(1)`, a test | U1 |
| V3 | apt 2.7+ (24.04: 2.8.x) supports `--snapshot <timestamp>` and `Snapshot: yes` in deb822 sources against `snapshot.ubuntu.com` | S58 https://documentation.ubuntu.com/server/how-to/software/snapshot-service; S59 https://snapshot.ubuntu.com | U4 |
| V4 | The 24.04 and 26.04 desktop installers accept an `autoinstall.yaml` and can run **fully unattended** in QEMU. Known caveat: Launchpad bug 2049516, "Desktop installer does not allow a fully non-interactive autoinstall". | S60 https://discourse.ubuntu.com/t/from-installation-to-provisioning-upgrading-the-ubuntu-desktop-installer/42139; S61 https://bugs.launchpad.net/bugs/2049516; S62 https://github.com/canonical/ubuntu-desktop-provision; S63 https://discourse.ubuntu.com/t/autoinstall-yaml-for-ubuntu-26-04/73083 | U6 |
| V5 | `gdbus wait --session org.gnome.Shell` (GLib ≥ 2.62) exits when the Shell owns its bus name, and `systemctl is-active graphical.target` can be polled for the live session | `gdbus(1)`, `systemd.special(7)` | U5 |
| V6 | Inside WSL2, QEMU can use KVM only with nested virtualization on (`/dev/kvm` present). WHPX is a Windows-side accelerator and **cannot** be used by a QEMU that runs inside WSL2. This corrects `mainreport.md` O6, which says "KVM/WHPX". | Microsoft WSL docs on nested virtualization; QEMU docs on `-accel whpx` | U5, U8 |
| V7 | Why `ding@rastersoft.com` is enabled but not loaded in the live session (24.04 and 26.04) | the extension's metadata and journal from the boot test | U5 |

Each item ends as **confirmed** or **corrected** in `docs/decisions.md`, with the source, the URL and the date read. A phase that depends on an unconfirmed item follows its fallback.

---

## Phases

### U0: Baseline, cleanup and plan check

**Closes:** P12 in part; prepares all others.

**Develop:**
- Confirm PR #4 is merged. Tag the starting point as `v1-baseline` (a lightweight git tag, not a release).
- Rebuild **one 24.04 baseline** (build 3 settings) with the current `main`. Store `verify.json`, timings and peak disk in `docs/evidence/v2/u0/`. Build 4 and 5 evidence stay as the baselines for lean/floor and 26.04.
- Fix the remaining stale text:
  - `phase-01` open item 4 (Vib-era "stop the build container by name");
  - `phase-00` open items that later phases closed;
  - the O6 wording in `mainreport.md` (V6).
- Write `docs/v2-plan.md`: one row per O-item with phase, status (`planned`, `in progress`, `done`, `replaced`) and PR link.

**Exit criteria:**
- The baseline build has 0 failed checks.
- The plan table exists.
- **Stop and report to the owner** with the plan, the baseline numbers and any V-item already found wrong.

### U1: Safe engine runs (sandbox runner and project lock)

**Closes:** P2 (O2), P8 (O8).

**Develop:**
- `engine/run-sandboxed.sh` (new) starts one stage script inside a private mount and PID namespace (V1). Requirements:
  - It is the only way `internal/build` starts a stage, on both adapters.
  - The chroot binds from `20-chroot-up.sh` are made inside the namespace of a long-lived **stage-group process**. Chroot stages 20 to 59 therefore share one namespace for the whole chroot group. Design this explicitly and record it as a decision. Each script must not get its own namespace, or the binds would vanish between stages.
  - `59-chroot-down.sh` stays the normal cleanup. The namespace is the safety net.
- **Project lock:**
  - `internal/build` takes `flock` on `<work>/.lock` and writes PID, host, start time and command into it.
  - A second build of the same project exits with a new error code and a plain message: who holds the lock and since when.
  - A lock whose PID is gone is reported as stale and taken over only with `--force-unlock`.
  - Add the error to `internal/errcat` and to `docs/exit-codes.md`.
- Fault-injection tests (v1 Phase 12 harness):
  - `kill -9` the engine during each chroot stage, then assert that `/proc/mounts` has no entry under the work dir;
  - two concurrent builds of one project.

**Tests:** unit tests for lock parsing and stale detection; integration tests on Linux; the WSL2 versions of both are `not run` until U8.

**Exit criteria:**
- No mount survives a SIGKILL in any stage.
- The second concurrent build is refused with the documented code.
- A real 24.04 build meets rule 12.

### U2: Correct, fast resume (per-stage hashing)

**Closes:** P1 (O1).

**Develop:**
- Replace the single engine hash in `internal/build` (`Prepare`: `InputHash` over all engine files). Each stage's checkpoint hash becomes:
  - its own script;
  - every file it sources or calls (`lib.sh`, `lib/*.py`, `lib/*.sh`), found by a declared dependency list per stage in `Stages()`, not guessed;
  - the `build.json` keys it reads, also declared per stage;
  - the overlay files it writes;
  - the previous stage's checkpoint hash.
- A CI test reads each script and fails if it calls a `lib/` file or `jget`s a key that its declaration lacks. That way the declarations cannot drift.
- Keep the current safety rule: a resume that needs chroot stages runs `chroot-up` first (`mustDown`).

**Tests:**
- Change only `70-boot.sh`: resume restarts at `boot`.
- Change `lib.sh`: everything reruns.
- Change only `audio.*` keys: resume restarts at `audio`.
- The declaration-drift test fails on a planted missing dependency.

**Exit criteria:**
- The three resume cases behave as stated on a real 24.04 work dir.
- Time saved is recorded.
- Rule 12 holds.

### U3: Release profile (one place for release differences)

**Closes:** P4 (O4).

**Develop:**
- `00-analyze.sh` and `lib/analyze.py` write a `layout` block into `analysis.json`:
  - squashfs layer names and order;
  - which layer holds the kernel and its config;
  - manifest format (`plain` or `diff`);
  - `install-sources.yaml` form (`list` or `dict`);
  - extra layer families (for example `enhanced-secureboot`);
  - apt sources to park during the build (the `file:///cdrom` source of D-022);
  - GNOME Shell version.
- `10-extract.sh`, `20-chroot-up.sh`, `59-chroot-down.sh`, `65-live-layer.sh` and `80-squash.sh` read the layout instead of branching on the release.
- An ISO whose layout does not match any known shape stops at `analyze` with a plain message (new error code). It never guesses.
- Fixtures: `testdata/layouts/24.04.5.1.json` and `26.04.1.json`, made from the real ISOs' file lists (no ISO content committed). Engine unit tests run the layout code against both.

**Tests:**
- Both fixtures give the expected layout.
- An unknown fixture stops with the new code.
- A real build of both releases meets rule 12.

**Exit criteria:**
- `grep` finds no release-specific branches outside `analyze.py` and the layout reader.
- D-021 and D-022 are marked "superseded by the release profile (D-0xx)".

### U4: Repeatable packages and an offline cache (apt snapshot, Wine), CHECKPOINT after the Wine check

**Closes:** P3 (O3), P10 (O10), and the v1 Wine gap.

**Develop:**
1. **apt snapshot pin (V3):**
   - The project gets `packages.snapshot`, a UTC timestamp `YYYYMMDDTHHMMSSZ`. Default: the time `generate` runs, shown at the gate.
   - `20-chroot-up.sh` points the stock sources at that snapshot for the build only. The shipped image keeps Ubuntu's normal sources.
   - The image manifest records the snapshot.
   - **Fallback:** if V3 fails, record exact package versions from the first build and pin them with `apt-get install pkg=version`. Say which was used.
2. **Offline artifact cache:**
   - `15-fetch.sh` fetches the WineHQ key, the WineHQ `.deb`s for the held `wine.version` (with their dependencies from WineHQ's repo) and the yabridge release, each by sha256.
   - It stores them in the existing cache keyed by sha256.
   - `isobuilder-cli cache export|import <file>` moves the cache between machines as one archive with a checksum list.
   - `50-wine.sh` and `55-yabridge-ilok.sh` install **only** from the cache, never from the network.
3. **Wine check:**
   - Fill the cache on a machine that can reach `dl.winehq.org`. That can be the owner's PC through the CLI, or a session whose network allows it.
   - Build 24.04 with Wine and yabridge on and boot it.
   - Run `wine --version`, a sample `.exe` (a small open-source Windows program, pinned), `yabridgectl status`, and check whether iLok License Manager launches.
   - Record each result in `verify.json`.
   - **Stop and report to the owner** with the results before continuing.

**Tests:**
- The same project built twice gives identical package manifests.
- A Wine build with the network off succeeds from an imported cache.
- A tampered cache file is rejected (exit 14).

**Exit criteria:**
- Every Wine, yabridge and iLok claim in the docs rests on a booted-ISO check. This is v1 definition of done item 4.
- Rule 12 holds.

### U5: Trustworthy, faster boot tests

**Closes:** P5 (O5), P6 (O6), P14 (O14), the observations in `mainreport.md` section 5.

**Develop:**
- **Readiness gates** in `engine/lib/boot-check.sh` (V5):
  - Wait for `graphical.target`.
  - Wait for the live user's session bus, then `gdbus wait --session org.gnome.Shell` with a timeout.
  - Run the checks only after that.
  - A timeout reports `boot:ready = not ready` (its own status), so it is never confused with a failed check.
  - Remove the "Failed to connect" retry loop added in v1, once the gate is proven.
- **Boot matrix:**
  - `97-boot-test.sh` builds the test copy once, then runs the boots of one build in parallel when free RAM ≥ the sum of their memory plus 2 GiB. Otherwise it runs them one after another.
  - Use KVM when `/dev/kvm` exists, on Linux or in WSL2 with nested virtualization (V6).
  - Record the accelerator and the parallelism in `boot-*.json`.
- **Verification policy:**
  - `internal/verify` gets a policy table: each check is `required` or `hardware-only` (governor, PipeWire quantum, latency).
  - Exit 0 when only hardware-only checks are `not run` in a VM.
  - Exit 22 only when a required check could not run.
  - The report still lists every not-run check with its reason (rule 6).
  - Update `docs/exit-codes.md`.
- **Investigate and fix or document:**
  - V7 (`ding` not loaded);
  - the light installer window and "Unable to lock" notice at the 4096 MiB floor (build 4);
  - the rtcqs swappiness warning under zram. Explain it in the result page and in `docs/legacy-hardware.md`.

**Tests:**
- Floor boots at 2 vCPU pass with no retry loop.
- A planted slow Shell start gives `not ready`, not `failed`.
- The policy table is covered by unit tests.
- Wall time of the 4-boot matrix is compared with build 4 (TCG) in the evidence.

**Exit criteria:**
- Builds 4 and 5 settings rebuilt: 0 failed, 0 `not ready`.
- Exit code 0 in a VM.
- Boot wall time is lower than build 4's, or the reason it is not is recorded.

### U6: Installer and installed-system test

**Closes:** P9 (O9), v1 VER-03 / U14.

**Develop:**
- Confirm V4 on both releases first. If a fully unattended desktop install is not possible:
  - record the exact blocker;
  - choose between a QEMU monitor key script (`sendkey`) and keeping the manual checklist;
  - log the choice. Never report a manual run as automated.
- If V4 holds:
  - The test copy of the ISO gets an `autoinstall.yaml`: a fixed user, the default disk layout, no network needed.
  - `97-boot-test.sh install <fw>` boots the test copy with a blank qcow2 disk, waits for the installer to finish (serial marker plus power-off), then boots the disk alone.
  - It runs the same `boot-check.sh` there as profile `installed`.
- The product ISO never contains the autoinstall file. Check this in `95-verify.sh`.
- `internal/verify` adds `installed:*` checks. The theme, audio and legacy checks must hold on the installed system too (v1 section 15 item 1).

**Tests:**
- Install plus installed boot for BIOS and UEFI on 24.04 and 26.04.
- A planted installer failure is reported as `install = failed` with the installer log attached.

**Exit criteria:**
- `install` is `passed` or `failed` on both releases and both firmwares, never `not run`.
- Otherwise the documented manual checklist is labelled `manual` with a recorded run.

### U7: Disk plan and cleanup

**Closes:** P7 (O7).

**Develop:**
- `internal/preflight` computes the disk need from `analysis.json` (extracted root, live layer, expected squashfs, ISO and test copy), plus a recorded margin. Show it on the build page and in `preflight` output. Replace the fixed 60 GiB threshold (D-007, P0-12) with this number, keeping 60 GiB as the floor for an unanalyzed ISO.
- After `95-verify` passes:
  - delete the squashfs intermediates under `<work>`;
  - after the boot tests, delete the test copy, unless `--keep-work`.
- Record peak disk per stage in the build report.

**Tests:**
- The predicted need is within 10 % of the measured peak on builds of both releases.
- A planted low-disk case fails preflight with the computed number in the message.

**Exit criteria:** peak disk and the prediction are recorded in the evidence, and rule 12 holds.

### U8: Windows 11 + WSL2 end to end, CHECKPOINT before starting

**Closes:** P11 (O11), v1 Phase 13 clean-machine runs, v1 section 15 item 1 (Windows).

**Before starting, stop and ask the owner:**
- to fix E-001: an elevated `Restart-Service WslService`, or a reboot;
- whether nested virtualization may be enabled for WSL2.

This work runs on the owner's PC: through a Remote Control session, or by the owner running the script.

**Develop:**
- `Build-Iso.ps1 -EndToEnd -Project <dir>` runs `preflight`, `new` (if needed), `generate -Confirm`, `check -Simulate`, `build`, `verify` and `diag`. It writes a signed-off evidence folder: host info, WSL version, distro, accelerator, timings, `verify.json`, screenshots.
- Run it on a clean Windows 11 PC for 24.04, and if time allows 26.04.
- Run the desktop app once through the wizard to a written recipe and a started build. Record screenshots.
- Repeat U1's SIGKILL and lock tests through `wsl.exe` (V1, V2).
- Optional: a self-hosted Windows runner job that runs the end-to-end script on demand (`workflow_dispatch`). Only if the owner agrees to host it.

**Exit criteria:**
- A verified ISO built on Windows 11 through WSL2, with evidence.
- The wizard was run on Windows and on a Linux desktop.
- Otherwise, the exact blocker is recorded with the owner's decision.

### U9: Release and self-checking docs

**Closes:** P12 (O12), P13 (O13), v1 Phase 13 release, PKG-04.

**Develop:**
- **`isobuilder-cli report`** generates, from the latest `verify.json` files and evidence folders:
  - the status column of `features.md`;
  - the build tables of `docs/test-report.md`;
  - the phase table of `mainreport.md`.

  A CI job fails when the committed files differ from the generated ones.
- Pin every GitHub Action by full commit SHA, with the tag in a comment. Read each SHA from the action's repository and record it in `docs/decisions.md`.
- Set the AppImage variables of D-018: `APPIMAGETOOL_URL` (a tagged release asset) and `APPIMAGETOOL_SHA256`. Read both from upstream. The owner sets them as repository variables.
- Add `workflow_dispatch` to `release.yml`. It builds every artifact (Windows zip and NSIS installer, Linux `.deb` and AppImage, `SHA256SUMS`, third-party notices from `go.mod` for PKG-04) and creates a **draft** release.
- Run it once; the owner decides whether to publish.
- Install each artifact on a clean Windows 11 and a clean Linux machine and start the app. U8's runs may be reused.
- Final `mainreport.md` v2:
  - regenerate its tables;
  - redraw `schematic-current.pdf` from the code as it now is, with remaining P markers only;
  - mark every O-item as done or replaced.

**Exit criteria:**
- A draft release with all artifacts and checksums exists.
- The docs check is green in CI.
- The v2 definition of done is met, or each unmet line names its blocker.

---

## Definition of done (v2)

1. **No surviving mounts.** No mount survives a crash or SIGKILL of a build, on Linux and in WSL2.
2. **One build per project.** Two builds of one project cannot run at the same time.
3. **Resume reruns only what changed.** A one-script change reruns only the stages that depend on it.
4. **Repeatable packages.** The same project, rebuilt later with the same snapshot, gives the same package manifest.
5. **Wine works offline.** A Wine build works from an imported cache with no network, and every Wine, yabridge and iLok claim rests on a booted-ISO check.
6. **Clean boot tests.** Boot tests use readiness gates and report 0 failed and 0 `not ready` on 24.04 and 26.04, under BIOS and UEFI, at normal and floor memory.
7. **Installer tested.** The installer and the installed system are tested automatically on both releases and firmwares, or a documented blocker makes the check `manual` with a recorded run.
8. **Exit codes.** A VM build with only hardware-only checks not run exits 0. Every not-run check is still listed with its reason.
9. **Windows proven.** A verified ISO was built on a clean Windows 11 PC through WSL2, and the wizard was used there.
10. **Release proven.** A draft release with checksummed artifacts for both hosts exists and was installed on clean machines.
11. **Docs and schematics true.** `features.md`, `docs/test-report.md` and `mainreport.md` are generated and checked in CI. `schematic-current.pdf` matches the code.
12. **Nothing got worse.** Every phase met rule 12, and CI is green on `windows-latest` and `ubuntu-latest`.

## Appendix A: problem → fix → phase

| Problem (mainreport §6) | Fix (§7) | Phase |
|---|---|---|
| P1 engine hash covers every script | O1 per-stage hash with declared dependencies | U2 |
| P2 engine runs as root in the host mount namespace | O2 sandbox runner (namespace per chroot group) | U1 |
| P3 apt packages float | O3 apt snapshot pin (fallback: exact versions) | U4 |
| P4 release quirks hard-coded | O4 release profile in `analysis.json` | U3 |
| P5 checks wait by retries | O5 readiness gates | U5 |
| P6 slow serial boots | O6 parallel boot matrix, KVM when present (WHPX not usable inside WSL2, V6) | U5 |
| P7 disk use about 3x the ISO size | O7 disk plan, cleanup after verify | U7 |
| P8 no build lock | O8 `flock` project lock | U1 |
| P9 installer not tested | O9 autoinstall install test (if V4 holds) | U6 |
| P10 Wine needs the network at build time | O10 offline artifact cache | U4 |
| P11 WSL2 never run | O11 Windows end-to-end script | U8 |
| P12 hand-kept status drifts | O12 `isobuilder-cli report` plus CI check | U0, U9 |
| P13 actions by tag, release never run | O13 SHA pins, draft release via `workflow_dispatch` | U9 |
| P14 exit 22 on every VM build | O14 verification policy | U5 |

## Appendix B: new sources

| ID | Source | Why |
|---|---|---|
| S58 | https://documentation.ubuntu.com/server/how-to/software/snapshot-service | apt snapshot usage (V3) |
| S59 | https://snapshot.ubuntu.com | snapshot service; answered HTTP 200 for `noble` from the build container on 2026-12-14 |
| S60 | https://discourse.ubuntu.com/t/from-installation-to-provisioning-upgrading-the-ubuntu-desktop-installer/42139 | desktop installer autoinstall and provisioning (V4) |
| S61 | https://bugs.launchpad.net/bugs/2049516 | "Desktop installer does not allow a fully non-interactive autoinstall" (V4 risk) |
| S62 | https://github.com/canonical/ubuntu-desktop-provision | desktop installer source (V4) |
| S63 | https://discourse.ubuntu.com/t/autoinstall-yaml-for-ubuntu-26-04/73083 | autoinstall on 26.04 (V4) |

Read each source in the phase that uses it, and record the date read. Search results are not proof (rule 5).
