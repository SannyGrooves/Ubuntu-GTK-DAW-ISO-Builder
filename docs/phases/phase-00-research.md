# Phase 0: Research and feasibility (Ubuntu remaster)

Replaces the Vib-era Phase 0 doc (kept in `old-build/docs/phases/phase-00-research.md`). Date: 2026-12-13.

## Goal
Confirm or correct U1–U14, finish the Cubic checks on the real ISO, and prove the whole pipeline by hand before
product code. Then stop at **Checkpoint 1**.

## Scope
Sources S16–S20, S27–S29, S31, S37–S45, S49, S50, S54 as reachable from this session; the 24.04.5.1 ISO end to end;
26.04 from the earlier `isoprobe` evidence and the `resolute` archive indexes; the starting-state carry-over from
`old-build/`.

## What's done
- [x] `old-build/` archived; reusable Go code carried to the root; Vib parts retired (P0-11). 13 Go test packages pass on Go 1.27.5; host-scope and hygiene checks pass.
- [x] Wording decision W-001 as the first entry of `docs/decisions.md`; H1–H5, H7, D-002, D-005, D-006 marked superseded.
- [x] U1–U14: each confirmed, corrected or marked open with source and date (U11 evidence only; its decision waits for Checkpoint 2).
- [x] Cubic section-8 checks for 24.04 on the real ISO: file lists, `install-sources.yaml` form, live-layer duplicates, GNOME Shell version, xorriso reports, boot entries.
- [x] Pipeline decision (P0-02) with rejected options and fallback.
- [x] Theme-stack matrix (below).
- [x] `docs/licences.md` updated: Vib/Podman/Docker/Vanilla retired; Ubuntu, icons, cursors, rtcqs, yabridge, WineHQ/Wine, Penguins' Eggs added. No blocker.
- [x] Spike on Linux: analyze + extract 24.04 → WhiteSur, icons, cursors, User Themes, Blur my Shell and `pipewire-jack` in the chroot → rebuild layers and ISO → headless boot under SeaBIOS and OVMF → theme defaults read in the live session.
- [x] Commands, timings, peak disk recorded (`docs/test-report.md`).
- [x] `features.md` with the new IDs; `development.md` with the end-to-end pipeline and one heading per feature group.
- [ ] Spike inside WSL2 — **not run** (E-001).
- [ ] Spike on 26.04.1 — **not run** (time; dict form of `install-sources.yaml` not handled yet).
- [ ] `docs/cubic-analysis.md` — not in `build-old.zip`; still to copy from `daw-iso/docs/`.

## Theme-stack matrix

| | 24.04.5.1 (tier 1) | 26.04.1 (tier 2) |
|---|---|---|
| GNOME Shell | 46.0 (spike) | 50.1 (Appendix B) |
| User Themes | `gnome-shell-extensions` 46.1-2 (installs 13 extensions, none enabled) | `gnome-shell-extension-user-theme` 50.0-1 |
| Blur my Shell | v78 release zip (Shell 46–51), enabled; works in the booted live session (run 3) | v78, installed but disabled (SC4) |
| Dock | Ubuntu Dock 90ubuntu3, schema `org.gnome.shell.extensions.dash-to-dock` | inside `gnome-shell-ubuntu-extensions` 50.26.04.7ubuntu |
| WhiteSur GTK | tag `2026-09-10` / `99247ecd…` | same |
| WhiteSur Shell theme | native `46-0`, enabled, loads in the live session | installer would map 50 → `48-0`: off (SC3) |
| WhiteSur icons / cursors | `2026-09-10` / `73d8040d…`; cursors commit `e190baf6…` | same |
| Options confirmed at the pin | `-c light/dark`, `-o normal/solid`, `-t <accent>`, `-a`, `-s`, `-N`, `-l` (non-root only), `--round`, `--darker`, `-HD`, `--shell -i/-p/-h`, `--silent-mode` | same pin |
| Options never exposed | `-m` (named after another vendor's OS release), Activities icon values naming another OS or distro (only `simple`, `gnome`) | same |

## Errors encountered

| Symptom | Cause | Fix |
|---|---|---|
| WhiteSur `install.sh` exits 2 with no message in the chroot | `getent passwd ""` fails under `set -eo pipefail` when `USER` is unset (`env -i`) | Pass `USER=root LOGNAME=root` |
| "Do not run '--libadwaita' option with sudo!" | `-l` refuses root by design | Run `-l` as `nobody` with a throwaway `HOME`, copy to `/etc/skel` |
| Booted check: `/etc/skel/.config/gtk-4.0/gtk.css` missing | The installer's libadwaita files are absolute symlinks into the build user's home | Relink to the sibling file; check both files resolve |
| Booted check: Blur my Shell "Failed to open …/schemas/gschemas.compiled" | The release zip ships only the schema XML; the extension reads its own `schemas/` first | `glib-compile-schemas` in the extension directory too |
| Live session: "Oh no! Something has gone wrong" / llvmpipe segfault | QEMU `-cpu max` under software emulation; the **stock ISO crashes the same way** (control boot) | Boot test uses an x86-64-v2 CPU model; run 3 session starts cleanly |
| Boot test reported "passed" while the session had crashed (run 1) | The marker only proved systemd reached `graphical.target` | Marker unit now copies the Shell journal; `40-theme-check.sh` fails on crashes and extension errors; screenshots are kept |
| `xorriso -extract` skipped symlinks (`/ubuntu`, `/dists/stable`, `/dists/unstable`) | Extract list used `-type f` only | List files and links; create directories first |
| `dl.winehq.org`, `ubuntu.com` refused | Session network allowlist (E-003) | U11, U13 left on the brief's evidence |
| GitHub API refused third-party repos | Session scope | `git ls-remote` and shallow clones at pinned refs |

## Incompatibilities found and the fallback chosen

- **Language layers shadow our changes after install** (U1) → single merged source without language layers. Fallback: rebuild each language layer.
- **Live layer shadows dpkg status and compiled schemas** (U6) → live-layer step.
- **Kernel not in the merged root; installer installs it from the ISO pool** (U4) → kernel choices must change the pool or the installer's kernel setting, not just the chroot.
- **Ubuntu Dock and Dash to Dock share a schema id** (U5) → SC2 confirmed.
- **Desktop-specific overrides** (`:ubuntu`) → our override writes both sections.
- **Build dependencies upgrade image packages** (P0-08) → owner decision.
- **No `audio` group for live or installed users** (U7) → debconf default + first-boot unit, Phase 5.
- **Software rendering in QEMU with `-cpu max` crashes GNOME Shell** → x86-64-v2 CPU model for boot tests.

## Open items
Status on 2026-12-14 (after v1 phases 1 to 13; the v2 plan is in `docs/v2-plan.md`):
1. Checkpoint 1 questions (below): **closed**, defaults applied (`docs/decisions.md`, "Checkpoint 1 outcome").
2. 26.04.1: **closed** by the product build (build 5): dict-form `install-sources.yaml` kept and booted. The `enhanced-secureboot` layers were carried through unchanged; their own behaviour is not tested (v2 U3 records them in the release profile).
3. WSL2 run once E-001 is fixed; KVM timings: **open** (v2 U8).
4. Installer run and installed-system checks (U14): **open** (v2 U6).
5. `docs/cubic-analysis.md` copy: **closed** (the file is in `docs/`).
6. U3 alternatives: `unshare` is taken up as the v2 sandbox runner (U1); rootless Podman not pursued. U9 constrained boots: **closed** (build 4, 4096 MiB, both firmwares). U13 notice text: **open** (`ubuntu.com` blocked from the build container).

## Test evidence
`docs/test-report.md`; screenshots and `isoprobe` summaries in `docs/evidence/`.

## Exit criteria

| Criterion | Status |
|---|---|
| Every hypothesis except U11 confirmed or corrected with a source | Met for U1, U2, U4, U5, U6, U10 (confirmed/corrected), U7, U8 (observed/corrected). **Open:** U3 (alternatives untested), U9 (constrained runs), U12, U13, U14 — each with the reason |
| Spike produced a booting, themed ISO on Linux (both firmwares), or blocker documented | **Met** for 24.04 (live session; installed system not run) |
| WSL2 run done, or blocker documented | Blocker documented (E-001) |
| Licence table has no unresolved blocker | Met |

## Checkpoint 1: questions for the owner

1. **Language packs (U1).** Drop the per-language layers (simple; offline installs in other languages get no language packs) or rebuild them (more work, keeps offline languages)? Recommendation: drop for now.
2. **Build dependencies (P0-08).** Build the theme outside the image (recommended), accept the upgrades, or pin a snapshot?
3. **Lowlatency kernel on 24.04 (SC9 correction).** Offer `linux-lowlatency-hwe-24.04` on 24.04 after a booted-ISO check, like 26.04?
4. **`gnome-theme-switcher`.** WhiteSur's installer adds this app. Keep or remove?
5. **`noble-backports`.** The stock `ubuntu.sources` enables it; the locked list does not. Keep or drop?
6. **Audio group (U7).** First-boot unit adding admin users to `audio`, or limits for `@users` as well?
7. **E-001.** Restarting `WslService` (elevated) or a reboot is needed for the WSL2 run; your call.
