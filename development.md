# Development guide

How ISO Builder is built, for the people who maintain it. Replaces `development-vib.md` (kept in `old-build/`).
Facts carry their source ID from `optimized-prompt.md` section 1; URLs and dates are in `docs/decisions.md`.
Last updated: 2026-12-13, end of Phase 0. Sections for later phases are headings with the known constraints only;
each phase fills its own sections.

## How the remaster pipeline works end to end

Proven by the Phase 0 spike on Ubuntu 24.04.5.1 (`spikes/`, results in `docs/test-report.md`).
Based on the Cubic behaviour summarised in `docs/cubic-analysis.md`, S39 and S40, re-checked on the real ISO.

1. **Verify the source ISO** (S38). Size, SHA-256 against `SHA256SUMS`, and `gpgv` on `SHA256SUMS.gpg` with
   `ubuntu-archive-keyring.gpg` (P0-01). Refuse anything that does not match.
2. **Analyze** with `xorriso -indev` (S27): `-report_el_torito as_mkisofs` gives every option needed to rebuild the
   boot setup; `.disk/info`, `casper/install-sources.yaml` (list on 24.04, version-2 dict on 26.04), the layer list,
   and from the extracted root the release, suite and GNOME Shell version.
3. **Extract without loop mounts.** `xorriso -osirrox on -extract` for every file and symlink except the squashfs
   layers; `unsquashfs` for `minimal`, `minimal.standard` and `minimal.standard.live` (S28).
4. **Merge** `minimal.standard` into `minimal` (overlay whiteouts are character devices 0:0; opaque directories carry
   `trusted.overlay.opaque=y`). The live layer stays separate. The per-language layers are not extracted (U1).
5. **Chroot up**: binds for `/dev`, `/dev/pts`, `/proc`, `/sys`, a tmpfs `/run`, a temporary `resolv.conf`, and a
   `policy-rc.d` that returns 101. A `trap` always runs chroot-down; cleanup never deletes through a bind.
   Plain `chroot`, no `systemd-nspawn`, so it works in WSL2 without systemd.
6. **Customize** in the chroot: theme stack (section 7), audio, legacy, Wine, apps. Scripts inside the chroot use
   POSIX tool options only (SC12). Notes from the spike: WhiteSur's installer needs `USER`/`LOGNAME`; its `-l`
   option refuses root; installing build dependencies may upgrade image packages (P0-08).
7. **Chroot down.**
8. **Live layer** (U6): the live layer carries its own `gschemas.compiled` and dpkg status. Recompile the schemas
   from the union of root + live schemas into the live layer; merge the dpkg status (customized root plus the
   live-only stanzas).
9. **Manifests and sizes**: `dpkg-query -W` manifests for the merged and live layers; `.size` files in bytes.
10. **Squash** with zstd (`-xattrs`); `minimal.standard.squashfs` becomes a symlink to the merged `minimal.squashfs`;
    the language layers are dropped (U1, SC10).
11. **install-sources.yaml**: one source, same form as the source ISO; no `preinstalled_langs`; new size.
    26.04: keep `kernel` and `version`, drop `variations` and the `enhanced-secureboot` layers (SC10).
12. **Checksums**: regenerate `casper/SHA256SUMS` (24.04), drop `casper/SHA256SUMS.gpg`, regenerate `md5sum.txt`.
13. **Boot configuration**: kernel parameters in `grub.cfg` and `loopback.cfg` (both have a normal and a
    safe-graphics entry). The installed system gets its parameters from `/etc/default/grub.d/*.cfg` in the root.
14. **Build the ISO**: `xorriso -as mkisofs -r -iso-level 3 <replayed report options> -o out.iso tree/`. The
    report's `--interval:local_fs` options read the MBR template and the EFI partition from the source ISO, so it
    must stay readable during this step.
15. **Verify**: SHA-256, structure, headless QEMU boot under SeaBIOS and OVMF, theme/audio/legacy/Wine checks;
    every check is `passed`, `failed` or `not run` with the reason.

Things the pipeline must not assume:
- The kernel is **not** in the merged root. The installer installs the kernel named in the live layer's
  `/etc/subiquity/kernel-meta-package` from the ISO's own pool (U4).
- Ubuntu's default extensions are in `/usr/share/gnome-shell/modes/ubuntu.json`, not in GSettings (U5).
- Ubuntu's GSettings defaults sit in `[schema:ubuntu]` sections; set ours in both a plain and a `:ubuntu` section.

## Feature sections

One heading per feature ID from `features.md`. Phase 0 notes are filled in where the spike learned something.

### FND-01 … FND-08
Carried over from `old-build/` (see `old-build/development-vib.md` §5 for the host layer). FND-08 (engine harness)
uses the progress line format `STAGE|STATUS|message` already used by `spikes/`.

### HOST-01 … HOST-09
`internal/host` contract unchanged. Preflight (HOST-05) dropped the Vib and container-engine checks (P0-11); Phase 1
adds the sudo/sandbox check (U3) and replaces the provisional thresholds with measured ones (P0-12).
D-026 added HOST-10 … HOST-13: the `linuxnative` adapter has a WSL2 mode (`internal/host/linuxnative/wsl.go`), and
preflight gained `PF-ROOT`, `PF-THEME-TOOLS`, `PF-ENGINE-TOOLS`, `PF-WSL`, `PF-WSLG`, `PF-WSL-INTEROP`, `PF-WSLCONFIG`.

### PLN-01 … PLN-07
Phase 3. Own schema, not Vib's. Theme step ids: `whitesur-theme`, `whitesur-icons`, `whitesur-cursors`,
`gnome-user-themes`, `ubuntu-dock-tuning`, `blur-my-shell`, `theme-defaults`, `theme-skel`, `theme-licences`.

### ISO-01 … ISO-12
Phase 2. Spike equivalents: `05-verify-iso.sh` (ISO-01), `10-analyze-extract.sh` + `analyze.py` (ISO-02, ISO-03),
`merge_layer.py` (ISO-03), `20-customize.sh` (ISO-04), `live_layer.py` and `25-rebuild-iso.sh` (ISO-05 … ISO-10).
Open for Phase 2: the 26.04 dict rewrite; decide between dropping or rebuilding the language layers (U1);
WSL2 run (E-001).

### THM-01 … THM-17
Phase 4. Spike: `pins.env`, `15-fetch-pinned.sh`, `chroot-theme.sh`. The generator always passes a neutral
Activities icon (`--shell -i simple`), never the installer default (U10). The libadwaita step runs as an
unprivileged user. `enabled-extensions` = `modes/ubuntu.json` list + User Themes + Blur my Shell (where SC4 allows).

### AUD-01 … AUD-11
Phase 5. Known so far: Ubuntu reads `/etc/default/grub.d/*.cfg`; `preempt=full` is accepted by Ubuntu's generic
kernel (Canonical's own `lowlatency-kernel` package sets it, U4); neither the live user nor Subiquity's user is in
`audio` by default (U7).

### LEG-01 … LEG-08
Phase 5. The rebuilt 24.04 ISO is 6.15 GB; it does not fit a DVD. Boot timings under software emulation are in
the test report; KVM and constrained-machine runs are still to do.

### WIN-01 … WIN-06
Phase 6, after Checkpoint 2. WineHQ was not reachable from the Phase 0 session.

### APT-01 … APT-06
Phase 7. The `resolute` indexes were read directly from `archive.ubuntu.com` in Phase 0 (P0-07), which shows the
plain HTTP + signed `InRelease` path works from a restricted network.

### GH-01 … GH-06
Phase 8.

### CMP-01 … CMP-13
Phase 9.

### UI-01 … UI-13
Phase 10. The carried-over Wails shell shows the build-environment page.

### BLD-01, BLD-02, VER-01 … VER-04
Phase 11. Spike: `30-boot-test.sh` (test ISOs only add a serial console and a marker unit; product ISOs never do),
`40-theme-check.sh`.

### ERR-01 … ERR-05, PKG-01 … PKG-05
Phases 12 and 13.

## Implementation map (phases 1–13)

| Feature IDs | Code | Tests |
|---|---|---|
| FND, HOST | `internal/host*`, `internal/preflight`, `internal/logging`, `cmd/isobuilder-cli` | unit tests per package |
| PLN | `internal/project`, `internal/recipe`, `internal/overlay`, `internal/workflow` (Open/Confirm) | goldens in `testdata/golden` (`go test ./internal/recipe -update`) |
| ISO, BLD | `engine/*.sh`, `engine/lib/*.py`, `internal/build` (input, stage graph, runner, resume, cancel) | `internal/build`, `internal/workflow` with `hosttest.Engine`; real build in `docs/test-report.md` |
| THM | `internal/theme` (pins, options, override), `engine/15-fetch.sh`, `engine/30-theme.sh` | `internal/theme`, boot check |
| AUD, LEG | `internal/audio`, `internal/legacy`, `engine/40-audio.sh`, `engine/45-legacy.sh` | unit tests, boot check |
| WIN | `internal/wine`, `engine/50-wine.sh`, `engine/55-yabridge-ilok.sh` | `internal/wine` |
| APT | `internal/archive` (InRelease, Packages, cache), `internal/search` | real index excerpts, tampering, latency budget |
| GH | `internal/github`, `internal/bundle`, `internal/netretry` | httptest, token scan |
| CMP | `internal/compat`, `engine/sim-apt.sh`, `workflow.Simulate` | scenarios, apt parsing |
| UI | `frontend/app/main.js`, `app.go` | `frontend/test/wizard-e2e.mjs` |
| VER | `internal/verify`, `engine/95-verify.sh`, `engine/97-boot-test.sh`, `engine/lib/boot-check.sh` | `internal/verify` |
| ERR | `internal/errcat` (generates `docs/errors.md`), `internal/diag` | fault scenarios, redaction |
| PKG | `.github/workflows/release.yml`, `scripts/package/`, `Build-Iso.ps1` | `.deb` smoke build |

Data flow: the wizard or CLI saves `project.json` → `recipe.Generate` makes the recipe and every overlay file → the gate
shows them and writes `build-recipe.yml` only with the token → `build.MakeInput` writes `<work>/input/build.json` and
the overlay files → the runner starts each engine script as root and reads `STAGE|STATUS|message` lines → reports in
`<work>/report/` → `workflow.Verify` writes `<project>/<os-id>/verify.json`.
