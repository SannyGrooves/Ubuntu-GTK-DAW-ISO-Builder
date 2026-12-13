# Phase 0 feasibility spike

Shell scripts, not product code. They prove the pipeline by hand before `internal/` implements it:
recipe → Vib → OCI image → live rootfs → squashfs → UEFI ISO → headless boot → theme check.

Run them **inside the build environment**: a WSL2 distro on Windows, or natively on Linux.
Work under the Linux home directory (ext4), never under `/mnt/c`.

| Script | What it does |
|---|---|
| `00-setup-build-env.sh` | Installs Podman, squashfs-tools, xorriso, mtools, dosfstools, QEMU, OVMF and Vib v1.1.0, and records Vib's sha256. Needs sudo once. |
| `10-build-image.sh` | `vib test` + `vib build` the recipe in `recipe/`, then builds both stages with Podman. Records time, peak disk and peak RAM. |
| `20-make-iso.sh` | Exports the `live` stage, moves the UKI out, squashes the rootfs and assembles a UEFI hybrid ISO with xorriso. |
| `30-boot-test.sh` | Boots the ISO headless in QEMU with OVMF and waits for the boot marker on the serial console. |
| `40-theme-check.sh` | Reads the effective GSettings defaults and the extension metadata inside the built image. |
| `run-all.sh` | Runs everything in order and writes `spike-report.txt`. |

Status on 2026-12-13: **not run** — the WSL2 distro on the development machine could not start
(see `docs/decisions.md`, E-001). The scripts are reviewed but unexecuted.
