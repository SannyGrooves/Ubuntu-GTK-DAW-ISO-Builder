# Decisions

Every confirmed or corrected hypothesis, default and design choice. Each entry cites the source ID from
`optimized-prompt.md` section 1, the URL actually read, and the date it was read.

Status values: **confirmed**, **corrected**, **decided**, **open** (needs the feasibility spike or a later phase).

---

## Hypotheses from section 2

### H1. Vib builds an OCI image, not an ISO — confirmed, command names corrected

- Vib generates a Containerfile from `recipe.yml`; an engine (Docker or Podman) builds the image. Vib itself never produces an ISO.
- **Correction:** the command that only writes the Containerfile is `vib build` (with `--output`/`-o` for the file name). `vib compile --runtime docker|podman` generates *and* builds. `vib test` validates that a recipe loads. Without `--runtime`, Vib uses Docker if available, then Podman.
- Vib runs on glibc Linux only, so on Windows it must run inside WSL2.
- Sources: S2 https://docs.vanillaos.org/vib/en/getting-started (2026-12-13); S1 https://dev-vib.vanillaos.org/ (2026-12-13, consistent with S2); S3 https://github.com/Vanilla-OS/vib (2026-12-13, latest release v1.1.0).
- Consequence: `internal/vib` uses `vib test` for validation, `vib build -o` to capture the Containerfile shown read-only at the gate, and the engine builds the image (`vib compile --runtime <engine>` or engine build of the captured Containerfile).

### H2. Second stage: OCI image to bootable ISO — decided

Options compared:

| Option | Source | Verdict |
|---|---|---|
| Vanilla OS `live-iso` (live-build) | S6 https://github.com/Vanilla-OS/live-iso (2026-12-13) | **Rejected.** Runs `lb build` as root in a `--privileged` container and debootstraps its own system from the Vanilla mirror; it does not consume our OCI image. |
| Vanilla OS `installer-image` (Vib `finalize` + `genimage`) | S6 https://github.com/Vanilla-OS/installer-image (2026-12-13) | **Fallback.** Its README says it is "not used yet". It shows the boot design we reuse: dracut with `dmsquash-live`, `root=live:LABEL=...`, systemd-boot in `/efi`. |
| bootc-image-builder | S7 https://github.com/osbuild/bootc-image-builder | **Rejected.** Targets bootc/ostree images; Vanilla OS images are ABRoot images, not bootc images. (Not evaluated beyond scope.) |
| Export rootfs → `mksquashfs` → `xorriso` hybrid ISO | S27, S28 | **Chosen.** Works on plain directories, no loop mounts, no root needed for the ISO steps; runs the same inside a WSL2 distro or a Linux host. |

Chosen pipeline (details in `development-vib.md`, ISO-01..ISO-05):

1. The generated recipe has a second Vib stage `live` built `from` the main image stage. It installs `dracut`, the live-boot dracut module and the boot loader files, and builds a live initramfs (pattern from installer-image). The main stage stays clean so the same image can be used by ABRoot.
2. Export the `live` stage's root file system (`podman create` + `podman export`, or `docker export`).
3. `mksquashfs` the rootfs into `LiveOS/squashfs.img`.
4. Build an EFI boot image with `mkfs.vfat` + `mtools` (no loop mount), and assemble a hybrid ISO with `xorriso -as mkisofs`.
- Status: **open** until the spike boots an ISO. The spike scripts are in `spikes/`.

### H3. Immutable-root limits — partly confirmed

Read from the Vanilla OS image recipes (S6, 2026-12-13):

- Derived images must run `lpkg --unlock` before apt and `lpkg --lock` after (custom-image `recipe.yml`). The generator always brackets package modules with these.
- The desktop image copies `/etc` to `/sysconf` (`rsync -a /etc/ /sysconf/`) and runs an `fsguard` module over `/usr/bin`. **Open:** whether files a derived image adds to `/etc` and `/usr/bin` survive ABRoot and FsGuard checks. The spike must test both; until then the compat checker warns on writes to `/etc` and new files in `/usr/bin`.
- The custom-image template writes `image-info/image-name` and sets it in `/usr/share/abroot/abroot.json`; the generator does the same.
- Flagged by the compat checker (heuristics, warnings): DKMS packages, maintainer scripts that write outside `/usr`, maintainer scripts that need a running systemd.
- ABRoot internals (S4) were not read this session: **open** for Phase 6.

### H4. Vib 1.1 recipe schema and git sources — confirmed

- Recipe fields: `name`, `id`, `vibversion` (1.1 accepts ≥ 1.0.0), `stages`, `includespath`, `finalize`. Stage fields: `id`, `base`, `singlelayer`, `labels`, `env`, `args`, `runs`, `modules`, `adds`, `addincludes`, `copy`, `cleanup`, `expose`, `cmd`, `entrypoint`. Module: `name` (unique), `type`, type-specific fields, optional nested `modules`. Source: `type` (`git`, `tar`, `file`, `local`), `url`, `checksum` (SHA-256), `branch`|`tag`|`commit`, `packages`, `path`, `only-arches`. Sources are mounted at `/sources/<module-name>`.
- Built-in module types: `apt` (with `options`: `no_recommends`, `install_suggests`, `fix_missing`, `fix_broken`), `cmake`, `dpkg-buildpackage`, `go`, `make`, `meson`, `shell` (with `commands`, `cleanup`), `flatpak`, `includes`.
- `commit` may be `latest`; the generator never emits `branch` or `commit: latest` (rule 4) — only a 40-hex commit.
- Sources: S2 https://docs.vanillaos.org/vib/en/recipe-structure, …/use-modules, …/built-in-modules, …/project-structure (all 2026-12-13); S6 custom-image `recipe.yml` (uses `singlelayer`).

### H5. Base image suite and GNOME Shell version — corrected

- **Correction:** Vanilla OS images are built from Debian **sid**, pinned to a dated snapshot of Vanilla's mirror (`repo3.vanillaos.org/<timestamp>`), not trixie. Sources: S6 pico-image `rootfs/build.sh` (`debootstrap ... sid ... https://repo3.vanillaos.org/20261109T022520Z`) and live-iso `etc/terraform.conf` (`BASECODENAME="sid"`), both read 2026-12-13.
- Custom images build on `ghcr.io/vanilla-os/gnome:latest` (S6 custom-image `recipe.yml`, 2026-12-13). This is the default base image.
- GNOME Shell in sid on 2026-12-13: `gnome-shell` 51.0-4; trixie has 48.7 (S8 https://sources.debian.org/api/src/gnome-shell/). The exact version inside `ghcr.io/vanilla-os/gnome:latest` is **open**: the spike reads it from the image.
- Consequence for the locked trixie sources (decided): they stay verbatim and locked, as required, but are written to `/etc/apt/sources.list.d/<os-id>-debian-stable.list` with an APT pin priority (100) below the base repo, so they only supply packages missing from the base repo and never downgrade it. Compatibility check 3 reports the sid/trixie mismatch as a warning on every project, and the review page shows which repo each selected package will come from.

### H6. Theme stack — confirmed (spike verification open)

WhiteSur (S16, 2026-12-13):
- Pinned to tag `2026-09-10` = commit `99247ecd219bdc1c7409baff062b4aafcf1102a7` (tags page and commit page). Licence: MIT.
- Installer: `./install.sh [OPTIONS]`. Options used: `-d/--dest DIR`, `-o/--opacity normal|solid`, `-c/--color light|dark`, `-a/--alt normal|alt|all`, `-t/--theme default|blue|purple|pink|red|orange|yellow|green|grey|all`, `-s/--scheme standard|nord`, `-N/--nautilus stable|normal|glassy|right`, `-l/--libadwaita`, `-HD/--highdefinition`, `--round`, `--darker`, `--silent-mode` (no prompts), `--shell -p 30|45|60|75` and `--shell -h smaller|bigger`.
- Options deliberately **not** exposed: those whose values are named after another vendor's OS releases or logos (one style switch, one Nautilus style value, one Activities-icon value). Keeps the product vocabulary neutral (rule 1 spirit).
- Build deps (README "Install from source deps", Debian names): `sassc`, `libglib2.0-dev-bin`, `libxml2-utils`.
- `-l` writes to `$HOME/.config/gtk-4.0` (per-user) → the module copies `/root/.config/gtk-4.0` to `/etc/skel/.config/gtk-4.0`.
- Login screen (`tweaks.sh -g`, needs root, edits the GNOME Shell resource) and Flatpak (`tweaks.sh -F` / `flatpak override`) are opt-in, default off, and marked "not verified on ABRoot".
- README options were read on the default branch; the spike confirms them at the pinned commit. **Open.**

User Themes (S18 via S8, 2026-12-13):
- Debian sid ships it as its own binary package `gnome-shell-extension-user-theme` (source `gnome-shell-extensions` 51.0-2), which depends on `gnome-shell (>= this major, << next major)`.
- UUID `user-theme@gnome-shell-extensions.gcampax.github.com` (meson `uuid_suffix`), schema `org.gnome.shell.extensions.user-theme`, key `name` (type `s`). Licence GPL-2.0-or-later.

Blur my Shell (S17, S8, 2026-12-13):
- Debian sid ships `gnome-shell-extension-blur-my-shell` 78-1; its `gnome-shell` dependency range is generated from `metadata.json`.
- Upstream `metadata.json` v78: `shell-version` 46–51, UUID `blur-my-shell@aunetx`, schema `org.gnome.shell.extensions.blur-my-shell`. Licence GPL-3.0-or-later.

Version matching (decided): install both extensions with apt from the base image's own snapshot-pinned repo. The snapshot pins the versions (rule 4) and apt enforces the GNOME Shell bounds, so a mismatch fails at resolve time instead of at login. Fallback: upstream git at a pinned commit, matched by `shell-version`.

Defaults for all users (decided, spike verification open):
- A GSettings vendor override in `/usr/share/glib-2.0/schemas/` compiled with `glib-compile-schemas` (S20 "Vendor overrides", 2026-12-13).
- Keys: `org.gnome.desktop.interface gtk-theme`, `org.gnome.shell enabled-extensions` (type `as`, confirmed in GNOME Shell's schema, S19 2026-12-13), `org.gnome.shell.extensions.user-theme name`.
- File name `zz-90-<os-id>-theme.gschema.override` so it sorts after vendor files. S20 does not state the precedence between several override files; the post-build theme check reads the *effective* defaults, so a wrong assumption fails loudly.

### H7. Kernel options — open

- The core image installs its kernel through `modules/01-kernel.yml` (S6 core-image `recipe.yml`). Real-time and custom kernels are not verified, so the wizard offers **stock only** until the spike proves otherwise.

---

## Design decisions

### D-001 Stack: Go 1.27.5 + Wails v2.17.2
- Go 1.27.5 is the latest stable (go.dev/dl JSON, 2026-12-13); installed at `C:\Users\LLM\sdk\go1.27.5` with checksum verified.
- Wails v3.1.0 (2026-11-01) and v2.17.2 (2026-12-08) are both maintained (Go module index, 2026-12-13). **Chose v2.17.2**: S25 documents v2, v2 has a built-in NSIS installer, and it is mature. The engine has no Wails imports, so a later move to v3 touches only `cmd/isobuilder` and the frontend bindings.

### D-002 Do not link Vib's Go packages
- Vib is GPL-3.0 (S3). Importing its packages would bind this app to the GPL. The app mirrors the recipe schema from S2 and runs the `vib` binary as a separate process.
- The project's own licence is **open** for the owner to choose; nothing in the code forces one.

### D-003 App name and module path
- Working name "ISO Builder"; Go module `isobuilder`; binaries `isobuilder` (desktop) and `isobuilder-cli` (headless).

### D-004 Pinned git sources
- Vib git sources accept `commit`. The generator emits only full 40-hex commit SHAs. A git commit SHA is itself a content hash of the tree, so for git sources it stands in for the sha256 required by rule 4; archives and files always carry `checksum` (sha256).

### D-005 Image naming like the custom-image template
- Like S6 custom-image: write `includes.container/image-info/image-name` and `base-image-name`, then set the name in `/usr/share/abroot/abroot.json` and remove `/image-info`.

### D-006 Locked Debian sources and the sid base (see H5)
- The three trixie lines are kept verbatim and locked (user requirement) with APT pin priority 100. Search shows trixie data; the compatibility checker shows the version that will really be installed from the base repo.

### D-007 Preflight thresholds (provisional)
- The spike has not run (see Environment E-001), so thresholds are provisional: free disk ≥ 60 GiB in the build environment, RAM ≥ 8 GiB, 4+ CPUs recommended. Marked provisional in the UI until measured.

---

## Environment notes

### E-001 WSL2 distro could not start (2026-12-13)
- `Ubuntu-26.04` failed with `Wsl/Service/CreateInstance/MountDisk/HCS/ERROR_SHARING_VIOLATION`: its `ext4.vhdx` was attached to Windows as disk 6.
- Tried with the owner's approval: `wsl --shutdown`, `wsl --unmount`, `Dismount-DiskImage`. The disk stayed attached; releasing it needs an elevated shell (restart `WslService`) or a reboot.
- Effect: the feasibility spike, Vib integration tests and every Linux-side check are **not run** in this session.

### E-002 Web access
- Plain `curl` fetches of web pages were blocked by the session's permission classifier; sources were read with the in-app browser instead.

---

## Source link changes
- S6: the useful repositories are `custom-image`, `desktop-image`, `core-image`, `pico-image`, `installer-image` and `live-iso` under https://github.com/Vanilla-OS.
- S31: penguins-eggs.net/docs/gui is in Italian with machine-translation links; the GUI is a separate Go/Fyne app (`penguins-gui`) that drives the `eggs` CLI.
