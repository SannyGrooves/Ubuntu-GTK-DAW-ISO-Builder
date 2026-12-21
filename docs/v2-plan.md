# v2 plan and status

This file tracks the v2 work: one row per fix from `iso-builder-updatev2.md`. Problems P1 to P14 come from `mainreport.md` section 6. P15 was added in U0.

**Starting point:** `main` at `475a35d` (PR #4 merged, 2026-12-14). This is the `v1-baseline` point.

The git tag could not be pushed from the build session: a tag push reported "Everything up-to-date", and no tag reached GitHub. The owner can create the tag on that commit; until then this SHA is the reference.

**Statuses:** `planned`, `in progress`, `done`, `replaced` (with the decision that replaced it).

| Fix | Problem | Phase | Status | PR |
|---|---|---|---|---|
| O2 sandbox runner (one PID and mount namespace per build, D-023) | P2 root in the host mount namespace | U1 | done on Linux; WSL2 in U8 | U1 PR |
| O8 project lock (`flock`, exit 16; no stale locks possible, D-023) | P8 no build lock | U1 | done on Linux; WSL2 in U8 | U1 PR |
| O2 stop the whole namespace on cancel | **P15** (new): on Windows a cancel kills `wsl.exe`, but the engine process inside WSL2 may keep running while chroot-down starts; unverified (`phase-01` open item 4) | U1, checked on Windows in U8 | done on Linux (stage kill before chroot-down); Windows in U8 | U1 PR |
| O1 per-stage hash with declared dependencies (D-029; root-writing stages restart from extract) | P1 every engine change reruns all stages | U2 | done on Linux; WSL2 in U8 | U2 PR |
| O4 release profile (D-030; exit 17 for unknown layouts) | P4 release quirks spread over scripts | U3 | done on Linux | U3 PR |
| O3 apt snapshot pin (D-031; the build uses snapshot.ubuntu.com, the image keeps Ubuntu's sources) | P3 apt packages float | U4 | done on Linux | U4 PR |
| O10 offline artifact cache, Wine booted check (D-031; cache export/import, exit 14 on tamper; iLok not run) | P10 Wine needs the network at build time | U4 (checkpoint) | done on Linux; WSL2 in U8 | U4 PR |
| O5 readiness gates (D-035; `not ready` status, planted slow Shell gives exit 22, not failed) | P5 checks wait by retries | U5 | done on Linux | U5 PR |
| O6 boot scheduler, KVM when present (D-035; 24.04 matrix 2156 s against 2704 s; KVM not run, no /dev/kvm) | P6 slow boots | U5 | done on Linux; KVM and WSL2 in U8 | U5 PR |
| O14 verification policy (D-035; exit 0 in a VM with only hardware-only and manual checks not run) | P14 exit 22 on every VM build | U5 | done on Linux | U5 PR |
| O9 installer and installed-system test | P9 installer not tested | U6 | planned | — |
| O7 disk plan and cleanup (D-042; the unpacked root and new layers are kept for resume) | P7 disk use | U7 | done on Linux for 24.04 (plan +5.4 % of the measured peak); 26.04 and WSL2 not run | audit PR |
| O11 Windows end to end | P11 WSL2 never run | U8 (checkpoint before) | planned | — |
| O12 generated status docs | P12 hand-kept status drifts | U0 (manual fixes, done), U9 | in progress: `isobuilder-cli report` and the CI check done (D-040); `mainreport.md` final refresh after U8 | U0 PR (manual part), audit PR |
| O13 SHA-pinned actions, draft release | P13 | U9 | in progress: actions pinned, appimagetool pinned, notices, draft release by hand (D-041); release not run yet | audit PR |

## Corrections found in U0

- **`mainreport.md` O6 said "KVM (Linux) or WHPX (Windows)".** QEMU runs inside WSL2, where WHPX cannot be used; the option there is nested KVM (V6). Corrected in `mainreport.md`.
- **`phase-01` open item 4 described a build container that no longer exists.** The real open question is P15 above.
- **`phase-00` open items** were updated to the 2026-12-14 state.
