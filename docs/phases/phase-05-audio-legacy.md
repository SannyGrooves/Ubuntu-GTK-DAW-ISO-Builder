# Phase 5: Audio workstation and legacy hardware

## Goal
The low-latency audio profile (section 8) and the legacy-hardware profile (section 9), each file shown at the gate.

## Scope
`internal/audio`, `internal/legacy`, `engine/40-audio.sh`, `engine/45-legacy.sh`, `docs/audio-tuning.md`, `docs/legacy-hardware.md`.

## What's done
- [x] `@audio` rtprio 95 / memlock unlimited; audio-group unit (C1-6); `threadirqs`, `preempt=full` (only with PREEMPT_DYNAMIC), `usbcore.autosuspend=-1` in the boot menu and `/etc/default/grub.d/`.
- [x] Performance governor unit, rtirq defaults, PipeWire JACK, low-latency drop-in (quantum 128, 48 kHz), swappiness 10, rtcqs 0.6.7 CLI (D-008).
- [x] `mitigations=off`: off by default, warned, one-click fix back (rule 11).
- [x] zram via `systemd-zram-generator` (host-memory-limit 4096 MiB, zstd), swappiness 100 when zram is active (D-010), adaptive effects at first login, lean build with protected packages (minimal layer only, D-019); boot-tested at the 4096 MiB floor under BIOS and UEFI (D-020, build 4).

## Errors encountered
| Symptom | Cause | Fix |
|---|---|---|
| Boot check showed quantum 1024 | PipeWire's `vm.overrides` raise min-quantum to 1024 inside a VM | Check reports **not run** with the reason in a VM (D-013). |
| rtcqs launcher pointed at `rtcqs_gui` | the GUI needs FreeSimpleGUI, not shipped | Launcher runs the CLI in a terminal. |

## Incompatibilities found and the fallback chosen
- No inotify sysctl (D-009). Lowlatency kernel not offered on 24.04 (C1-3).

## Open items
- Latency and xrun tests need audio hardware (not run).
- 32-bit UEFI (LEG-07) not attempted.

## Test evidence
Build 3 serial check: kernel command line has the three parameters, limits file present, live user rtprio 95 / memlock unlimited, audio-group unit enabled, swappiness 10, zram 0 (6 GiB VM above the 4096 MiB limit), governor not run (no cpufreq in the VM), rtcqs ran (threaded IRQs OK, mitigations warning as expected).

## Exit criteria
Every option is generated, shown at the gate and checked in a booted ISO, or reported as not run with the reason: met.
