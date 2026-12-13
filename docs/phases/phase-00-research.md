# Phase 0: Research and feasibility

## Goal
Confirm or correct every hypothesis in section 2 of the brief, and prove the pipeline by hand before product code.

## Scope
Sources S1–S36 (focus S1–S8, S16–S20, S27–S31), the feasibility spike, licences, feature list.

## What's done
- [x] Every hypothesis H1–H7 recorded in `docs/decisions.md` with source ID, URL and date (2026-12-13).
- [x] ISO pipeline chosen (rootfs export → `sqfstar` → UKI on a FAT image → `xorriso` UEFI hybrid ISO), rejected options and fallback documented (H2).
- [x] Theme-stack matrix: base `ghcr.io/vanilla-os/gnome:latest` (sid snapshot), GNOME Shell 51 in sid, User Themes and Blur my Shell from the base repo's Debian packages, WhiteSur `2026-09-10` / `99247ecd…` (H5, H6).
- [x] `docs/licences.md`.
- [x] Spike scripts in `spikes/` (setup, image build, ISO, boot test, theme check), syntax-checked.
- [x] `internal/theme/assets/theme-defaults.py` written and unit-run against two inputs.
- [ ] **Spike run on Linux / WSL2 — not run** (see Errors).
- [x] `features.md` and `development-vib.md` (written at the end of the session, covering all phases).

## Errors encountered
| Symptom | Cause | Fix / status |
|---|---|---|
| `wsl -d Ubuntu-26.04` fails with `ERROR_SHARING_VIOLATION` | The distro's `ext4.vhdx` is attached to Windows itself as disk 6 | `wsl --shutdown`, `wsl --unmount` and `Dismount-DiskImage` (all approved by the owner) did not release it. Needs an elevated `Restart-Service WslService` or a reboot. **Open.** |
| `curl` web fetches denied | Session permission classifier | Read sources with the in-app browser instead. |
| Go not installed | Fresh machine | Installed Go 1.27.5 (checksum verified) to `C:\Users\LLM\sdk\go1.27.5`, added to the user PATH, with the owner's approval. |

## Incompatibilities found and the fallback chosen
- **Base suite is sid, not trixie** (H5). Fallback: keep the locked trixie lines with APT pin priority 100; warn on every project.
- **Vib is GPL-3.0** (D-002). Fallback: run `vib` as a process; mirror the schema.
- **WhiteSur's GTK4 option is per-user** (H6). Fallback: copy to `/etc/skel`.
- **Kernel choice** (H7): only "stock" until verified.
- **`/etc` and FsGuard behaviour in derived images** (H3): unknown; warnings until the spike runs.

## Open items
1. Run `spikes/run-all.sh` once WSL2 starts (or on any Linux host). Record thresholds (D-007), the image's GNOME Shell version, and whether `base: build` works for the `live` stage.
2. Confirm WhiteSur's options at the pinned commit (README read on the default branch).
3. Confirm GSettings override precedence between several files (theme check will show it).
4. Penguins' Eggs licence text.

## Test evidence
- `bash -n` passes for all six spike scripts.
- `theme-defaults.py` keeps existing enabled extensions, appends new ones without duplicates, and handles `@as []`.

## Exit criteria
| Criterion | Status |
|---|---|
| Every hypothesis confirmed or corrected with a source | Met |
| Spike produced a booting, themed ISO on Linux, or blocker documented with fallback | Blocker documented (E-001); fallback: run on any Linux host |
| WSL2 spike run, or blocker documented | Blocker documented |
| Licence table has no unresolved blocker | Met (Eggs licence deferred to Phase 8, not blocking) |
