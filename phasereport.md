# Phase report

A running handoff log, one section per finished phase, so work can resume from here if a session ends.
Full detail lives in `docs/phases/phase-NN-*.md`, `docs/decisions.md` and `docs/test-report.md`.
The earlier Vib-based log is in `old-build/phasereport.md`.

---

## Rebuild from old-build + Phase 0 (Ubuntu remaster) — 2026-12-13, stopped at Checkpoint 1

**What is built**
- `old-build/`: the earlier Vib-based project, archived unchanged (no `.git`, binaries or `work/`).
- Repository root: the Go module from `old-build/` carried over (host adapters, preflight, logging, exit codes,
  validation, CLI, Wails shell, CI checks). Retired: `internal/runner` and the Vib and container-engine preflight checks.
- `spikes/`: a new Phase 0 spike for the Ubuntu remaster pipeline that ran end to end on
  `ubuntu-24.04.5.1-desktop-amd64.iso`: verify → extract (no loop mounts) → theme stack in a plain chroot →
  live-layer fix-up → zstd squashfs → one install source → xorriso replay → headless QEMU boot (SeaBIOS and OVMF)
  → theme check.
- Docs: `docs/decisions.md` (W-001, U1–U14, SC notes, P0-01…P0-12, E-003), `docs/licences.md`, `features.md`
  (new IDs), `development.md` (replaces `development-vib.md`), `docs/phases/phase-00-research.md`,
  `docs/test-report.md`, `docs/rebuild-task.md`, evidence in `docs/evidence/`.

**Errors (found by the booted checks, fixed in the spike)**
- WhiteSur's libadwaita files were symlinks to the build user's home → dangling in `/etc/skel`. Relinked.
- Blur my Shell's release zip has no compiled schema in its own `schemas/` directory → the extension failed to
  enable. Now compiled there.
- WhiteSur's installer aborts in a clean chroot without `USER`; its `-l` refuses root. Both handled.

**Incompatible / corrected**
- Language layers shadow dpkg status and compiled schemas after install (U1) → dropped with the single source.
- The kernel is not in the merged root; the installer installs it from the ISO pool (U4).
- Ubuntu's default extensions come from `modes/ubuntu.json` (U5); its GSettings defaults use `:ubuntu` sections.
- Neither the live user nor the installed user is in `audio` by default (U7).
- `linux-lowlatency-hwe-24.04` exists on noble (SC9 correction).
- Installing build deps upgrades image packages (P0-08, owner decision).
- Under QEMU software emulation GNOME Shell crashes in llvmpipe — the stock ISO too (control boot).

**What needs to be done (after the owner replies to Checkpoint 1)**
- Answer the Checkpoint 1 questions in `docs/phases/phase-00-research.md`.
- Copy `daw-iso/docs/cubic-analysis.md` into `docs/`.
- Run the spike on 26.04.1 and inside WSL2 once E-001 is fixed; boot with KVM for real timings.
- Then Phase 1.
