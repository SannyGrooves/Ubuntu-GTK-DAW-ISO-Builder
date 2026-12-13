# Developing with Vib

How ISO Builder uses Vib, written for the people who maintain this app. Facts carry their source ID
(see `docs/decisions.md` for URLs and dates). Last updated: 2026-12-13, end of Phase 1.

## 1. How Vib works end to end

1. **Recipe.** A YAML file (`recipe.yml`) with `name`, `id`, `vibversion: 1.1.0`, a list of `stages`,
   optional `includespath` and `finalize` (S2, H4).
2. **Stages.** Each stage has an `id` and a `base` image, plus `singlelayer`, `labels`, `env`, `args`,
   `runs`, `modules`, `adds`, `addincludes`, `copy`, `cleanup`, `expose`, `cmd`, `entrypoint`.
   A later stage may build on an earlier one.
3. **Modules.** Each module has a unique `name` and a `type`. Built-in types we use: `apt`, `shell`,
   `includes`. Modules may nest `modules`. A module can declare `sources`
   (`git`, `tar`, `file`, `local`) with a pinned `commit`/`tag` and a `checksum` (sha256);
   Vib fetches them and mounts them at `/sources/<module-name>` during the build.
4. **Commands.**
   - `vib test recipe.yml` validates the recipe.
   - `vib build -o Containerfile recipe.yml` writes a Containerfile and fetches sources; it does **not** build.
   - `vib compile --runtime podman|docker recipe.yml` generates and builds.
5. **Image.** The container engine builds the Containerfile into an OCI image. ISO Builder then turns
   the image into an ISO itself (section 4): Vib has no ISO output of its own.

Vib is GPL-3.0 (D-002). We run the `vib` binary as a process and mirror its schema in our own Go types.
Never import Vib's Go packages.

## 2. The base image

- Base: `ghcr.io/vanilla-os/gnome:latest`, as the official custom-image template uses (S6, H5).
- Chain: pico → core → desktop → gnome. Pico debootstraps **Debian sid** from a dated snapshot
  mirror, so the base is sid, not trixie (H5, corrected hypothesis).
- Derived images unlock the package manager with `lpkg --unlock` before apt and lock it again with
  `lpkg --lock` at the end (H3).
- Image naming: custom-image writes `includes.container/image-info/image-name` and
  `base-image-name`, a module replaces `changed_automatically_by_vib` in
  `/usr/share/abroot/abroot.json`, then deletes `/image-info` (S6, D-005). The generator copies that pattern.

## 3. What the generator emits (Phase 2–3; draft in `spikes/recipe/recipe.yml`)

Stage `build` (the system image), modules in this order:

| Module | Type | Purpose |
|---|---|---|
| `init-setup` | shell | `lpkg --unlock`, `apt-get update` |
| `debian-stable-sources` | shell | the three locked trixie lines + APT pin priority 100 (D-006) |
| user package modules | apt | packages chosen in the wizard |
| `theme-build-deps` | shell | `sassc libglib2.0-dev-bin libxml2-utils`, recorded so they can be purged |
| `whitesur-theme` | shell + git source | WhiteSur at a pinned commit, `install.sh` with the chosen options |
| `theme-build-deps-cleanup` | shell | purge only what `theme-build-deps` added |
| `gnome-user-themes` | apt | `gnome-shell-extension-user-theme` |
| `blur-my-shell` | apt | `gnome-shell-extension-blur-my-shell` |
| `theme-defaults` | shell | GSettings vendor override (`internal/theme/assets/theme-defaults.py`) + `glib-compile-schemas` |
| `add-image-name` | shell | abroot.json image name |
| `cleanup` | shell | apt clean, remove build helpers, `lpkg --lock` |

Stage `live` (only for the ISO; based on `build`): dracut with `dmsquash-live`, a unified kernel
image (UKI) with `root=live:CDLABEL=<LABEL>`, and a boot-marker unit for the headless boot test.

Rules the generator enforces:
- Every git source has a commit SHA (never a branch, never `latest`) — rule 4, D-004.
- Every tar/file source has a sha256 checksum.
- Module names are unique and stable, so diffs between recipe versions stay small.
- Output is deterministic: same project → byte-identical `recipe.yml` (golden tests in `testdata/golden/`).
- The recipe is written only after the confirmation gate (page 8), atomically: temp file → rename, previous
  file kept as `recipe.yml.bak`, path `<project>/<os-id>/recipe.yml` — rule 3.

## 4. From image to ISO (Phase 8; draft in `spikes/20-make-iso.sh`)

1. Build both stages with the container engine.
2. `podman create` the `live` image, copy the UKI out, `podman export | sqfstar` into `LiveOS/squashfs.img`
   (no root, no loop mounts: `sqfstar` keeps the ownership from the tar headers).
3. Put the UKI as `EFI/BOOT/BOOTX64.EFI` on a small FAT image made with `mkfs.vfat` + mtools.
4. `xorriso -as mkisofs` with the FAT image appended as a GPT EFI partition → UEFI hybrid ISO.
5. Verify: sha256 + manifest, headless QEMU/OVMF boot to the marker, theme check inside the image.

Fallback if the live stage approach fails: Vib's `genimage` finalize plugin, as Vanilla's installer-image uses (H2).

## 5. Running on the two hosts

All of the above runs in a Linux build environment, reached through a `HostAdapter` (`internal/host`):

| Host | Adapter | Where commands run | Work directory |
|---|---|---|---|
| Windows 11 x64 | `windows-wsl2` | `wsl.exe -d <distro> --cd <dir> --exec …` | `$HOME/.cache/isobuilder/work` inside the distro (ext4; `/mnt/*` is refused) |
| Linux x64 | `linux-native` | directly | `$XDG_CACHE_HOME/isobuilder/work` or `~/.cache/isobuilder/work` |

- Preflight checks reachability first. If the environment does not start, every other check is
  reported as **skipped** (never as missing or passed).
- On Windows the app never installs WSL itself. It shows the commands (`wsl --install -d Ubuntu`,
  `wsl --set-version <distro> 2`) and lets the user run them.
- `wsl.exe` failures come back as exit code −1 (0xFFFFFFFF) with the message on stdout; the adapter
  normalises the code and the error carries the message.
- Only results (the ISO, its checksum, the logs) are copied out of the distro to Windows.

## 6. Tool versions (pins)

| Tool | Version | How it is checked |
|---|---|---|
| Vib | 1.1.0 | `PF-VIB` reads the version; recipes declare `vibversion: 1.1.0` |
| Podman | distro package | `PF-ENGINE`, rootless preferred |
| squashfs-tools | ≥ 4.6 (`sqfstar`) | `PF-ISO-TOOLS` |
| xorriso, dosfstools, mtools | distro packages | `PF-ISO-TOOLS` |
| QEMU + OVMF | distro packages | `PF-QEMU` (warning only) |
| WhiteSur | tag `2026-09-10`, commit `99247ecd219bdc1c7409baff062b4aafcf1102a7` | git source pinned by commit |

The Vib release binary checksum is recorded by `spikes/00-setup-build-env.sh` on first run; Phase 2 moves it into the pins file.
