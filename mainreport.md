# Main report: state of `main` against `optimized-prompt.md`

**Date:** 2026-12-14. **Branch:** `main` at `c819d29`, after PRs #1, #3 and #2 were merged.

**Method:** I read every phase and the definition of done in `optimized-prompt.md` (sections 14 and 15), then compared them with:
- the code (`internal/`, `engine/`, `cmd/`, `frontend/`);
- the phase docs (`docs/phases/`);
- `features.md`, `docs/decisions.md` and `docs/test-report.md`;
- the evidence from five real builds (`docs/evidence/`).

**Rule for this report:** nothing is called working unless a booted ISO or a test shows it.

**Schematics:**
- Current program tree: [`docs/schematics/schematic-current.pdf`](docs/schematics/schematic-current.pdf) (PNG next to it).
- Corrected, optimized tree: [`docs/schematics/schematic-optimized.pdf`](docs/schematics/schematic-optimized.pdf).
- Graphviz sources: `current.dot` and `optimized.dot`.

---

## 1. Summary

- **All 14 phases (0 to 13) are built and on `main`.**
- **Two hosts:** CI passes on `windows-latest` and `ubuntu-latest`. That covers unit tests, vet, shellcheck, host-scope, hygiene, the wizard UI test and app builds.
- **Ubuntu 24.04.5.1:** a real ISO was built, booted under BIOS and UEFI, and verified. That includes a lean build and boots at the 4096 MiB legacy floor.
  - Build 3: 60 passed, 0 failed, 7 not run.
  - Build 4: 112 passed, 0 failed, 13 not run.
- **Ubuntu 26.04.1:** a real ISO was built, booted under BIOS and UEFI, and verified. Build 5: 60 passed, 0 failed, 7 not run.

**Not finished.** These items are blocked by the environment or need real hardware, not by a code failure:

| # | Open item | Why |
|---|---|---|
| 1 | Windows 11 + WSL2 end to end | never run on a real Windows machine (E-001: the WSL disk was locked on the owner's PC) |
| 2 | Wine, yabridge, iLok in a booted ISO | `dl.winehq.org` is blocked from the build container (D-014); code is done, not booted |
| 3 | Installer run and installed-system boot | not automated (U14); manual checklist in `docs/manual-install-test.md` |
| 4 | PipeWire quantum 128, CPU governor, latency/xruns | need real audio hardware; a VM cannot show them (D-013) |
| 5 | Release artifacts | `release.yml` never ran (no tag); AppImage needs two repo variables (D-018) |
| 6 | Live GitHub search | tested with HTTP fixtures only |

**Definition of done (section 15): 4 of 6 met.**

| Criterion | Status |
|---|---|
| Clean Windows 11 and clean Linux machine: wizard to a bootable, themed, verified ISO | **Partly.** Linux: met with the CLI (same workflow code as the wizard). Windows: **not run**. The wizard was tested against a fake engine only. |
| Audio on: real-time configuration visible. Legacy on: boots in a constrained QEMU machine under both firmwares | **Met** (builds 3 to 5: rtcqs, limits, parameters, group; build 4: 4096 MiB / 2 vCPU, BIOS and UEFI, zram on, effects reduced) |
| `build-recipe.yml` only after the gate, matching the wizard | **Met** (token or `--confirm`; golden tests) |
| Every Wine, yabridge, iLok claim rests on a booted-ISO check | **Not met**: the docs make no "working" claim; they say "not booted" |
| Every phase has its doc with real errors and fallbacks | **Met** (`docs/phases/phase-00` to `phase-13`) |
| CI on both hosts, host-scope check passes | **Met** |

---

## 2. Phase by phase

| Phase | Built | Exit criteria | What is left |
|---|---|---|---|
| 0 Research and feasibility | yes | met for 24.04 on Linux | WSL2 spike (E-001); U3 alternatives, U12 Penguins' Eggs, U13 notice text not confirmed |
| 1 Foundations (host adapters, preflight, harness, CI) | yes | met; CI green on both hosts | WSL2 adapter only tested with a scripted `wsl.exe`; GUI never opened on a desktop |
| 2 Remaster engine | yes | **met for 24.04 and 26.04** (both firmwares boot) | — |
| 3 Recipe, project, gate | yes | met | custom signed sources from page 2 are not written into the image yet |
| 4 Theme stack | yes | met on a booted live session (24.04, 26.04) | login-screen theming off (THM-14); Blur my Shell kept off on 26.04 |
| 5 Audio and legacy | yes | met (or "not run" with reason) | latency tests need hardware; 32-bit UEFI (LEG-07) and fallback boot entries (LEG-02) not done |
| 6 Wine, yabridge, iLok | yes | met on 24.04 (v2 U4 and iLok/yabridge builds: `wine --version`, a sample `.exe`, `yabridgectl status`, iLok prefix on Wine 9.4) | iLok License Manager launch not run (PACE installer not bundled, SC7) |
| 7 Package data and search | yes | met (offline, signature checked, p95 latency budget) | — |
| 8 GitHub apps and bundles | yes | met with fixtures | live search not exercised |
| 9 Compatibility checker | yes | met; `check --simulate` ran on the real 24.04 ISO | — |
| 10 Wizard UI | yes | met against the fake engine (15 of 15 steps) | not opened as a desktop app on Windows or Linux |
| 11 Full build and verification | yes | met on Linux for 24.04 and 26.04 | Wine build; WSL2 |
| 12 Hardening | yes | met (fault-injection tests, exit codes) | full disk and killed step simulated, not done on a real disk |
| 13 Packaging and release | yes (scripts) | **not met** | actions, appimagetool pinned and third-party notices added (D-041); release never run; clean-machine runs not done |

---

## 3. Errors found and fixed

Every row was a real failure, found by a test or a real build. Each is fixed on `main`.

| Where | Symptom | Cause | Fix |
|---|---|---|---|
| Phase 1 | preflight said tools were "missing" | WSL distro never started (E-001) | `PF-REACH` check first, others skipped |
| Phase 1 | exit code 4294967295 | Windows exit codes are unsigned | converted to int32 |
| Phase 1 | file failed gofmt | PowerShell wrote a UTF-8 BOM | BOM removed; hygiene check fails on BOMs |
| Phase 2 | `missing input key: os.id` | YAML tags only | JSON tags added |
| Phase 2 | manifest `NoneType` error | Go writes empty lists as `null` | `(x or [])` |
| Phase 4 | theme stage failed at once | WhiteSur `--silent-mode` needs root | run as `nobody` without it (D-011) |
| Phase 4 | WhiteSur exited 1, no output | no `TERM` | `TERM=xterm`, stdin `/dev/null`, timeout |
| Phase 5 | quantum 1024 in the boot check | PipeWire's VM override | reported **not run** in a VM (D-013) |
| Phase 5 | rtcqs launcher broken | GUI dependency not shipped | CLI in a terminal |
| Phase 7 | search p95 118 ms | full result built per hit | integer scoring, top-N only |
| Phase 8 | token leaked into an error | server echoed headers | `github.Redact` on every error body |
| Phase 10 | "nullnull", lost errors, closed sections | UI bugs | fixed, covered by the UI test |
| Phase 11 | resume re-ran chroot stages | wrong skip condition | fixed |
| Phase 9 | `check --simulate` failed on a real ISO | analyze stage missing | added |
| Phase 5 | lean option did nothing | not implemented in extract | minimal layer only (D-019) |
| Phase 11 | first UEFI floor boot failed `one-dock` | check ran before GNOME Shell answered (2 vCPU) | retry while "Failed to connect" |
| 26.04 | empty Shell version and kernel config | 26.04 layout: kernel in `minimal`, diff-style manifests | both read (D-021) |
| 26.04 | `apt-get update` failed in the chroot | root ships `file:///cdrom` source | parked during the build, restored after (D-022) |
| CI | workflow test failed on 2026-12-14 only | test version equalled today's date | version made date-independent |

---

## 4. Incompatibilities and the fallback chosen

- **WSL2 on the owner's PC (E-001).** The WSL disk was attached to Windows. Everything Linux-side ran in a cloud Linux container instead. The Windows path is compiled and unit-tested, not run.
- **WineHQ blocked (D-014).** Wine is off in every test build. The code and generated files are covered by unit tests only.
- **GNOME Shell 50 on 26.04 has no WhiteSur Shell theme (SC3).** The Shell keeps Ubuntu's theme. GTK, icons and cursors are WhiteSur. This is reported as finding `CMP-THM-SHELL-NATIVE`.
- **PipeWire in a VM** forces quantum 1024. The quantum check is reported not run in a VM.
- **No KVM in the build container.** QEMU runs in software (TCG): about 10 to 13 minutes per boot.
- **Language layers** are dropped with the single install source (U1).

---

## 5. Things seen in booted ISOs that are not explained yet

These are recorded, not judged:

- The desktop-icons extension (`ding`) is in `enabled-extensions` but is not loaded in the live session. This happens on 24.04 and 26.04.
- At the 4096 MiB floor on 24.04, the installer window was light and showed an "Unable to lock" notice. At 6 GiB it was dark.
- rtcqs warns that swappiness 100 is high when zram is on. This is expected (D-010), but users will see it.

**Docs that were out of date on `main`** (fixed in this change):
- `phasereport.md` still ended at Checkpoint 1.
- `phase-01` said CI had never run.
- `phase-09` said `check --simulate` had not run on a real ISO.
- `features.md` ISO-08 said the dict form was unit-tested only.

---

## 6. Schematic analysis: problems

The numbers match the red markers in `schematic-current.pdf`.

| # | Where | Problem | Effect |
|---|---|---|---|
| P1 | `internal/build` checkpoint hash | One hash covers **every** engine file, so any script change reruns all stages | A one-line fix in `20-chroot-up.sh` re-extracted the whole 26.04 ISO (build 5) |
| P2 | linuxnative / wsl2 | The engine runs as root in the host's mount namespace | If the engine is killed hard, bind mounts can stay. Cleanup relies on `59-chroot-down` |
| P3 | `20-chroot-up` | apt installs whatever is current in `-updates` | Two builds of the same project can differ; rule 4 (pinned inputs) covers fetched files, not apt |
| P4 | `00-analyze`, `10-extract`, `20-chroot-up` | Release differences are spread over scripts as `if` branches | Each new release breaks somewhere new (D-021 and D-022 were found only by a full build) |
| P5 | `boot-check.sh` | Checks wait with fixed retries, not on readiness | The UEFI floor failure; slow machines can still race |
| P6 | `97-boot-test` | Boots run one after another, each ~12 min on TCG | A full build with floor boots takes about 50 minutes of boot testing |
| P7 | engine disk use | Extracted root, squashfs files, ISO and the boot-test copy coexist | Needs about 3x the ISO size plus the root; preflight uses a fixed 60 GiB |
| P8 | `internal/build` | No lock on a project's work dir | Two builds of one project (app and CLI) can corrupt each other |
| P9 | `97-boot-test` | The installer and the installed system are not tested | The most important user path (install to disk) has no automated check |
| P10 | `50-wine` | Wine needs `dl.winehq.org` live during the build | No network, no Wine; it could not be tested here at all |
| P11 | `internal/host/wsl2` | Never run on a real Windows host | The Windows half of "two hosts" is unproven |
| P12 | `docs/`, `features.md`, `phasereport.md` | Status is kept by hand | It drifted (section 5) |
| P13 | `.github/workflows` | Actions pinned by tag; release workflow never run | Supply-chain risk; the first release may fail |
| P14 | `internal/verify` exit codes | Every VM build ends with exit 22 (hardware-only checks cannot run) | Automation cannot tell "fine in a VM" from "a required check could not run" |

---

## 7. Corrected, optimized design (proposal)

The changes below are drawn in green in `schematic-optimized.pdf`. **None of them is implemented yet.** They are the recommended next work, in order of value for a rock-solid builder.

| # | Fixes | Change | How to check it |
|---|---|---|---|
| O2 | P2 | **Sandbox runner** `engine/run-sandboxed.sh`: run every stage under `unshare --mount --pid --fork` with private mount propagation. All binds disappear when the process dies, even on SIGKILL. `59-chroot-down` stays as the normal path. | kill -9 in each stage, then assert `/proc/mounts` is clean |
| O1 | P1 | **Per-stage hash**: each stage hashes its own script, the libs it sources, the `build.json` keys it reads and the previous stage's output digest | change `70-boot.sh` only; resume must restart at `boot` |
| O8 | P8 | **Project lock**: `flock` on `<work>/.lock` with PID and start time; stale locks are detected | start two builds; the second exits with a clear message |
| O4 | P4 | **Release profile** in `analysis.json` (`layout`: layer names, kernel layer, manifest format, install-sources form, apt sources to park). Scripts read it instead of branching. One fixture per release. | fixtures for 24.04.5.1 and 26.04.1 in `testdata/` |
| O3 | P3 | **apt snapshot pin**: the project stores a time. apt uses `snapshot.ubuntu.com` (apt 2.7+ `--snapshot`). The manifest records it. | rebuild the same project twice; package lists are identical. `snapshot.ubuntu.com` answered 200 from this container on 2026-12-14 |
| O5 | P5 | **Readiness gates** in `boot-check.sh`: wait for `graphical.target` and `gdbus wait --session org.gnome.Shell`, then check. A timeout reports "not ready", not "failed". | floor boots at 2 vCPU pass without retries |
| O6 | P6 | **Boot matrix**: run BIOS and UEFI in parallel when free RAM allows; use KVM first, on Linux or inside WSL2 with nested virtualization (WHPX is a Windows-side accelerator and cannot be used by QEMU running inside WSL2; corrected 2026-12-14, `iso-builder-updatev2.md` V6) | wall time of 4 boots is about 2 boots |
| O7 | P7 | **Disk plan**: preflight computes the need from `analysis.json` sizes; squashfs intermediates are deleted once the ISO is verified | preflight number matches the measured peak |
| O9 | P9 | **Installer test**: the test copy gets an `autoinstall.yaml`; QEMU installs to a qcow2 disk, then boots it and runs the same checks as "installed" | `install` check becomes passed or failed, no longer not run |
| O10 | P10 | **Offline artifact cache**: `15-fetch` also fetches Wine and yabridge `.deb`s by sha256. Cache can be exported and imported; `50-wine` installs only from it. | Wine build with the network off |
| O11 | P11 | **WSL2 end to end**: `Build-Iso.ps1 -EndToEnd` runs the CLI from preflight to verify and writes evidence; optional self-hosted Windows runner | evidence file committed from a real Windows 11 PC |
| O12 | P12 | **`isobuilder-cli report`**: generates the status columns of `features.md` and the test-report tables from `verify.json` | CI fails if the generated tables differ |
| O13 | P13 | Pin every action by commit SHA; add `workflow_dispatch` to `release.yml` that makes a draft release | a draft release with all artifacts and `SHA256SUMS` |
| O14 | P14 | **Verification policy**: mark checks as *required* or *hardware-only*. Hardware-only "not run" in a VM still shows in the report but gives exit 0; a required "not run" stays exit 22 | VM build exits 0 with the same not-run list |

**Suggested order:** O2, O1, O8 (safety and speed of every build), then O5, O9 (trust in the result), then O4, O3, O10 (repeatable builds), then O11 to O14.

---

## 8. Builds on record

| Build | Source | Options | ISO | Verification |
|---|---|---|---|---|
| 3 | 24.04.5.1 | defaults, qjackctl, Wine off | 6,212,712,448 B | 60 passed, 0 failed, 7 not run |
| 4 | 24.04.5.1 | lean + floor boots | 5,709,985,792 B | 112 passed, 0 failed, 13 not run |
| 5 | 26.04.1 | defaults, qjackctl, Wine off | 6,390,632,448 B | 60 passed, 0 failed, 7 not run |

SHA-256 values, timings and evidence are in `docs/test-report.md` and `docs/evidence/`.
