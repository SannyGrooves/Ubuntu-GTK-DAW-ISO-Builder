# v2 U0: Baseline, cleanup and plan check

## Goal
This phase records a fresh baseline from current `main`. It brings the remaining stale docs up to date and writes the v2 plan before any engine change.

## Scope
- `docs/v2-plan.md`;
- `docs/evidence/v2/u0/`;
- `mainreport.md` (O6 wording);
- the phase-00 and phase-01 open items.

## What's done
- [x] Baseline point: `main` at `475a35d` (PR #4 merged). The `v1-baseline` tag could not be pushed from this session, so the SHA is recorded in the plan instead.
- [x] 24.04.5.1 baseline build with the build 3 settings (defaults, `qjackctl`, one shell step, Wine off, not lean), with BIOS and UEFI boots.
- [x] Stale text fixed:
  - `phase-00` open items, with their status on 2026-12-14;
  - `phase-01` open item 4. The Vib-era build-container note is replaced by the real open question, P15.
  - `mainreport.md` O6: KVM inside WSL2, not WHPX (V6).
- [x] `docs/v2-plan.md`: one row per fix, with phase and status.

## Errors encountered
| Symptom | Cause | Fix |
|---|---|---|
| `git push origin v1-baseline` printed "Everything up-to-date", but the tag is not on GitHub | tag pushes do not get through from this session; creating the ref through the API is refused by the proxy | SHA recorded in `docs/v2-plan.md`; the owner can create the tag |
| `verify-source` took 2 min 49 s (build 5: 7 s) | the 6 GB ISO was not in the page cache after the disk cleanup | none needed; this is a cold-cache read, recorded for the timings |

## Incompatibilities found and the fallback chosen
- **P15 (new risk, unverified):** on Windows, a cancel kills `wsl.exe`. The engine process inside WSL2 may keep running while `internal/build` starts chroot-down. This is planned for U1 (stop the whole PID namespace) and will be checked on Windows in U8.

## Open items
None for U0. Everything else is in `docs/v2-plan.md`.

## Test evidence
`docs/evidence/v2/u0/` contains:
- `verify.json`: **62 passed, 0 failed, 7 not run**;
- the serial logs and boot JSONs;
- `build-stages.txt`;
- `peak-disk.txt`;
- `bios-live.png` and `uefi-live.png`.

| Item | Build 3 (2026-12-13) | U0 baseline (2026-12-14) |
|---|---|---|
| ISO size | 6,212,712,448 B | 6,212,745,216 B |
| ISO SHA-256 | `7f54922175a84d9cf926244fd04f7993298376ac66b230825abe6c74c88db1d6` | `02748b3a48806847666302b57b2533d1fcc0eca68c21503b92afb0f1b0a8bf26` |
| Checks | 60 passed, 0 failed, 7 not run | 62 passed, 0 failed, 7 not run (2 new zram checks, added with the floor boots in D-020) |
| Extract | 89 s | 59 s |
| Squash | 203 s | 165 s |
| ISO + structure verify | 47 s | 40 s |
| Boot BIOS / UEFI (TCG, 6144 MiB, 4 vCPU) | 601 s / 670 s | 511 s / 511 s |
| Peak disk used by the build | not recorded | 29,070 MiB (about 28.4 GiB) above the starting point |

The ISO differs from build 3 by 32 KiB and in hash, on the same settings. This is expected while apt packages float (P3): the packages installed from `noble-updates` were the newest on each day. v2 U4 (apt snapshot pin) is meant to make two builds of one project give the same package set.

## Exit criteria
| Criterion | Status |
|---|---|
| Baseline build has 0 failed checks | **Met** (62 passed, 0 failed, 7 not run; exit 22 because of the hardware-only checks, P14) |
| Plan table exists | **Met** (`docs/v2-plan.md`) |
| Stop and report to the owner | Done with the U0 PR |
