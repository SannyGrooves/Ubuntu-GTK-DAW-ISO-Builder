# Phase 0 feasibility spike (Ubuntu remaster)

Shell and Python scripts, not product code. They prove the pipeline by hand before `internal/` and `engine/`
implement it. The Vib-based spikes they replace are in `old-build/spikes/`.

Run inside a Linux build environment (native, or a WSL2 distro) **as root**, with the work tree on ext4:

    sudo ./00-setup-build-env.sh
    sudo SPIKE_ISO=/path/ubuntu-24.04.5.1-desktop-amd64.iso ./run-all.sh

`SHA256SUMS` and `SHA256SUMS.gpg` must sit next to the ISO. Output goes to `$SPIKE_WORK/report`
(default `~/.cache/isobuilder/spike/report`).

| Script | Engine step it prototypes | What it does |
|---|---|---|
| `00-setup-build-env.sh` | preflight package list | Installs xorriso, squashfs-tools, QEMU, OVMF, SeaBIOS, gpg, shellcheck … |
| `05-verify-iso.sh` | ISO-01 | Size, SHA-256 against `SHA256SUMS`, `gpgv` signature |
| `10-analyze-extract.sh` + `analyze.py` + `merge_layer.py` | `00-analyze.sh`, `10-extract.sh` | xorriso reports; extract without loop mounts; merge layers with whiteouts; `analysis.json` |
| `15-fetch-pinned.sh` + `pins.env` | THM-01/02 | Fetch WhiteSur (GTK, icons, cursors) by commit SHA, Blur my Shell zip by sha256 |
| `20-customize.sh` + `chroot-theme.sh` | `20-chroot-up.sh`, `30-theme.sh`, `59-chroot-down.sh` | Plain chroot; theme stack; one apt package (`pipewire-jack`); vendor override; purge build deps |
| `25-rebuild-iso.sh` + `live_layer.py` + `install_sources.py` | `60`, `65`, `70`, `80`, `90` | Live-layer fix-up, manifests, zstd squashfs, one install source, checksums, xorriso replay |
| `30-boot-test.sh bios\|uefi` | VER-02 | Headless QEMU boot, waits for the marker on the serial console, screenshot |
| `40-theme-check.sh` | VER-04 | Static checks in the root + effective defaults read in the booted live session |
| `isoprobe/` | (carried over) | Go tool from the earlier session that reads ISO9660 and the initrd without Linux tools (used for the 26.04 facts in Appendix B) |

The test ISO differs from a product ISO in two ways, both only when `SPIKE_TEST_CONSOLE=1` (default): kernel
messages go to the serial port, and a marker unit in the live layer prints the effective defaults there.
Results of the 2026-12-13 run: `docs/test-report.md`.
