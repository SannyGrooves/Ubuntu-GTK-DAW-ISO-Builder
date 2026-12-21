# Ubuntu ISO builder: WhiteSur desktop, low-latency audio, legacy-hardware support (Windows and Linux hosts)

## Role and goal

Build a desktop app with a Cubic-style step-by-step wizard, plus a headless CLI, that remasters a **stock Ubuntu Desktop ISO** into a customized, **verified, bootable ISO**. The wizard and the CLI share one engine.

The wizard turns the user's choices into a declarative `build-recipe.yml`, validates it, shows it for review together with every file it will generate, and writes it only after the user explicitly confirms. It then drives the build to a verified ISO.

Every ISO includes:

- the **theme stack** (section 7): the WhiteSur GTK theme as the default (and its GNOME Shell theme on Shell versions upstream supports, SC3), with its icon and cursor themes, the User Themes extension, Blur my Shell and Ubuntu's own dock tuned to look like a macOS dock (SC2). The wizard tunes the theme but cannot remove WhiteSur;
- **legacy-hardware support** (section 9): the ISO boots and installs on older x86-64 PCs (BIOS and UEFI, little RAM, no GPU acceleration), and the desktop adapts to the machine it runs on.

Two options are on by default and can be switched off:

- **Audio workstation** (section 8): low-latency kernel parameters, real-time limits, PipeWire and JACK tuning, rtcqs;
- **Windows .exe apps** (section 10): WineHQ's Wine, pinned and held (SC5). The audio option adds yabridge on top of the same Wine install where it is supported (24.04, SC6). iLok License Manager and Penguins' Eggs are separate opt-in extras, off by default (SC7, SC8).

Source ISOs: Ubuntu Desktop amd64, **24.04 LTS (tier 1, the default) and 26.04 LTS (tier 2)**, as SC1 defines. Hosts: **Windows 11 x64 and Linux x64 only**.

Wording used in this brief: "low audio" means low-latency audio; "legacy hardware" means older x86-64 PCs. Record both readings as the first entry in `docs/decisions.md` so the owner can correct them.

## Starting state (read before doing anything)

Earlier sessions already produced work for the two prompts this brief replaces. Reuse it, retire what no longer fits, and do not redo it. Copy files before retiring them, never delete the owner's files, and check that no other session is writing to these folders before you move anything.

| Where | What is there | Action |
|---|---|---|
| `iso-builder/` (this repo, the project root) | Go module `isobuilder` (Go 1.27.5 at `C:\Users\LLM\sdk\go1.27.5`), `internal/logging`, `internal/exitcode`, `.gitattributes`, `.gitignore` | **Reuse.** |
| `iso-builder/docs/decisions.md` | Entries H1–H7 (Vib and Vanilla OS), D-001…D-007, E-001, E-002 | **Keep** H6 (theme facts), D-001 (Go 1.27.5 + Wails v2.17.2), D-003 (working name), D-004 (a git commit SHA stands in for sha256 on git sources), E-001, E-002. Mark H1–H5, H7, D-002, D-005, D-006 as `superseded by the Ubuntu remaster pipeline`. Never delete an entry. |
| `iso-builder/docs/licences.md` | Tools, libraries, bundled components | **Keep** the squashfs-tools, xorriso, QEMU, git, Go, Wails, yaml, xz, go-keyring, WhiteSur, User Themes, Blur my Shell and Penguins' Eggs rows. Retire the Vib, Podman, Docker and Vanilla OS rows. Add the Ubuntu, icon and cursor, rtcqs, yabridge, WineHQ and Wine rows. Penguins' Eggs is dual-licensed MIT or GPL-2.0 (LICENSE read 2026-12-13), so it no longer blocks. |
| `iso-builder/spikes/` | `00-setup-build-env.sh` … `40-theme-check.sh`, `recipe/`, `run-all.sh` (all unexecuted) | **Adapt** `30-boot-test.sh` (QEMU + OVMF) and `40-theme-check.sh`. **Retire** `recipe/` and `10-build-image.sh`. |
| `iso-builder/internal/theme/assets/theme-defaults.py` | Writes a GSettings vendor override and keeps already-enabled extensions | **Reuse the idea**: Ubuntu's own `enabled-extensions` default must be kept too (section 7). |
| `iso-builder/optimized-prompt.md` | This file. It replaced the earlier Vib-based prompt of the same name. | Existing docs cite `optimized-prompt.md` by section and source ID. S1–S36 keep their numbers (retired ones are marked) and sections 1–7 keep theirs, so those citations still resolve. Old hypothesis IDs H1–H7 refer to the Vib prompt (see Appendix A). |
| `daw-iso/docs/cubic-analysis.md` | Source-level analysis of Cubic 2026.09.110 (Phase 1 of the Ubuntu prompt) | **Copy to `docs/cubic-analysis.md`.** Its section 8 lists the checks still open on the real ISOs. |
| `daw-iso/upstream/` | Reference clones: Cubic, Cubic.wiki, Cubic source package, WhiteSur-gtk-theme, blur-my-shell, dash-to-dock, gnome-shell-extensions, yabridge | **Reference only.** Gitignored, never edited, never shipped. Add `WhiteSur-icon-theme` and `WhiteSur-cursors`, which the old list forgot. |
| `daw-iso/isos/` | `ubuntu-24.04.5.1-desktop-amd64.iso` (expected 6,250,332,160 bytes) and `ubuntu-26.04.1-desktop-amd64.iso` (expected 6,482,409,472 bytes) | Both downloads finished, and their SHA-256 values match the `SHA256SUMS` file beside them (Appendix B1, read 2026-12-13); the GPG signatures were not checked. Re-check size and SHA-256 before every use (S38). |
| `mac-iso-builder/` | Empty | Unused. |

Known environment blockers, carried over:

- **E-001:** the WSL2 distro `Ubuntu-26.04` does not start (`ERROR_SHARING_VIOLATION`; its `ext4.vhdx` is attached to Windows as disk 6). `wsl --shutdown`, `wsl --unmount` and `Dismount-DiskImage` did not release it. It needs an elevated `Restart-Service WslService` or a reboot, which is the owner's call. Until it is fixed, every Linux-side check is **not run**, never passed.
- **E-002:** plain `curl` fetches of web pages can be blocked by the session's permission classifier. Read sources with the built-in browser instead.
- The machine has .NET SDKs 9 and 11 but no .NET 10 SDK, and no .NET code exists yet. That, together with the two-host rule, is why the stack stays Go (section 2).

## Non-negotiable rules

1. **Two hosts only.** Supported hosts are exactly Windows 11 x64 and Linux x64. Add no build targets, code paths, packaging formats, CI runners, tests or docs for any other host OS. Delete any scaffolding for other host OSes that the UI framework generates. WSL2 is a component of the Windows host, not a third host. Ubuntu is the build *target*, not a host.
2. **Theme stack everywhere.** Every ISO installs the WhiteSur GTK theme, icons and cursors, User Themes and Blur my Shell, keeps Ubuntu's dock, and makes WhiteSur the default (section 7). Where upstream has no WhiteSur Shell theme for the release's Shell version (SC3), the GTK, icon and cursor themes are still the default. Never ship an ISO without WhiteSur.
3. **Confirmation gate.** `build-recipe.yml` is written only after the user ticks the confirmation box (section 5, page 8).
4. **Pinned inputs.** Everything fetched at build time (theme sources, extensions, GitHub zips, Wine source, rtcqs, yabridge) is pinned to a release tag or commit SHA and checked by sha256 (D-004: for git sources the full 40-hex commit SHA is the hash). Never fetch a moving branch. Ubuntu and WineHQ apt packages are covered by the signed archive index plus exact versions recorded in the image manifest.
5. **No invented facts.** Never invent recipe fields, CLI flags, WhiteSur installer options, GNOME settings keys, PipeWire properties or kernel parameters. Confirm each from the sources and record the source ID, URL and date you read it in `docs/decisions.md`. Anything in this brief marked "confirm" is a hypothesis, not a fact.
6. **Honest results.** Never report a skipped or failed check as passed. Call a feature working only after you checked it on a **booted ISO**; a check that could not run is reported as `not run` with the reason.
7. **No silent substitutions.** If a requested version or option cannot be used (Wine 5.8, an extension release, a kernel flavour), stop and show the user the options. Never swap it quietly.
8. **No leaked secrets.** Never write the GitHub token to the recipe, logs, project folder or diagnostics bundle.
9. **No GPL copying.** Do not copy code or screenshots from Cubic (GPL-3.0) or Penguins' Eggs. Use them for behaviour and UX reference only, and write the analysis in your own words.
10. **No trademarked artwork.** No Apple logos, wallpapers or icons. Do not expose WhiteSur options named after another vendor's OS releases or logos (decision H6). Ubuntu marks follow the Ubuntu IP policy (S41): show the user a notice before building an ISO meant for redistribution.
11. **Security trade-offs are opt-in.** Anything that weakens security (for example `mitigations=off`) is a separate option, off by default, with a warning in the wizard and in the docs. No other option may imply it.

## How to work

- Work through the phases in section 14 in order. Each phase lists the sources to read first and what to develop.
- A phase is finished when its exit criteria are met, CI is green, and its phase doc is written. Then start the next.
- **Checkpoints.** Stop and report to the owner after **Phase 0** and after **the Wine check in Phase 6**, and wait for a reply before you continue. A report says what you found, what you decided, what is blocked, and the options.
- Between checkpoints, ask only if you are truly blocked. Otherwise use the defaults in section 2 and log them in `docs/decisions.md`.
- Cite sources by ID from section 1 in docs and in code comments next to the behaviour they justify. **Source IDs S1–S36 keep their numbers** because existing docs cite them; new sources start at S37.
- If a source link is dead or has moved, find the current page, use it, and record the change in `docs/decisions.md`.

## 1. Sources

**Retired** (kept only so old citations still resolve; do not use them for new decisions): S1–S8 (Vib, Vanilla OS, bootc-image-builder, `sources.debian.org`) and S24 (Docker Engine on Debian).

**Ubuntu and remastering**

| ID | Source | Use it for |
|---|---|---|
| S33 | https://github.com/PJ-Singh-001/Cubic/wiki (wiki git: https://github.com/PJ-Singh-001/Cubic.wiki.git) and the Cubic README | Wizard UX and the documented workflow. Reference only. |
| S37 | Cubic's source package on its Launchpad PPA (`cubic-wizard/release`: https://launchpad.net/~cubic-wizard/+archive/ubuntu/release; exact version and checksum in `docs/cubic-analysis.md`) | The exact commands of each pipeline step. GPL-3.0: read it, copy nothing. |
| S38 | https://releases.ubuntu.com and https://cdimage.ubuntu.com | Official ISOs, `SHA256SUMS`, `SHA256SUMS.gpg`, release notes, system requirements |
| S39 | https://help.ubuntu.com/community/LiveCDCustomization | A second view of the manual remaster steps |
| S40 | https://github.com/canonical/subiquity, https://github.com/canonical/ubuntu-desktop-provision, https://launchpad.net/ubuntu/+source/casper | Installer back end and front end, layered squashfs, `install-sources.yaml`, user and group creation, kernel selection, live-boot parameters |
| S41 | https://ubuntu.com/legal/intellectual-property-policy | Rules for redistributing a modified Ubuntu |
| S42 | https://archive.ubuntu.com/ubuntu/dists/ and the `ubuntu-keyring` package | Archive layout, `InRelease`, `Packages.xz`, signing keys for the locked suites |

**Package data**

| ID | Source | Use it for |
|---|---|---|
| S9 | https://wiki.debian.org/DebianRepository/Format | `InRelease`, `Release`, `Packages.xz` layout and hashes (Ubuntu uses the same format) |
| S10 | https://wiki.debian.org/Teams/Dpkg and https://www.debian.org/doc/debian-policy/ch-relationships.html | Version comparison; Depends, Pre-Depends, Conflicts, Breaks, Provides |
| S11 | https://wiki.debian.org/Multiarch/HOWTO | i386 multiarch for Wine. Ubuntu carries only a limited i386 set: confirm what exists per release. |
| S12 | https://github.com/google/codesearch | Optional local trigram index (cindex/csearch) |

**GitHub**

| ID | Source | Use it for |
|---|---|---|
| S13 | https://docs.github.com/en/rest/search?apiVersion=2026-03-10 | Repository search |
| S14 | https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api | Rate limits, `Retry-After`, `x-ratelimit-reset` |
| S15 | https://docs.github.com/en/rest/repos/contents | Downloading a repository archive (zip) at a commit |

**Theme stack**

| ID | Source | Use it for |
|---|---|---|
| S16 | https://github.com/vinceliuice/WhiteSur-gtk-theme | Installer options, variants, build dependencies, release tags, licence, GTK4/libadwaita, login screen, Flatpak |
| S43 | https://github.com/vinceliuice/WhiteSur-icon-theme | Icon theme: install options, licence |
| S44 | https://github.com/vinceliuice/WhiteSur-cursors | Cursor theme: install options, licence |
| S17 | https://github.com/aunetx/blur-my-shell | Blur my Shell: releases, supported GNOME Shell versions, build steps, schema, licence |
| S18 | https://gitlab.gnome.org/GNOME/gnome-shell-extensions | User Themes: tags per GNOME release, build steps, schema, licence |
| S45 | https://github.com/micheleg/dash-to-dock | **Reference only, not installed (SC2):** Dash to Dock's settings keys and supported Shell versions. Ubuntu Dock is a fork of it. |
| S19 | https://gjs.guide/extensions/ | Extension anatomy, `metadata.json` and `shell-version`, system-wide install location, enabling extensions |
| S20 | https://docs.gtk.org/gio/class.Settings.html | GSettings defaults and vendor override files |
| S21 | https://git-scm.com/install/source | git as a source fetcher; pinned shallow fetches |

**Audio and kernel**

| ID | Source | Use it for |
|---|---|---|
| S46 | https://linuxmusician.com/tweaking-linux-for-low-latency-audio-performance | The tuning checklist (section 8) |
| S47 | https://wiki.archlinux.org/title/Professional_audio | Cross-check of every item in S46 |
| S48 | https://docs.pipewire.org/ and the PipeWire wiki's performance-tuning page | Quantum, rate and clock properties, `pipewire-jack` |
| S49 | https://github.com/autostatic/rtcqs | The real-time configuration checker we ship |
| S50 | https://docs.kernel.org/admin-guide/kernel-parameters.html | `threadirqs`, `preempt=`, `mitigations=`, `nomodeset` and other boot parameters |
| S51 | https://ubuntustudio.org/ | How Ubuntu Studio does low-latency settings (reference; do not ship the whole flavour) |
| S57 | https://docs.kernel.org/admin-guide/blockdev/zram.html and https://github.com/systemd/zram-generator | zram swap for low-RAM machines |
| S58 | https://oneuptime.com/blog/post/2026-03-02-how-to-tune-ubuntu-for-audio-production-workloads/view | Audio tuning additions: `nice -19`, C-state limit, cyclictest (D-033) |
| S59 | https://docs.kernel.org/sound/hd-audio/notes.html | HD-audio power saving and click noises (D-036) |

**Wine, yabridge, iLok**

| ID | Source | Use it for |
|---|---|---|
| S52 | https://gitlab.winehq.org/wine/wine/-/wikis/Debian-Ubuntu | WineHQ apt repository for Ubuntu, signing key, package names, available versions |
| S32 | https://gitlab.winehq.org/wine/wine.git | Wine source (advanced build-from-source option) |
| S53 | https://gitlab.winehq.org/wine/wine-staging | Staging patch sets per Wine version |
| S54 | https://github.com/robbert-vdh/yabridge | Supported Wine versions, build and install, `yabridgectl` |
| S55 | https://www.ilok.com/ (support pages) | iLok License Manager requirements and Wine status |

**Hosts, UI and tools**

| ID | Source | Use it for |
|---|---|---|
| S22 | https://learn.microsoft.com/en-us/windows/wsl/ (systemd, wsl-config, filesystems, disk-space) | WSL2 setup, file-system performance, VHDX growth and cleanup |
| S23 | https://github.com/containers/podman/blob/main/docs/tutorials/rootless_tutorial.md | **Optional:** only if Phase 0 picks a rootless sandbox (U3) |
| S25 | https://wails.io/docs/introduction | Wails app structure, bindings, events, Windows installer |
| S26 | https://github.com/zalando/go-keyring | OS credential store for the token (check licence) |
| S27 | https://www.gnu.org/software/xorriso/ | Reading ISOs (`-osirrox`, `-report_el_torito`, `-report_system_area`) and building the hybrid ISO |
| S28 | https://github.com/plougher/squashfs-tools | `unsquashfs`, `mksquashfs`, compression options |
| S29 | https://www.qemu.org/docs/master/ | Headless boot tests, KVM, WHPX, software emulation, BIOS and UEFI firmware |
| S56 | https://github.com/tianocore/tianocore.github.io/wiki/OVMF | UEFI firmware for the boot test |
| S30 | https://www.freedesktop.org/wiki/Software/xdg-user-dirs/ | Localized desktop folder for the GitHub zip fallback |
| S31 | https://penguins-eggs.net/docs/gui and https://github.com/pieroproietti/penguins-eggs | Penguins' Eggs: does it work on our ISOs (section 11)? Licence: MIT or GPL-2.0, your choice (LICENSE read 2026-12-13). Its engine was rewritten in Go and the latest release is `v26.12.12`. |
| S34 | https://docs.appimage.org/ | AppImage packaging |
| S35 | https://nfpm.goreleaser.com/ | Building the `.deb` |
| S36 | https://docs.github.com/en/actions | CI matrix, hosted runners and their disk size, artifacts |

## 2. Phase 0: confirm these before building

The first block is already confirmed from earlier work (cite the local doc). The second block is hypotheses; mark each **confirmed** or **corrected** in `docs/decisions.md`, with source ID, URL and date read.

**Already established (re-check only if a source contradicts it)**

- Cubic's pipeline, read from its source (S37, `docs/cubic-analysis.md`): the ISO is read with `xorriso -indev … -report_el_torito as_mkisofs` and turned into a template; layered ISOs (23.10 and later) are extracted as `minimal` → root, `minimal.standard` → temp and merged with overlayfs-whiteout handling, `minimal.standard.live` stays a separate layer; `minimal.standard.squashfs` becomes a symlink to the merged `minimal.squashfs`; `install-sources.yaml` is rewritten to one source; `md5sum.txt` is recomputed; the ISO is built with `xorriso -as mkisofs`.
- Consequences found in that analysis: the live layer is never customized by Cubic and shadows files from the layers below (`gschemas.compiled`, dconf databases, `/etc/skel`); on 25.04 and later `install-sources.yaml` is a dict (`kernel:`, `sources:`, `version: 2`) that Cubic flattens to a list; the Cubic wiki says the 26.04 installer crashes without internet unless `linux-generic` and `linux-headers-generic` are reinstalled in the chroot; `systemd-nspawn` needs systemd as PID 1, which WSL does not give by default.
- WhiteSur facts (decision H6): tag `2026-09-10` = commit `99247ecd219bdc1c7409baff062b4aafcf1102a7`, MIT; `install.sh` options, the `-l` (libadwaita) output going to `$HOME/.config/gtk-4.0`; build deps `sassc`, `libglib2.0-dev-bin`, `libxml2-utils`; User Themes UUID `user-theme@gnome-shell-extensions.gcampax.github.com`, schema `org.gnome.shell.extensions.user-theme`, key `name`; Blur my Shell UUID `blur-my-shell@aunetx`, schema `org.gnome.shell.extensions.blur-my-shell`. Re-check for a newer WhiteSur tag.

**Hypotheses to confirm (U1–U14)**

1. **U1, ISO layout.** *Observed 2026-12-13 (Appendix B):* both ISOs use the layered squashfs layout in `casper/`, but 24.04.5.1's `install-sources.yaml` is a **list** and 26.04.1's is a **version-2 dict** with `kernel`, `sources` and `variations` (including `enhanced-secureboot`). 24.04.5.1 also has `casper/SHA256SUMS` and `.gpg` signatures; 26.04.1 has neither. Still to confirm: which layers the installer copies to disk and what it offers (Default vs Extended). The single merged source (loses the Default/Extended choice and language packs) is decided in SC10; record the consequence.
2. **U2, boot structure.** The source ISO's BIOS and UEFI boot setup can be reproduced exactly from `xorriso -report_el_torito as_mkisofs` and `-report_system_area as_mkisofs` (confirm in S27). Find the files that carry the kernel command line (`grub.cfg`, `loopback.cfg`, others).
3. **U3, privilege.** Remastering needs root-like rights (chroot, bind mounts, ownership and xattrs, whiteout devices). Test `sudo` (default), a user-namespace chroot (`unshare`), and rootless Podman (S23). Pick the least privileged option that works in both WSL2 and native Linux. If root is unavoidable, the app asks once and says why. The ISO itself is read without loop mounts.
4. **U4, kernel and installer.** Which kernel the installer installs, and from where. Which kernel flavours each release offers (`linux-generic`, HWE, `linux-lowlatency`). Whether a real-time kernel exists without a paid subscription (hide it if not). Whether the stock kernel supports `preempt=full` (needs `PREEMPT_DYNAMIC`; confirm in S50 and from the kernel config). *Observed:* 24.04.5.1 ships the HWE kernel 7.0.0-31 and 26.04.1 ships 7.0.0-30; in `noble`, `linux-lowlatency` is a separate 6.8 kernel, in `resolute` it is the generic kernel plus a lowlatency boot configuration (SC9).
5. **U5, desktop.** *Observed:* GNOME Shell 46.0 on 24.04.5.1 and 50.1 on 26.04.1; Xorg is in the 24.04 layers, while no `xorg` or `xserver-xorg-core` package is in the 26.04 layers (confirm in its release notes); Ubuntu's extensions are separate packages on 24.04 and one package, `gnome-shell-ubuntu-extensions`, on 26.04. Still to confirm: Ubuntu's default `enabled-extensions`, the dock's schema id, and that each extension release supports that Shell version.
6. **U6, live layer.** Which files the live layer duplicates from the layers below it (`gschemas.compiled`, `/etc/dconf`, `/etc/skel`, `/var/lib/dpkg/status`). That decides whether a live-layer step is needed (planned as `65-live-layer.sh`).
7. **U7, users and groups.** How the installer creates the first user and which groups it assigns. How the live user is created. Pick the mechanism that puts both in `audio` (installer config, `adduser.conf`, `pam_group`, or a first-boot unit) and test it on an installed system.
8. **U8, snaps.** What the Snap seed contains, what can be removed safely (Cubic allows removing snaps only, never installing), and what must stay for the installer.
9. **U9, legacy baselines.** CPU baseline the ISOs need (x86-64 level), whether 32-bit UEFI boots, the live session's RAM floor, how the desktop behaves under software rendering, and ISO size against common media. Measure with QEMU (few vCPUs, little RAM, no GPU acceleration, SeaBIOS and OVMF). Targets come from measurements, not guesses.
10. **U10, theme install.** Non-interactive system-wide WhiteSur install in a chroot at the pinned tag; GDM theming (`tweaks.sh -g`) in a chroot; GTK4/libadwaita through `/etc/skel`; GSettings override precedence between several files. Dash to Dock versus Ubuntu Dock is decided (SC2); the WhiteSur Shell theme on Shell 50 is decided (SC3).
11. **U11, Wine, yabridge, iLok.** The formal check and the owner's decision are still the first step of Phase 6 (Checkpoint 2), but the evidence is gathered (Appendix B): WineHQ's `noble` suite carries Staging 9.8 to 12.0~rc2 (9.21 included, **5.8 absent**); `resolute` carries 11.7 to 12.0~rc2 and is amd64 only; yabridge's latest release is 5.1.1, tested with Staging 9.21 and documented as not working with Wine 9.22 or 10.x; nothing found shows iLok working under Wine.
12. **U12, Penguins' Eggs.** Licence read: MIT or GPL-2.0 (no blocker). Still to confirm: that it works on 24.04 and 26.04. Its engine was rewritten in Go and the latest release, `v26.12.12`, is from 2026-12-12 (SC8).
13. **U13, redistribution.** What Canonical's IP policy (S41) requires of a remix and what notice the wizard must show.
14. **U14, install automation.** Whether the Ubuntu desktop installer can be driven unattended in QEMU (autoinstall or another route). If not, the install test is a documented manual checklist and is reported as manual.

**Defaults if the owner does not decide otherwise** (log each in `docs/decisions.md`)

- **Stack:** Go core with a Wails v2 UI (D-001; WebView2 on Windows, webkit2gtk on Linux). The Linux-side work is bash scripts in `engine/` (section 3). WPF and .NET are out: WPF runs on Windows only, and rule 1 needs both hosts.
- **Names:** working name "ISO Builder", module `isobuilder`, binaries `isobuilder` and `isobuilder-cli` (D-003). `Build-Iso.ps1` is a thin Windows wrapper that maps parameters to the CLI. Rename in one place if the owner wants "MacIsoBuilder".
- **Target arch:** amd64 ISOs.
- **Source ISO:** supplied by the user; verified against Ubuntu's signed `SHA256SUMS` (S38). The app never downloads an ISO without asking.
- **Provisional thresholds** (replaced by Phase 0 measurements): **60 GiB** free disk in the build environment (SC14), 8 GiB RAM, 4 CPUs recommended.
- **WhiteSur:** newest upstream release tag at Phase 0; Light and Dark installed, default accent, Dark as the system default, opacity `normal`.
- **Default release:** Ubuntu **24.04 LTS** (tier 1, SC1).
- **Extensions:** see SC4 (User Themes from the Ubuntu package, Blur my Shell from a pinned upstream release, Ubuntu Dock kept).
- **Compression:** zstd (Cubic's default is gzip; decide the level and block size in Phase 5 from boot-time measurements).
- **Kernel:** the ISO's own kernel plus boot parameters (SC9). Other flavours only after they pass a booted-ISO check.
- **Wine:** the version is a parameter. The proposal for Checkpoint 2 is in SC5.

**Stable choices** (decided 2026-12-13 from the audit in Appendix B; where anything else in this brief disagrees, these win)

1. **SC1, support tiers.** Ubuntu **24.04 LTS is tier 1**: the default source ISO and the only release where every option is offered. **26.04 LTS is tier 2**: it builds and boots with the WhiteSur GTK, icon and cursor themes, while SC3, SC4, SC5, SC6 and SC9 say what stays off. A feature moves a release to tier 1 only with booted-ISO evidence in `docs/test-report.md`.
2. **SC2, dock.** Keep **Ubuntu Dock**; do not install Dash to Dock. Ubuntu Dock is a fork of it and is already in the ISO (a separate package on 24.04, part of `gnome-shell-ubuntu-extensions` on 26.04). A second copy would likely collide on the extension's GSettings schema id (confirm in U5) and would add a component that has to track every Shell release. Tune the dock through the vendor override on Ubuntu's schema.
3. **SC3, WhiteSur Shell theme.** WhiteSur's installer maps any Shell 48 or newer to its `48-0` Shell theme (its `libs/lib-core.sh`), and upstream has had no commit since 2026-09-11. So the WhiteSur **Shell theme** is installed and enabled by default only where the Shell major version has its own directory (24.04: Shell 46). On 26.04 (Shell 50) it stays off, Ubuntu's Shell theme stays, and it is switched on only after a booted-ISO check shows it renders correctly. The GTK, icon and cursor themes are not affected.
4. **SC4, extension sources.** *User Themes:* the Ubuntu package (24.04: `gnome-shell-extensions`, which also installs the other bundled extensions without enabling them; 26.04: `gnome-shell-extension-user-theme`). *Blur my Shell:* not packaged for `noble` or `resolute`, so only the upstream release, pinned by tag and sha256, whose `metadata.json` lists the Shell major version. It is enabled by default on 24.04 and installed but disabled on 26.04 until a booted-ISO check passes.
5. **SC5, Wine.** One Wine for both options, from WineHQ's apt repository with its key fingerprint pinned and the exact version held (`apt-mark hold`). **24.04:** `winehq-staging` 9.21 (`9.21~noble-1`), the version yabridge 5.1.1 was tested with, with i386 multiarch. **26.04:** `winehq-stable` 11.0.0.0 (`~resolute-1`), amd64 only (WineHQ publishes no i386 for `resolute`), no yabridge. Wine 5.8 is in neither suite, so it is a source-build-only request. The version stays a parameter and Checkpoint 2 stays; this is the proposal the owner confirms or changes.
6. **SC6, yabridge.** Only the released 5.1.1, never git HEAD (its Wine 9.22 fix is unreleased). 24.04 only, with Wine held at 9.21. Offer it on 26.04 only when a released yabridge works with the Wine that release can install, checked on a booted ISO.
7. **SC7, iLok.** Off by default and marked experimental. Never report it working without a booted-ISO launch check.
8. **SC8, Penguins' Eggs.** Off by default, opt-in. The licence is fine (MIT or GPL-2.0), but its engine was rewritten and the latest release is days old. Switch the default on for a release only after it passes a booted-ISO check there, with a pinned version and sha256.
9. **SC9, kernel.** Keep the ISO's own kernel (24.04.5.1 ships the HWE 7.0 kernel) plus boot parameters. Do not offer `linux-lowlatency` on 24.04: it is a separate 6.8 kernel there, older than the ISO's. On 26.04 it is the generic kernel plus a lowlatency boot configuration; offer it only after a booted-ISO check, and then do not duplicate any parameter it already sets.
10. **SC10, installer files.** Build one merged source (Cubic's proven approach). Read both `install-sources.yaml` forms (24.04: a list; 26.04: a version-2 dict) and write back the same form; keep `kernel` and `version`; drop `variations` and the `enhanced-secureboot` layers, whose signed snapd system label our changes would invalidate. Drop `casper/SHA256SUMS.gpg`, regenerate `casper/SHA256SUMS` (24.04) and `md5sum.txt`, and tell the user the ISO is no longer Canonical-signed. The Secure Boot loaders are not touched.
11. **SC11, apt safety.** In the chroot: no `apt upgrade`; hold the kernel, bootloader, `casper` and installer packages; fail the stage if the resolver wants to change a held package; record every installed version in the manifest. If Canonical's snapshot service covers the target suites (confirm), pin the build to one dated snapshot.
12. **SC12, portable chroot scripts and per-release audio config.** 26.04 ships `sudo-rs` and `rust-coreutils`, so scripts that run inside the chroot use only POSIX options and are tested in both a 24.04 and a 26.04 chroot. PipeWire (1.0.5 on 24.04, 1.6.2 on 26.04) reads `pipewire.conf.d` on both. WirePlumber differs (0.4.17 on 24.04, 0.5.13 on 26.04), so apply a WirePlumber change only when S48 confirms it for that version.
13. **SC13, legacy base.** 24.04 is the recommended base for old hardware: it still ships Xorg and its Shell has a native WhiteSur theme. 26.04 appears to be Wayland-only, so its "safe graphics" entry (`nomodeset`) is unverified; the wizard warns and the boot test checks it.
14. **SC14, disk.** 60 GiB free until Phase 0 measures better. The 26.04.1 install source alone is about 8.3 GB uncompressed, and a build keeps the source ISO, extracted trees, the new squashfs and the output ISO.

## 3. Architecture and repo layout

Go orchestrates; bash does the Linux-side work. Everything that touches a chroot, `unsquashfs`, `mksquashfs` or `xorriso` is an idempotent script in `engine/`, started through the `HostAdapter`.

```
cmd/isobuilder/        Wails desktop app
cmd/isobuilder-cli/    headless CLI: preflight, analyze, generate, check, build, verify, dry-run; stable exit codes
engine/                bash scripts that run inside Linux, one per step or feature
internal/host/         HostAdapter interface
  wsl2/                WindowsWSL2 adapter
  linuxnative/         LinuxNative adapter
internal/preflight/    environment checks with fix steps
internal/project/      project model, project folder, resume state
internal/recipe/       build-recipe model, validator, generator, atomic writer
internal/isoinfo/      ISO analysis results, SHA256SUMS and signature check
internal/theme/        pins, options, version matching, generated theme files
internal/audio/        audio profile model and generated files
internal/legacy/       legacy profile model and generated files
internal/wine/         Wine version check, options, yabridge, iLok flow
internal/archive/      Ubuntu index fetch, signature and hash checks, parser, version comparison
internal/search/       search index (optional trigram index)
internal/github/       search client, rate limits, token store
internal/bundle/       GitHub zip download, manifest, desktop placement
internal/compat/       compatibility checks and findings
internal/build/        stage graph, checkpoints, cancel, live logs; calls engine scripts
internal/verify/       SHA-256, ISO structure, boot tests, theme and audio checks
internal/diag/         diagnostics bundle with redaction
internal/logging/      structured logs with secret redaction
internal/exitcode/     stable exit codes
frontend/              wizard pages
testdata/              golden recipes, index fixtures, HTTP fixtures, mini-ISO fixtures
scripts/ci/            host-scope check, line-ending check
docs/                  decisions, licences, cubic-analysis, audio-tuning, legacy-hardware, test-report, phases
spikes/                Phase 0 feasibility scripts (not product code)
upstream/              reference clones (gitignored, never edited, never shipped)
isos/                  stock ISOs (gitignored)
```

**Engine scripts** (planned names; renumbered from the earlier plan so cleanup runs last):

| Script | Step |
|---|---|
| `00-analyze.sh` | Read the ISO with `xorriso`; write `analysis.json` (volume ID, release, suite, layers, GNOME Shell version, boot template) |
| `10-extract.sh` | `xorriso -osirrox on … -extract`, `unsquashfs` the layers, merge with whiteout handling (no loop mount) |
| `20-chroot-up.sh` | Plain `chroot` with explicit binds (`/dev`, `/dev/pts`, `/proc`, `/sys`, a temporary `resolv.conf`) and a `policy-rc.d` that blocks service starts. Works with or without systemd. |
| `30-theme.sh` | Theme stack (section 7) |
| `40-audio.sh` | Audio profile (section 8) |
| `45-legacy.sh` | Legacy profile (section 9) |
| `50-wine.sh`, `55-yabridge-ilok.sh` | Wine, yabridge, iLok autostart (section 10) |
| `58-apps.sh` | Selected Ubuntu packages, GitHub bundles, Penguins' Eggs |
| `59-chroot-down.sh` | Unmount binds, remove temporary files. Runs on success, failure and cancel. |
| `60-manifest.sh` | `dpkg-query` manifests, `.size` files, component manifest |
| `65-live-layer.sh` | Apply the theme and defaults to the live layer if U6 shows it shadows them |
| `70-boot.sh` | Kernel and initrd if changed; kernel parameters in `grub.cfg` and `loopback.cfg`; fallback entries |
| `80-squash.sh`, `90-iso.sh` | `mksquashfs`, layer symlink, `install-sources.yaml` rewrite (keep the dict, change only `sources`), `md5sum.txt`, `xorriso` |
| `95-verify.sh` | Structure checks that need Linux tools |

Engine rules: `set -euo pipefail`; idempotent; LF endings; `shellcheck` clean; no interactive prompts; all inputs come from one generated JSON file; every step prints structured progress lines (`STAGE|STATUS|message`) that `internal/build` parses; a `trap` always calls the chroot-down logic.

**Feature ID prefixes** for `features.md`: FND (foundations), HOST, PLN (build plan), ISO, THM (theme), AUD (audio), LEG (legacy), WIN (Wine, yabridge, iLok), APT (Ubuntu package search), GH, CMP (compatibility), UI, BLD (build), VER (verification), ERR, PKG (packaging).

## 4. Platform scope: Windows and Linux only

One shared engine and two thin host adapters behind a `HostAdapter` interface: `WindowsWSL2` and `LinuxNative`. Everything else (plan model, validation, search, compat checks, theme, UI, engine scripts) is shared. If something works on only one host, put it in its adapter and document the gap.

**Windows host**

- The UI is a native Windows app. All build work runs inside a **WSL2 Ubuntu distro**.
- Pre-flight checks, each with exact fix steps:
  - the Windows build supports WSL2, and virtualization is enabled;
  - a WSL2 distro exists **and starts** (E-001: a distro can exist and still fail to start);
  - free disk and RAM meet the thresholds measured in Phase 0 (provisional: 60 GiB, 8 GiB);
  - the build packages are installed (`squashfs-tools`, `xorriso`, `rsync`, `mtools`, QEMU, OVMF, git; final list from the Phase 0 spike); show the exact `apt install` line if not;
  - `sudo` works, or the chosen sandbox from U3 works;
  - systemd is **not** required (plain chroot).
- Never run `wsl --install` or enable a Windows feature silently. It needs elevation and a reboot, so show guidance instead.
- The work directory lives on the WSL ext4 filesystem (for example `~/.cache/isobuilder/work`), **never under `/mnt/c`**: NTFS is slow and loses permissions, ownership and symlinks. Only the final ISO, checksum and exported `build-recipe.yml` are copied to a Windows path. Convert paths with `wslpath`.
- Force **LF** line endings for every generated file and every engine script. Keep `.gitattributes` so the repo's own scripts stay LF on Windows checkouts.
- Validate the OS name, id and ISO label for Windows-hostile values: reserved names (CON, NUL), trailing dots or spaces, case-insensitive collisions, long paths. The volume label is at most 32 characters.
- Warn that antivirus real-time scanning slows builds. Warn about WSL2 VHDX growth and offer the cleanup S22 describes.
- Boot test: QEMU with KVM inside WSL2 if nested virtualization works, otherwise software emulation with a long timeout. If neither is available, report the boot test as `not run`. Hyper-V is allowed only as a manual check on Windows and is reported as manual.

**Linux host**

- Native. Ask for root once, say why, and prefer the least-privilege option chosen in U3. Never loop-mount the source ISO. Check `/dev/kvm` access for the boot test.

**CI and packaging**

- CI matrix: `windows-latest` and `ubuntu-latest` only.
- Windows: portable zip plus installer (S25). Linux: AppImage plus `.deb`.
- Hosted runners are too small for a full desktop-ISO remaster (confirm their disk size in S36). CI therefore runs unit tests, `shellcheck`, lint, golden files, the host-scope and line-ending checks, path and case tests, and engine tests against a **mini-ISO fixture** (a few MB, same layer layout). Full 24.04 and 26.04 builds run nightly on a larger or self-hosted runner, or locally, and their results go to `docs/test-report.md`.
- A **host-scope check** runs in CI: it scans project-authored files (not vendored dependencies, lock files or `upstream/`) for build targets, packaging formats, runner names and code paths for any other host OS. Its allowlist holds only theme-stack references (WhiteSur is macOS-inspired; naming that inspiration is fine), WSL2 references, and the check's own pattern list and fixtures.

## 5. Wizard pages (Back/Next, resumable project folder)

1. **Project and source ISO:** pick the stock ISO; the app shows the detected release, suite, layer layout and the SHA-256/signature result; then OS name, id, version (date-based default), ISO label (at most 32 characters, pre-filled from the source), output folder, work folder (ext4).
2. **Sources:** the three Ubuntu apt lines below, locked and marked `stable official`, plus optional custom signed sources.
3. **Get official Ubuntu apps:** search box and results list. Selecting a result adds it to the **Selected apps** box.
4. **GitHub apps:** search box and results marked `github`. Selecting a result adds it to the same **Selected apps** box.
5. **Always included and options:**
   - locked (always on, shown checked and disabled): the theme stack, with a link to its options on page 6; legacy-hardware support;
   - on by default: Audio workstation, Windows .exe apps (Wine);
   - off by default, opt-in: Penguins' Eggs (SC8), iLok License Manager (SC7), yabridge on releases where it is not tier 1 (SC6);
   - options a release cannot support are shown disabled with the reason, never hidden silently;
   - each with live compatibility status.
6. **Customize:**
   - theme options (section 7) with a preview of the variant and accent;
   - audio options (section 8): kernel parameters, PipeWire quantum, `mitigations=off` (off, with warning);
   - legacy options (section 9): zram, compression, lean build, fallback boot entries;
   - Wine version (section 10);
   - snaps to remove, packages to remove (with reverse-dependency check), extra files and shell steps (shown at the gate).
7. **Review and compatibility check:** every error and warning with a suggested fix.
8. **Recipe confirmation gate:** show the generated `build-recipe.yml`, every generated overlay file (GSettings override, `limits.d`, `sysctl.d`, `grub.d`, PipeWire drop-ins, autostart scripts), the list of fetched sources with their pins, and the dry-run step list. Require an explicit "I have checked this recipe" tick before writing. Write atomically (temp file, then rename, keep a `.bak`) to `<project>/<os-id>/build-recipe.yml`.
9. **Build:** progress per stage, live logs, cancel and resume.
10. **Result:** ISO path, SHA-256, boot-test status (BIOS, UEFI), install-test status, theme-check status, audio-check status, and every check that did not run with its reason.

Official Ubuntu apt sources, shown verbatim as `stable official`. `<suite>` is read from the ISO (24.04 is `noble`; read the 26.04 codename from the ISO and confirm it). Confirm that the release ships its sources in deb822 form (`ubuntu.sources`) and edit whichever format it uses:

```
deb http://archive.ubuntu.com/ubuntu/ <suite> main restricted universe multiverse
deb http://archive.ubuntu.com/ubuntu/ <suite>-updates main restricted universe multiverse
deb http://security.ubuntu.com/ubuntu/ <suite>-security main restricted universe multiverse
```

## 6. App search

**Official Ubuntu apps**

- Installable names, versions, sizes, dependencies and Conflicts/Breaks come from the `Packages.xz` indexes of the three suites above (S9, S42), for amd64 and, on 24.04 only, i386 for Wine (WineHQ publishes no i386 for `resolute`, SC5). Ubuntu has no separate source-package API step: the `Packages` file already carries description, homepage and size.
- Cache indexes with ETag and If-Modified-Since. Verify them against the signed `InRelease` (keyring from `ubuntu-keyring`, pinned in the repo with its fingerprints) and check every file against the hashes in it. Refresh on a schedule. Never use unverified data.
- Optionally build a codesearch trigram index (S12) over the cache for fast offline fuzzy search.
- Show results as `stable official` with binary name, version, component, and size. Flag `restricted` and `multiverse` for redistribution (confirm in S41/S42), and mark which packages are already in the ISO.

**GitHub apps**

- `GET /search/repositories` (S13) with `Accept: application/vnd.github+json` and `X-GitHub-Api-Version: 2026-03-10`. Confirm the version is accepted, and fall back to the newest version the docs list.
- Debounce input and cache results. Handle 403 and 429 using `Retry-After` and `x-ratelimit-reset` (S14). Verify current unauthenticated limits in the docs.
- Support an optional personal access token stored in Windows Credential Manager or the Linux Secret Service (S26).
- Show stars, licence, last push, size and an archived flag. Mark every result `github`.
- When the user selects a repo, record its current commit SHA in the project. At build time, download the zip at that SHA (S15) and place it in `/etc/skel/Desktop/` of the image, so every new user (including the live user, confirm in U6) gets it on their desktop. Do not run anything from the zips.
- Write a manifest (repo, SHA, licence, sha256) into the image.
- Fallback: if `Desktop` is localized or missing, use a first-login autostart script that copies the zips from `/usr/share/<os-id>/desktop-bundles/` into the XDG desktop directory (S30).
- Warn on archived repos, repos with no licence, and repos over the size cap (default 200 MB).

## 7. Theme stack (in every ISO)

The theme stack is separate from GitHub apps: it is installed into the system, not dropped on the desktop as a zip.

**Components**

| Component | Source | Role | Required |
|---|---|---|---|
| WhiteSur GTK theme (GTK3, GTK4, Shell) | S16 | Default theme. The Shell part follows SC3. | Always (Shell part: Shell 46 only until verified) |
| WhiteSur icon theme | S43 | Default icons | Always |
| WhiteSur cursors | S44 | Default cursor | Always |
| User Themes extension | S18 | Lets GNOME Shell load WhiteSur's shell theme | Always; from the Ubuntu package (SC4) |
| Ubuntu Dock (already in the ISO; `ubuntu-dock@ubuntu.com`) | S45 for the settings keys | macOS-style dock through settings only: bottom position, icon size, transparency, behaviour (keys confirmed from the installed schema). Dash to Dock is not installed (SC2). | Always kept |
| Blur my Shell | S17 | Blur for panel and overview | Installed by default from a pinned upstream release (not in Ubuntu, SC4); see Failure |
| Wallpaper and Activities icon | A non-Apple, licensed asset (licence recorded in `docs/licences.md`) | Default wallpaper and Activities icon | Always |
| WhiteSur build dependencies (`sassc`, `libglib2.0-dev-bin`, `libxml2-utils`, per the README) | S16 | Needed only while building the theme | Build time only: install in the chroot, purge afterwards |

**Recipe**

- Every generated `build-recipe.yml` contains theme steps with stable ids so golden tests can find them: `whitesur-theme`, `whitesur-icons`, `whitesur-cursors`, `gnome-user-themes`, `ubuntu-dock-tuning`, `blur-my-shell`, `theme-defaults`, `theme-skel`, `theme-licences`.
- Fetch each source pinned (S21). For a tag: `git clone --depth=1 --branch <tag> <url>`. For a commit: `git init`, then `git fetch --depth=1 origin <sha>`, then `git checkout FETCH_HEAD`. The generator never emits a bare `git clone --depth=1 <url>` or a branch ref.

**Version matching**

- GNOME Shell loads an extension only if its `metadata.json` `shell-version` lists the running GNOME Shell major version (S19). Detect that version inside the extracted root, per ISO.
- **User Themes:** the Ubuntu package (SC4). apt enforces the Shell dependency range, so a mismatch fails at resolve time, not at login. Fallback: the GNOME GitLab tag with the same major version (S18).
- **Blur my Shell:** the newest upstream release whose `metadata.json` lists the Shell major version (S17). Ubuntu does not package it. Upstream's `metadata.json` currently lists Shell 46 to 51, which covers both releases on paper; on 26.04 (Shell 50) it stays disabled until a booted-ISO check passes (SC4).
- **WhiteSur Shell theme:** SC3. Detect the Shell major version inside the extracted root and compare it with the `GNOME_VERSION` directories the pinned installer knows.
- **Ubuntu Dock** needs no matching: Ubuntu ships it for the Shell version it ships.
- Keep the pins (component, repo, tag or SHA, sha256, licence, supported Shell versions) in one versioned data file that the generator reads.

**Install**

- Run WhiteSur's installer non-interactively and system-wide (`/usr/share/themes`; icons and cursors under `/usr/share/icons`), with only the options the user picked. Install the extensions system-wide under `/usr/share/gnome-shell/extensions/<uuid>` (S19) and compile their schemas.
- Keep build-only dependencies out of the final image: install, build, purge. Record the approach.
- WhiteSur's libadwaita (GTK4) support is per-user (`-l` writes to `$HOME/.config/gtk-4.0`): apply it to new users through `/etc/skel/.config/gtk-4.0`.

**Defaults for all users**

- A GSettings vendor override, `/usr/share/glib-2.0/schemas/99_<os-id>.gschema.override`, compiled with `glib-compile-schemas` (S20). Take the exact schema ids and keys from S18, S19, S20 and the installed schemas, not from memory.
- It sets: GTK, icon and cursor theme; colour scheme (Dark default); the User Themes shell theme; the dock; window-button layout; wallpaper.
- **`enabled-extensions` is computed, not hard-coded.** Read Ubuntu's own default list in the extracted root, keep every entry (Ubuntu Dock included), and add User Themes and, where SC4 allows, Blur my Shell. The `user-theme` `name` key is set only where SC3 allows the WhiteSur Shell theme. Reuse the idea in `theme-defaults.py`.
- Make sure the override wins over Ubuntu's own overrides. S20 does not state the precedence between several files, so the verification reads the **effective** defaults inside the built image.
- The live layer can shadow the compiled schemas and `/etc/skel` (U6). Apply the defaults in a way that also reaches the live session (`65-live-layer.sh`), and verify in both the live session and the installed system.

**Tuned to the user (page 6)**

- Show only the WhiteSur options confirmed for the pinned release, such as colour variant, accent, opacity (`normal` or `solid`), Nautilus style and GTK4/libadwaita support. Never show options named after another vendor's OS releases or logos (rule 10).
- Blur on or off. It is installed either way; the toggle sets whether it is enabled by default. On a release where SC4 keeps it disabled, the toggle is disabled with the reason.
- **Login-screen theming** (`tweaks.sh -g`) and **Flatpak theme access** are opt-in. Login-screen theming stays off until it is verified on a booted ISO of **each** release; if it fails in a chroot, document why. Flip its default on only with that evidence, recorded in `docs/decisions.md`.

**Licences and manifest:** ship each component's licence file in the image. Add each component (name, repo, tag or SHA, licence, sha256 of the fetched source) to the image manifest.

**Verify after build**

- WhiteSur theme, icon and cursor folders exist.
- All extensions are installed and their `metadata.json` lists the image's GNOME Shell version.
- The GSettings defaults resolve to the chosen values, read **inside the booted image**, in the live session and after install.
- `gnome-extensions list --enabled` shows the expected set, with exactly one dock.
- One GTK3 app, one GTK4/libadwaita app and one Snap app pick up the theme.
- Show the result on page 10.

**Failure**

- If a pinned ref cannot be fetched, use a cached copy only if its SHA matches. Otherwise fail the theme stage with a clear message.
- If WhiteSur or User Themes cannot be installed for the chosen ISO, that is a blocking error before the confirmation gate.
- If no Blur my Shell release supports the ISO's GNOME Shell version, show an error with two fixes: pick another source ISO, or build without Blur my Shell for this project. The user must choose; record the choice in the project.

## 8. Audio workstation profile (low latency)

Goal: the installed system and the live session are ready for low-latency audio work, and the wizard can prove the configuration is in place. Apply every item from S46 that fits, cross-check it against S47 and S49, and document what you applied, where and why (source ID each) in `docs/audio-tuning.md`. Confirm each item before you apply it (rule 5). Candidates:

1. **Real-time limits** in `/etc/security/limits.d/`: `@audio` `rtprio 95` and `memlock unlimited`, plus any other limit the sources recommend.
2. **Group membership.** The first installed user and the live user end up in `audio`, through the mechanism chosen in U7. Verify on an installed system.
3. **Kernel parameters** `threadirqs` and `preempt=full` on the stock kernel (only if U4 confirms `PREEMPT_DYNAMIC`). Put them in the ISO boot menu (`grub.cfg` and `loopback.cfg`) **and** on the installed system (`/etc/default/grub.d/*.cfg`, confirm that Ubuntu reads that directory). `linux-lowlatency` follows SC9: not offered on 24.04 (a separate, older 6.8 kernel there); on 26.04 only after a booted-ISO check. Hide any kernel option that does not work.
4. **CPU governor** `performance`. Choose the mechanism in Phase 0 (for example a systemd unit or a power-profile setting). Warn about battery life on laptops.
5. **sysctl:** `vm.swappiness=10` and a higher `fs.inotify.max_user_watches`, in `/etc/sysctl.d/`. See the interplay rules below for low-RAM machines.
6. **rtirq** (confirm the Ubuntu package name), configured for the sound card and USB audio IRQs.
7. **PipeWire:** `pipewire-jack` and its library path so JACK clients use PipeWire; a drop-in under `/etc/pipewire/pipewire.conf.d/` for a low-latency quantum and rate (property names from S48, checked against PipeWire 1.0.5 on 24.04 and 1.6.2 on 26.04). Initial quantum 128 samples at 48 kHz for the audio option alone. Tune from measurements and document. Leave WirePlumber alone unless S48 confirms a needed change for that version (0.4.17 and 0.5.13 use different config formats, SC12).
8. **`mitigations=off`** only as a separate option, **off by default**, with a security warning on page 6 and in `docs/audio-tuning.md` (rule 11).
9. **Dropout sources** (audio codec power saving, USB autosuspend, PCIe power management, deep CPU C-states): apply only the items S46/S47 confirm, state the laptop-battery cost, and record each item's default.
10. **rtcqs** (S49) pinned by tag and sha256, with a launcher, so the user can check the tuning.
11. Wine, yabridge and iLok come from section 10 and share the one Wine install (yabridge on 24.04 only, SC6; iLok opt-in, SC7).

Never disable security updates or other security services to reduce background load.

**Verification.** In a booted ISO (live and installed) check statically: kernel command line, limits, sysctl, group membership, governor, applied PipeWire settings, and the rtcqs report. Record the rtcqs output in `docs/test-report.md`. Real latency and xrun tests need real audio hardware and are reported as `not run` in a VM.

## 9. Legacy hardware profile

Goal: the ISO boots, installs and runs on older x86-64 PCs. Every target comes from Phase 0 measurements (U9), written to `docs/legacy-hardware.md`. Nothing here may make a modern machine worse, so the always-on items are low-regret.

**Always on**

1. **Boot parity.** Keep the source ISO's BIOS and UEFI boot setup exactly (taken from the `xorriso` reports, U2) and test both firmwares in QEMU (SeaBIOS and OVMF).
2. **Fallback boot entries.** Keep the source ISO's own entries (such as safe graphics) and add only entries confirmed in S50. Test each one boots.
3. **Adaptive effects.** A first-login script (autostart, runs once per user) detects software rendering or RAM below the measured threshold and switches **that user** to reduced effects: blur off, animations off, dock animation off. It changes nothing on capable machines. Use only keys confirmed from the installed schemas.

**Optional (page 6)**

4. **zram swap** for low-RAM machines (S57). On when RAM is below the measured threshold.
5. **Squashfs compression and block size.** zstd by default (fast to decompress on old CPUs). Measure live-boot time and RAM for the candidates S28 lists on a constrained QEMU machine, then fix the default.
6. **Lean build** (default off): Penguins' Eggs off, the `solid` WhiteSur opacity variant, Blur my Shell off by default, snaps removed (removal only), a package-removal list with a reverse-dependency check that never touches installer-critical packages. Report the resulting ISO size against common media: the stock ISOs are 6.25 GB (24.04.5.1) and 6.48 GB (26.04.1), which does not fit a single-layer DVD (4.7 GB), and a lean build may not either. Say so honestly.
7. **32-bit UEFI** (old firmware with a 64-bit CPU): include only if it is feasible and tested; otherwise document it as unsupported.
8. **Hardware floor.** Record the measured minimums (CPU baseline, RAM, boot time) and make page 7 warn when the chosen options exceed them.

**Interplay rules** (shown as findings on page 7 when both sides are chosen)

| Topic | Audio profile | Legacy profile | Rule |
|---|---|---|---|
| Swap tuning | `vm.swappiness=10` | zram wants a higher value | With zram on, use the value S57 recommends. Keep 10 only when RAM is above the measured threshold. |
| PipeWire quantum | 128 at 48 kHz | Weak CPUs cannot sustain it | When both are on, start at a larger quantum (256 or 512; validate and document). |
| Blur and animations | Not affected | Off for reduced-effects users | The adaptive script decides per user at login. |
| Kernel flavour | `preempt=full` or lowlatency | Overhead on old CPUs | Measure boot time and idle load for each; record in the docs. |
| `mitigations=off` | Separate option | Not implied | Independent, default off. |

## 10. Wine Staging, yabridge, iLok

"Support Windows .EXE apps" and "Audio workstation" share **one** Wine install.

**Wine check (first step of Phase 6, before any Wine code or build; then Checkpoint 2).** Most of the evidence was gathered on 2026-12-13 (Appendix B, section B3). Re-check it, add what is missing, and report to the owner:

1. Can wine-staging **5.8** (2020) run on each target release? Evidence so far: it is in neither WineHQ suite (`noble` starts at Staging 9.8, `resolute` at 11.7), so it would be a source build: the `wine-5.8` tag of https://gitlab.winehq.org/wine/wine plus the v5.8 patches of https://gitlab.winehq.org/wine/wine-staging (S32, S53). Still to report: whether that compiles with the release's toolchain, and that yabridge 5.1.1 does not work with it (S54).
2. Which Wine versions does the current yabridge release support (S54)? Evidence so far: 5.1.1 is the latest release; its README says it was tested with Wine Staging 9.21 and does not work with Wine 9.22 or 10.x; the fix for 9.22 and later is in the unreleased changelog only, and its bitbridge does not work with WoW64 builds.
3. Does iLok License Manager work under the candidate Wine versions? It needs PACE's Windows driver and is widely reported not to work under Wine (S55). Nothing found shows otherwise.
4. Is i386 multiarch usable on each release for the packages Wine needs (S11)? Evidence so far: `noble` publishes amd64 and i386, `resolute` publishes amd64 only.

The Wine version is a **parameter** (`wine.version`). The proposal in SC5 is the starting point. If the owner's requested version will not work, stop and show the options (SC5's pick; another version from the suite; a source build of the requested version; omit the feature). Never switch versions silently (rule 7).

**Install** (after the owner picks)

- Wine from the WineHQ apt repository (S52), with its signing key fingerprint pinned, the exact package versions pinned and held, and every version recorded in the manifest. Staging on 24.04 and Stable on 26.04 (SC5). The distro `wine` package is the fallback; a source build (S32, S53) is only an advanced option, pinned to a tag, with a time and disk estimate.
- `winetricks`, and `.exe` and `.msi` file associations. On 24.04 also i386 multiarch (`dpkg --add-architecture i386` in the chroot, with i386 indexes in the locked sources); on 26.04 none (amd64 only).
- **yabridge and `yabridgectl`**, released 5.1.1 only, pinned with sha256 (S54, SC6), for the audio option on 24.04.
- **iLok License Manager** in a Wine prefix. Installers that need a desktop session run **once at first login** through an autostart script, not in the chroot. Do not bundle PACE's installer unless its licence allows it (record in `docs/licences.md`); otherwise the first-login script asks the user for consent and fetches it, or asks the user to supply it, and verifies a pinned sha256 before running anything. Mark iLok **experimental** until it is verified on a booted ISO.

## 11. Compatibility checks (run before the confirmation gate)

1. Each package exists in the selected suite, arch and component. `restricted` and `multiverse` are flagged for redistribution.
2. Simulate dependency resolution inside the extracted root (`apt-get -s install` in the chroot, with the configured sources). Report Conflicts, Breaks, unmet dependencies, virtual packages and alternatives.
3. The ISO's release matches the configured sources. Warn on a mismatch such as mixing another release's suites.
4. **Installer safety:** nothing the installer needs is removed; `install-sources.yaml` stays consistent with the layers; the Snap seed stays intact; `linux-generic` and its headers are present for offline installs (the 26.04 crash noted in the Cubic wiki).
5. **Maintainer scripts in a chroot:** DKMS builds (the running kernel is not the target kernel), services that need a live systemd, writes to `/proc`, `/sys` or `/dev`. Heuristic findings are warnings, not errors.
6. **Penguins' Eggs** (opt-in, SC8): confirm it works on the chosen release (U12). If not, offer a fallback (omit it, or ship as a Flatpak) and say why.
7. **Wine:** the chosen version is available in WineHQ's suite for the release; i386 multiarch exists only on 24.04; yabridge is offered only with the Wine version it was tested with (SC6); the source build (advanced) has a time and disk estimate.
8. **Theme stack:**
   - the ISO has GNOME Shell and a GTK-based desktop;
   - User Themes and Blur my Shell support its Shell version (`metadata.json`), the WhiteSur Shell theme follows SC3, and exactly one dock is enabled (Ubuntu Dock);
   - every chosen WhiteSur option exists in the pinned release;
   - WhiteSur's build dependencies are available in the configured suite.
9. **Audio:** `preempt=full` is supported by the chosen kernel; a lowlatency kernel is offered only as SC9 allows; the group mechanism works; the interplay rules in section 9 are applied; no kernel parameter is set twice.
10. **Legacy:** chosen options against the measured hardware floor; the source ISO's BIOS and UEFI boot setup is preserved; ISO size against common media.
11. **Redistribution:** the licence set of the selected packages and bundled components, and the Ubuntu trademark notice (S41).
12. Estimated image size and build time.
13. **apt safety (SC11):** the resolver does not want to upgrade or remove a held kernel, bootloader, `casper` or installer package, and no selected package needs an architecture or suite the release lacks.

## 12. Error handling (every error: detect, plain message, retry or fallback, log)

- **Network:** DNS, timeouts, 5xx, rate limits. Retries with backoff and jitter and a hard cap, then fall back to cached data and say it is stale.
- **Source integrity:** bad signature, hash mismatch, stale or missing index, an ISO that does not match the signed `SHA256SUMS` or is only partly downloaded, an unexpected `install-sources.yaml` or layer layout. Refuse to use the data.
- **Resolver:** conflicts and unmet dependencies. Show the exact packages and offer to remove or swap.
- **Environment:** missing WSL2, a distro that will not start (E-001), missing build packages, no `/dev/kvm`, low disk or RAM, permission problems. Pre-flight them and give exact fix steps.
- **Build:** a failed stage reports the stage name and the log tail. Builds are **checkpointed and resumable** per stage. **Cancel and failure always unmount the chroot binds before any file is removed**, so cleanup can never delete through a bind-mounted `/dev`, `/proc` or `/sys`; leftover mounts are detected on the next start.
- **Theme:** fetch failure, pinned ref missing upstream, installer failure, extension version mismatch, default not applied. Handle as in section 7.
- **Wine and iLok:** requested version unavailable, repo key mismatch, i386 package missing, installer hash mismatch. Stop and show the options (rule 7).
- **ISO stage:** squashfs or xorriso failure, oversize image, broken boot structure, boot test failure. Verify the ISO and report skipped checks honestly.
- **User input:** invalid names, versions and labels are rejected inline.
- Provide a dry-run mode, structured logs, stable exit codes, and a "copy diagnostics bundle" button with secrets redacted.

## 13. Deliverables

- `features.md`: every feature with an ID (prefixes in section 3), short description, priority, phase and status.
- `development.md` (replaces `development-vib.md`): for each feature ID, how to implement it (scripts, data flow, APIs, edge cases, tests, source IDs), plus "How the remaster pipeline works end to end", based on `docs/cubic-analysis.md`, S39 and S40.
- `docs/decisions.md`: every confirmed or corrected hypothesis, default and design choice, with source ID, URL and date read. Start with the entries in Appendix A.
- `docs/licences.md`: every dependency and bundled component, its licence and what it obliges us to do.
- `docs/cubic-analysis.md` (carried over), `docs/audio-tuning.md`, `docs/legacy-hardware.md`, `docs/test-report.md`.
- `docs/phases/phase-NN-<slug>.md`: one file per phase.
- The app with tests; `engine/`; `Build-Iso.ps1` (thin Windows wrapper over the CLI); a `README.md` and user guide covering prerequisites per host, the options, and troubleshooting.
- Release artifacts (Phase 13): portable single-file Windows exe in a zip, Windows installer, AppImage, `.deb`, checksums.

## 14. Phases

Every phase ends with its phase doc, updated `features.md` statuses, the matching sections of `development.md`, and green CI.

**Each phase doc contains:** Goal; Scope; What's done (checklist); Errors encountered (symptom, cause, fix); Incompatibilities found and the fallback chosen; Open items; Test evidence; Exit criteria.

### Phase 0: Research and feasibility (`phase-00-research`), then CHECKPOINT 1

**Goal:** confirm or correct U1–U14, finish the Cubic analysis on the real ISOs, and prove the whole pipeline by hand before writing product code.

**Read first:** `docs/cubic-analysis.md`, S33, S37–S42, S16–S20, S43–S45, S27–S29, S31, S50.

**Develop:**

- Bring over the starting-state files and update `docs/decisions.md` and `docs/licences.md` as described in "Starting state". Add the wording decision (low audio, legacy hardware) as the first entry.
- An entry for each of U1–U14: confirmed or corrected, with source ID, URL and date read. U11's evidence is gathered (Appendix B) but its decision waits for Checkpoint 2 in Phase 6.
- Close the open checks in `docs/cubic-analysis.md` section 8 on both ISOs (after verifying their sizes and SHA-256 against `SHA256SUMS`): file lists, `install-sources.yaml` format, live-layer duplicates, GNOME Shell versions, `xorriso` reports and boot entries.
- The pipeline decision: which Cubic steps we keep, which we change (no loop mounts, plain chroot, zstd, dict-preserving `install-sources.yaml`, new live-layer step), the rejected options (loop-mounting, `systemd-nspawn`, rebuilding from an OCI image or debootstrap, which would lose Ubuntu's installer layers) and the fallback.
- The theme-stack matrix per ISO: GNOME Shell version, User Themes package, Blur my Shell release, the Ubuntu dock package, WhiteSur tag and the options that release supports, and which Shell versions have a native WhiteSur Shell theme (SC3).
- `docs/licences.md` complete, including Ubuntu redistribution terms (U13).
- A feasibility spike in `spikes/` (shell scripts, not product code), run on Linux and then inside WSL2:
  1. analyze and extract the 24.04 ISO;
  2. in the chroot, install WhiteSur, the extensions and one apt package;
  3. rebuild the squashfs layers and the ISO;
  4. boot it headless in QEMU under SeaBIOS and under OVMF;
  5. read the theme defaults in the live session.
- Record commands, timings, peak disk and peak RAM; they become the preflight thresholds.
- `features.md` with every feature ID, and a `development.md` skeleton with one heading per feature ID plus the "How the remaster pipeline works end to end" section.

**Exit criteria:**

- Every hypothesis except U11 is marked confirmed or corrected with a source.
- The spike produced a booting, themed ISO on Linux (both firmwares), or the blocker is documented with the fallback chosen.
- The WSL2 run of the spike is done, or its blocker (currently E-001) is documented.
- The licence table has no unresolved blocker.
- **Stop and report to the owner. Do not start Phase 1 until they reply.**

### Phase 1: Foundations: host adapters, preflight, engine harness, CI (`phase-01-foundations`)

**Goal:** a skeleton that runs engine scripts in a Linux build environment on both hosts, with CI guarding scope and line endings from day one.

**Read first:** S22, S36, S25; S23 only if U3 chose a rootless sandbox.

**Develop:**

- Keep the Go module and Wails scaffold; remove scaffolding for other host OSes.
- `internal/host`: the `HostAdapter` interface: run a command with streamed output and cancellation, convert paths, the work directory, copy files in and out, capabilities (KVM, nested virtualization, sudo).
- `internal/host/wsl2`: runs through `wsl.exe` in the chosen distro, converts paths with `wslpath`, keeps the work directory on ext4, copies only results to Windows. `internal/host/linuxnative`: same contract, run natively.
- The engine harness in `internal/build`: starts a script, passes the JSON input, parses `STAGE|STATUS|message` lines, guarantees chroot-down on exit.
- `internal/preflight`: every check in section 4, each returning a status and exact fix steps, using the Phase 0 thresholds.
- Reuse `internal/logging` (add the redaction hook) and `internal/exitcode`. `cmd/isobuilder-cli` with `preflight` and a documented table of exit codes.
- CI on `windows-latest` and `ubuntu-latest`: build, unit tests, lint, `shellcheck`, host-scope check, line-ending check, path and case tests, mini-ISO engine tests.

**Tests:** adapter contract tests against both adapters and a fake; path conversion table tests; Windows-hostile name validator tests; host-scope check tests with fixtures that must fail and must pass.

**Exit criteria:** `preflight` gives correct results on both CI hosts. Where a runner lacks WSL2 it reports WSL2 as missing with fix steps, and WSL2-only tests are skipped with a visible reason, not passed. CI is green on both hosts.

### Phase 2: Remaster engine: a no-op remaster that boots (`phase-02-remaster`)

**Goal:** turn a stock ISO into an unmodified-but-rebuilt ISO that boots under BIOS and UEFI, with the layer, boot and checksum handling right, before any customization.

**Read first:** `docs/cubic-analysis.md`, S27, S28, S29, S56, S39, S40.

**Develop:** `00-analyze.sh`, `10-extract.sh`, `20-chroot-up.sh`, `59-chroot-down.sh`, `60-manifest.sh`, `70-boot.sh`, `80-squash.sh`, `90-iso.sh`, `95-verify.sh`, plus `internal/isoinfo` (SHA256SUMS and signature check) and the Go side of the stage graph. Include the layer merge with whiteout handling, the `install-sources.yaml` rewrite that keeps its dict form, the volume-label limit, `md5sum.txt`, and cancel cleanup.

**Tests:** mini-ISO fixture tests on both hosts; a Linux integration build of the real ISOs (nightly or local) that boots in QEMU under SeaBIOS and OVMF; cancel and kill in each stage leaves no mounts behind.

**Exit criteria:** a rebuilt 24.04 and 26.04 ISO boots in both firmwares and starts the installer, or the exact check that could not run is reported.

### Phase 3: Build recipe, project model and confirmation gate (`phase-03-recipe`)

**Goal:** turn a project into a valid `build-recipe.yml` and write it only through the gate.

**Read first:** S33 (UX only), S25.

**Develop:**

- `internal/project`: the versioned project file so a project can be resumed. It holds name, id, version, source ISO and its checksum, ISO label, output folder, sources and selected apps, theme, audio and legacy options, Wine version, extra files and shell steps.
- `internal/recipe`: a typed model of our own schema (it is not Vib's schema); a deterministic generator (stable step order and ids, LF endings, locked sources verbatim); a validator (id charset, version format, label length, Windows-hostile names, locked sources present); an atomic writer (temp file, rename, `.bak`) that refuses to write without a confirmation token. The UI issues the token at the gate; the CLI needs an explicit `--confirm`.
- The overlay-file preview used by page 8.
- Golden recipes in `testdata/golden/`: minimal, full, and invalid inputs that must be rejected.

**Tests:** golden files byte for byte on both hosts; every generated recipe passes the validator; the writer refuses without confirmation.

**Exit criteria:** nothing reaches disk without confirmation, and the recipe matches the wizard input exactly.

### Phase 4: Theme stack (`phase-04-theme`)

**Goal:** every ISO carries the theme stack, pinned, version-matched to the ISO's Shell, and tuned to the user's options (section 7).

**Read first:** S16–S21, S43–S45, S40, and `docs/cubic-analysis.md` sections 3.3 and 4.

**Develop:** `internal/theme` (pins file and loader, options model limited to confirmed options, version matching), `30-theme.sh`, `65-live-layer.sh`, the computed `enabled-extensions`, `/etc/skel` GTK4 config, licence files and manifest entries, build-dependency purge, a cache of fetched sources keyed by SHA, preview assets for page 6.

**Tests:** golden recipes for a pairwise set of option combinations; the generator never emits a bare `git clone --depth=1 <url>` or a branch ref; version-matching table tests, including "no compatible Blur my Shell release" and "a Shell version with no native WhiteSur Shell theme" (SC3); an integration job builds the theme stack into a 24.04 and a 26.04 root and checks files, extension metadata and effective GSettings defaults (nightly or local).

**Exit criteria:** a booted ISO (live session and installed system) shows WhiteSur as the default with the extensions enabled, matching the Shell version, one dock, and every choice traced to S16–S21 and S43–S45 in `docs/decisions.md`.

### Phase 5: Audio and legacy profiles (`phase-05-profiles`)

**Goal:** the audio profile (section 8) and the legacy profile (section 9) are applied, documented and verified.

**Read first:** S46–S51, S57, S50, S28, `docs/cubic-analysis.md` section 3.6.

**Develop:** `internal/audio`, `internal/legacy`, `40-audio.sh`, `45-legacy.sh`, boot-menu parameters in `70-boot.sh`, the adaptive-effects script, rtcqs packaging, compression benchmarks, the interplay rules, `docs/audio-tuning.md`, `docs/legacy-hardware.md`.

**Tests:** golden outputs for each option combination, including both profiles together; static checks inside a booted live session and installed system; QEMU runs with constrained CPU, RAM and no GPU acceleration under both firmwares, with timings recorded.

**Exit criteria:** every applied item has a source and a verified result, every item that could not be verified is listed as `not run`, and the interplay findings fire when expected.

### Phase 6: Wine Staging, yabridge, iLok (`phase-06-wine`), CHECKPOINT 2 after the Wine check

**Goal:** a shared Wine install, with the requested version either proven or replaced by an option the owner picks.

**Read first:** S52–S55, S32, S11.

**Develop:**

1. The **Wine check** (section 10). Write the findings to `docs/decisions.md` and **stop and report to the owner. Do not build anything for Wine until they reply.**
2. After the reply: `internal/wine`, `50-wine.sh`, `55-yabridge-ilok.sh`, the first-login autostart script for iLok, `.exe` and `.msi` associations, i386 multiarch (24.04 only), the `wine.version` parameter end to end.

**Tests:** version-selection table tests; a booted-ISO check of `wine --version`, a sample `.exe`, `yabridgectl status`, and whether iLok License Manager launches.

**Exit criteria:** every Wine claim in the docs rests on a booted-ISO check, and iLok is reported exactly as it behaves.

### Phase 7: Ubuntu package data and search (`phase-07-archive`)

**Goal:** fast, verified, offline-capable search of installable packages from the three locked suites.

**Read first:** S9, S10, S11, S12, S42.

**Develop:** `internal/archive` (fetch `InRelease` and `Packages.xz` for the three suites, all four components, amd64, plus i386 for Wine; verify signatures against the pinned Ubuntu archive keyring and every file against the hashes in `Release`; conditional GET, scheduled refresh, stale marking; a deb822 parser; dpkg version comparison) and `internal/search` (in-memory prefix and fuzzy index, optional trigram index behind a flag). The result model: `stable official`, binary name, version, component, size.

**Tests:** parser tests on real index excerpts; version comparison against dpkg's rules (S10); a tampered index and a bad signature are both rejected; offline search works from the cache; a latency budget, set in `docs/decisions.md`, is tested.

**Exit criteria:** search returns correct installable packages offline, and no unverified data is ever used.

### Phase 8: GitHub apps: search and desktop bundles (`phase-08-github`)

**Goal:** search GitHub, pin selections to a commit, and place the zips on every new user's desktop (section 6).

**Read first:** S13, S14, S15, S26, S30.

**Develop:** `internal/github` (search client with the required headers, API-version fallback, caching, rate-limit handling, optional token in the OS keyring) and `internal/bundle` (download each zip at its SHA, record sha256, enforce the size cap, place in `/etc/skel/Desktop/`, write the manifest, install the first-login fallback script). Warnings for archived repos, repos with no licence and repos over the size cap.

**Tests:** HTTP fixtures for 200, 403, 429 and 5xx; a test that scans all log output for the token; manifest correctness; the fallback script run against a localized desktop folder.

**Exit criteria:** selected repos land pinned and checksummed in the image, and the token never appears outside the keyring.

### Phase 9: Compatibility checker (`phase-09-compat`)

**Goal:** every problem in section 11 is found before the confirmation gate, with a suggested fix.

**Read first:** S10, S11, S16–S19, S31, S32, S40, S52–S55.

**Develop:** `internal/compat` with checks 1–12. Each finding has a severity, the packages or components involved, a plain message, a suggested fix, and a one-click fix where possible. Dependency simulation runs `apt-get -s` in the extracted root with the configured sources. Heuristic findings are warnings, not errors. The size and time estimate uses `Installed-Size`, the ISO size and the Phase 0 timings.

**Tests:** one fixture scenario per check, including a conflicting pair, an unmet dependency, a virtual package, a DKMS package, a suite mismatch, an extension that does not support the ISO's Shell version, a removal that would break the installer, and an audio/legacy interplay case.

**Exit criteria:** every finding has a fix, and errors block the gate.

### Phase 10: Wizard UI (`phase-10-wizard`)

**Goal:** the ten pages of section 5, wired to the engine.

**Read first:** S25, S33 (UX only).

**Develop:** frontend pages 1–10 with Back/Next, validation on each page and resume from the project folder; the shared **Selected apps** box with locked items marked; the theme preview on page 6; the review page with findings and one-click fixes; the gate page (recipe, overlay files, pins, dry-run list, confirmation tick, write); the build page with streamed logs, cancel and resume; the result page; the "copy diagnostics bundle" button; keyboard navigation and labelled controls.

**Tests:** UI tests against a fake engine on both CI hosts, covering the whole page flow, the gate, and resume after closing the app.

**Exit criteria:** a user can go from page 1 to a written `build-recipe.yml` on both hosts, and every page restores after the app restarts.

### Phase 11: Full build and verification (`phase-11-build`)

**Goal:** from a confirmed recipe to a verified ISO on both hosts, for both releases.

**Read first:** S27–S29, S56, `docs/cubic-analysis.md`.

**Develop:**

- `internal/build`: the stage graph: prepare; verify the source ISO; fetch pinned sources; extract; customize (theme, audio, legacy, Wine, apps); live layer; manifest; boot configuration; squashfs; ISO; verify; copy out. Each stage is checkpointed with a hash of its inputs; resume skips completed stages whose inputs are unchanged; cancel runs chroot-down first, then removes labelled temp files.
- `internal/verify`, each check reporting one of `passed`, `failed` or `not run` with the reason:
  - SHA-256 of the ISO and the expected ISO structure;
  - headless QEMU boot under **both** SeaBIOS and OVMF, recording whether KVM, WHPX or software emulation was used, with a clear success signal and a timeout;
  - the installer run and the installed-system boot (U14: automated, or the documented manual checklist, labelled as manual);
  - the theme check, the audio check, the legacy checks, and the Wine checks (section 10).
- Build one ISO from Ubuntu 24.04 LTS and one from 26.04 LTS with all options on, plus a lean legacy build, and test each: live session, installer, installed system. Check `gnome-extensions list --enabled`, the rtcqs output, `wine --version`, a sample `.exe`, `yabridgectl status`, and whether iLok License Manager launches.
- Write the results, failures included, to `docs/test-report.md`. Only call a feature working if you checked it on a booted ISO.

**Tests:** stage-graph unit tests; resume after a kill in each stage; cancel cleanup; a Linux integration build that produces and boots an ISO (nightly or local).

**Exit criteria:** an ISO is built and verified end to end on Linux and inside WSL2, or the exact check that could not run is reported.

### Phase 12: Hardening: errors, fault injection, diagnostics (`phase-12-hardening`)

**Goal:** every error in section 12 is detected, explained, retried or worked around, and logged.

**Read first:** S9, S14, S22.

**Develop:** an error catalogue (code, plain message, fix steps, retry policy); retries with backoff, jitter and a hard cap, and the stale-cache fallback; dry-run mode end to end; the diagnostics bundle with redaction; a fault-injection harness covering network loss, DNS failure, 5xx and rate limits, a bad hash and a bad signature, a partial or wrong source ISO, a full disk, a killed chroot step, a cancelled build with leftover mounts, a theme fetch failure, a pinned ref missing upstream, and an unavailable Wine version.

**Tests:** one fault-injection test per scenario, proving detect, message, retry or fallback, and log. A redaction test runs on a bundle seeded with a fake token.

**Exit criteria:** every scenario has a passing test, and exit codes match the documented table.

### Phase 13: Packaging, release and end-to-end (`phase-13-release`)

**Goal:** installable builds for both hosts, and proof on clean machines.

**Read first:** S25, S34, S35, S36.

**Develop:** Windows portable single-file exe in a zip, plus an installer (S25); Linux AppImage (S34) and `.deb` (S35); SHA-256 checksums for every artifact; a release workflow on both CI hosts; the user guide and final docs; an end-to-end script for a clean Windows 11 machine with WSL2 and a clean Linux machine that runs the wizard, or the CLI with the same project file, through to a verified ISO and records the evidence.

**Exit criteria:** the definition of done (section 15) is met, with evidence in the phase doc.

## 15. Definition of done

- On a clean Windows 11 machine and a clean Linux machine, a user completes the wizard and gets a **bootable ISO** (BIOS and UEFI) with WhiteSur as the default theme and the extensions enabled, built from a stock 24.04 or 26.04 Ubuntu Desktop ISO. The ISO passes the verification in sections 7, 8, 9 and 12, or the user gets a clear report of exactly which check could not run.
- With the audio option on, the booted system shows the real-time configuration in place (rtcqs report, limits, parameters, group). With legacy support on, the ISO boots in a constrained QEMU machine under both firmwares and the adaptive-effects script works.
- `build-recipe.yml` is written only after the confirmation gate and matches the wizard input, theme steps and options included.
- Every Wine, yabridge and iLok claim in the docs rests on a booted-ISO check.
- Every phase has its doc, filled in with real errors and fallbacks, not placeholders.
- Tests run in CI on `windows-latest` and `ubuntu-latest`, and the host-scope check passes.

## Appendix A: How the two prompts were reconciled (seed for `docs/decisions.md`)

Mapping of old section numbers from the Vib prompt: 8 is now 11 (compatibility), 9 is now 12 (errors), 10 is now 13 (deliverables), 11 is now 14 (phases), 12 is now 15 (definition of done). Sections 1 to 7 keep their numbers.

| Topic | Vib prompt | Ubuntu prompt | Resolution and why |
|---|---|---|---|
| Build pipeline | Vib recipe, then an OCI image, then an ISO | Cubic-style remaster of a stock Ubuntu ISO | **Remaster only.** Vib builds images, cannot take a stock Ubuntu ISO, and an image-to-ISO step would lose Ubuntu's installer and layered squashfs. Vib, Vanilla OS, ABRoot, apx and bootc-image-builder are retired. |
| Recipe file | `recipe.yml` in Vib's schema | None | **`build-recipe.yml`** in our own schema, same confirmation gate, plus the overlay-file preview. A Vib-schema file would be misleading. |
| Base system | Vanilla OS (Debian sid), immutable | Ubuntu 24.04 and 26.04, mutable | **Ubuntu.** Immutable-root rules (`lpkg`, FsGuard, `/usr`-only) are dropped. The `/usr` GSettings override stays because it works anywhere. |
| Package sources | Three locked Debian trixie lines | None | **Three locked Ubuntu lines per release.** Debian-only `sources.debian.org` dropped; Ubuntu `InRelease` verified with the Ubuntu keyring. |
| UI stack | Go + Wails, two hosts | .NET 10 WPF, Windows only | **Go + Wails** (rule 1 needs Linux; WPF is Windows-only; Go 1.27.5 is installed and scaffolded; no .NET 10 SDK present). `Build-MacIso.ps1` becomes the thin `Build-Iso.ps1` wrapper. |
| Names | `isobuilder` (D-003) | `MacIsoBuilder.exe`, `Build-MacIso.ps1`, folder `mac-iso-builder` | Working name kept; one place to rename. The empty `mac-iso-builder/` folder is unused. |
| Where Linux work happens | Containers (Podman or Docker) | Bash scripts in WSL2 | **Bash engine scripts** driven by Go. The container runner existed only to run Vib and is dropped; S23 stays optional for a rootless sandbox (U3). |
| Root and mounts | Avoid root and loop mounts | chroot needs root | **No loop mounts** (ISO read with `xorriso`); root only where chroot needs it, asked once with the reason; least-privilege option chosen in U3. |
| chroot method | Not specified | Cubic uses `systemd-nspawn` | **Plain `chroot`** with explicit binds and `policy-rc.d` (works without systemd in WSL). |
| WhiteSur | Locked on, cannot be removed | "Add Apple GTK Theme" checkbox | **Locked on** (rule 2): the product is the WhiteSur builder. Shown checked and disabled. |
| Theme stack | WhiteSur, User Themes, Blur my Shell | Plus icons, cursors, Dash to Dock | **Union, then narrowed by the audit:** icons and cursors added; **Dash to Dock dropped in favour of Ubuntu Dock** (SC2); `enabled-extensions` is computed from Ubuntu's own default. |
| Apple branding | Hide options named after another vendor | No Apple logos or artwork | **Both**, as rule 10. |
| GDM login theme | Opt-in, default off | Apply with `tweaks.sh -g` or explain why not | **Opt-in, off until verified** on a booted ISO of each release; flipped on only with evidence. |
| Defaults | Eggs and Wine on | All checkboxes on | **On by default:** audio, Wine, legacy support; **off by default:** lean build, Penguins' Eggs (SC8), iLok (SC7). |
| Kernel | Hide options that do not work; stock only until verified | `threadirqs`, `preempt=full` or lowlatency | **The ISO's own kernel plus parameters** (SC9); lowlatency not offered on 24.04 and only after a booted-ISO check on 26.04; any real-time kernel hidden unless free to use. |
| Swap tuning | Not covered | `vm.swappiness=10` | **Conflicts with zram** on low-RAM machines; resolved by the interplay rules in section 9. |
| Audio latency vs old CPUs | Not covered | Low quantum | **Larger starting quantum** when legacy support is also on. |
| `mitigations=off` | Not covered | Separate, off by default | Kept; promoted to rule 11. |
| Wine | Packaged Wine default; source build advanced | wine-staging 5.8 requested, check first, never switch silently | **Version is a parameter**; the Wine check precedes any Wine work and ends in Checkpoint 2; rule 7. The audit proposes Staging 9.21 on 24.04 and Stable on 26.04 (SC5); 5.8 is in neither WineHQ suite. |
| iLok | Not covered | Install in a Wine prefix at first login | Kept; installer not bundled unless its licence allows; **off by default**, experimental (SC7). |
| Penguins' Eggs | In every ISO when it works | Not mentioned | **Opt-in, off by default** (SC8): licence is MIT or GPL-2.0, but the engine was just rewritten; off in the lean build. |
| Checkpoints | Ask only if truly blocked | Stop after Phase 1 and after the Wine check | **Both:** stop after Phase 0 and after the Wine check; ask only if blocked elsewhere. |
| CI | Linux integration build nightly | None | Full desktop-ISO builds do not fit hosted runners: CI uses mini-ISO fixtures; real builds run nightly on a larger or self-hosted runner or locally. |
| Reference clones | None | `upstream\` for Cubic, WhiteSur, extensions, yabridge | Kept as gitignored reference only; icon and cursor repos added. |
| Source IDs | S1–S36 | None | S1–S36 keep their numbers; retired ones are marked; new sources start at S37. |
| Hypothesis IDs | H1–H7 | Phase 1 findings | Old H1–H5 and H7 are superseded; H6 stays. New hypotheses are U1–U14. |
| Disk threshold | 60 GiB (D-007) | 40 GB | **60 GiB provisional** (SC14: the 26.04 install source alone is about 8.3 GB uncompressed); both replaced by Phase 0 measurements. |
| Phase structure | Phases 0–10 | Phases 1–7 | **Phases 0–13**, with the remaster engine early so every later phase is verified on a booted ISO. |

## Appendix B: Compatibility and stability audit, read on 2026-12-13 (seed for `docs/decisions.md`)

Everything here was read from real files and pages on that date. Treat it as evidence to **re-check in Phase 0**, not as permanent fact: archives and upstream repos move. Anything not listed as read is in B6.

**B1. Source ISOs (in `daw-iso/isos/`)**

| | 24.04.5.1 | 26.04.1 |
|---|---|---|
| Size in bytes | 6,250,332,160 | 6,482,409,472 |
| SHA-256 | `4da4a0c9035da8e68a59a838674f403f0a54472c78a83b4fb7f78d03588f85a7` | `601e30fbf5d97759367c632e2c33630665039b7e2158fd068403da3ccf1bda1f` |
| Matches the `SHA256SUMS` file shipped beside it | yes | yes |
| Codename and volume label | noble, "Ubuntu 24.04.5 LTS amd64" | resolute, "Ubuntu 26.04.1 LTS amd64" |
| `casper/install-sources.yaml` | a **list** (`ubuntu-desktop-minimal` → `minimal.squashfs`, `ubuntu-desktop` → `minimal.standard.squashfs`, type `fsimage-layered`) | a **version-2 dict**: `kernel` (default `linux-generic-hwe-24.04`, as observed), `sources` with `variations`, including `minimal-enhanced-secureboot` and `enhanced-secureboot` that name a `snapd_system_label` |
| Layers (compressed) | minimal 2.24 GB, standard 0.56 GB, live 1.22 GB | minimal 3.43 GB, standard 0.59 GB, live 0.79 GB, plus `*.enhanced-secureboot.*` layers |
| Install size (uncompressed) | 4.83 GB and 6.52 GB | 6.5 GB and 8.27 GB |
| `casper/SHA256SUMS` and `.gpg` | present | not found |
| Boot menu (`grub.cfg`) | "Try or Install Ubuntu", "Ubuntu (safe graphics)" (`nomodeset`), BIOS-only memtest86+ | the same without a memtest entry |
| Installer | a snap (`ubuntu-desktop-bootstrap`) in the live layer | the same; `casper` 26.04.2 |
| GNOME Shell, GDM | 46.0, 46.2 | 50.1, 50.1 |
| PipeWire, WirePlumber | 1.0.5, 0.4.17 | 1.6.2, 0.5.13 |
| systemd, apt, glib | 255.4, 2.8.3, 2.80 | 259.5, 3.2.0, 2.88 |
| Kernel in the ISO | `linux-generic-hwe-24.04` 7.0.0-31 | 7.0.0-30 (`hwe-24.04` and `hwe-26.04` metapackages) |
| Session | Xorg and Xwayland present | Xwayland only, no Xorg server package found |
| Notable packages | `power-profiles-daemon` 0.21, `rtkit`, `snapd` 2.76.3, `tracker-miner-fs` 3.7.1 | `power-profiles-daemon` 0.30, `sudo-rs` 0.2.13 and `rust-coreutils` 0.8.0 next to `sudo`, `localsearch`/`tinysparql` instead of tracker |
| Ubuntu extensions in the ISO | `gnome-shell-extension-ubuntu-dock` 90ubuntu3, `appindicator` 58, `desktop-icons-ng`, `ubuntu-tiling-assistant`; **no** `gnome-shell-extensions`, user-theme, Blur my Shell or Dash to Dock | one package, `gnome-shell-ubuntu-extensions` 50.26.04.7ubuntu |

The GPG signatures (`SHA256SUMS.gpg`, `casper/SHA256SUMS.gpg`) were **not** verified; only the checksums were.

**B2. Theme and extension sources**

| Item | Finding | Decision |
|---|---|---|
| WhiteSur-gtk-theme | HEAD `d578265`, 2026-09-11; tag `2026-09-10` is `99247ec`. `libs/lib-core.sh` maps Shell 48 or newer to its `48-0` directory, 47 to `47-0`, 46 to `46-0`; with no gnome-shell present it falls back to 48. No GNOME 50 directory. | SC3 |
| Blur my Shell | HEAD metadata: uuid `blur-my-shell@aunetx`, version 78, Shell 46 to 51, schema `org.gnome.shell.extensions.blur-my-shell`. Ubuntu package: absent in `noble` and `resolute`. | SC4 |
| Dash to Dock | HEAD metadata: uuid `dash-to-dock@micxgx.gmail.com`, version 111, Shell 45 to 51. Ubuntu package `gnome-shell-extension-dashtodock`: absent in both suites. Ubuntu Dock is a fork already in the ISO. | SC2 |
| User Themes | `gnome-shell-extension-user-theme`: absent in `noble`, 50.0-1 in `resolute`. `gnome-shell-extensions`: 46.1-2 in `noble`, 50.0-1 in `resolute`. | SC4 |

**B3. Wine, yabridge, iLok** (WineHQ repo at `dl.winehq.org`, yabridge README and releases page)

- Suites include `noble`, `resolute` and `stonking`. `noble`: amd64 and i386; `wine-staging` from 9.8 to 12.0~rc2, including `9.21~noble-1` and 9.22; `winehq-stable` 10.0.0.0 and 11.0.0.0; split packages `wine-staging-amd64` and others exist. `resolute`: **amd64 only**; `wine-staging` only 11.7 to 12.0~rc2; `winehq-stable` 11.0.0.0~resolute-1; no `-amd64` split packages.
- Wine **5.8** is in neither suite.
- yabridge: latest release 5.1.1. Its README says it was tested with Wine Staging 9.21, that Wine 9.22 and 10.x do not work with 5.1.1 or below, that the fix is only in the unreleased changelog, that its bitbridge does not work with Wine's WoW64 build mode, and it documents `apt install winehq-staging=<version>~<codename>` plus `apt-mark hold`.
- iLok under Wine: no support statement in yabridge's README; nothing found that shows it working.

**B4. Penguins' Eggs.** README: the third complete rewrite, now pure Go with no external dependencies (this replaces the earlier assumption that it is a Node.js tool). Latest release `v26.12.12`, 2026-12-12. `LICENSE`: MIT or GPL-2.0, your choice. Its README names Ubuntu support, but it was not run on either ISO.

**B5. Kernel and audio packages**

- `linux-lowlatency`: in `noble` a separate kernel (6.8.0-147, updates 6.8.0-149), older than the ISO's 7.0 HWE kernel. In `resolute` version 7.0.0-42.42, described as the generic kernel and headers with a lowlatency boot configuration, source `linux-meta`.
- `rtirq-init`: `noble` 20150216-3 (a 2015 snapshot).

**B6. Not verified: confirm in Phase 0 or the phase that needs it**

`sassc`, `libglib2.0-dev-bin` and `libxml2-utils` (WhiteSur build dependencies) in both suites; `winetricks` and the distro `wine` package; `pipewire-jack`; the zram packages; `linux-lowlatency-hwe-24.04`; `rtirq-init` in `resolute`; the Ubuntu Dock's schema id and Ubuntu's default `enabled-extensions` (needed for SC2); whether `nomodeset` does anything on 26.04's Wayland-only session; that `power-profiles-daemon` can set a CPU governor from a boot-time unit; whether Canonical's snapshot service covers `noble` and `resolute` (SC11); whether Penguins' Eggs runs on either ISO; the GPG signatures on the ISOs' checksum files.

**B7. Incompatibilities found, and what resolved each**

| Found | Why it breaks or is risky | Resolved by |
|---|---|---|
| Wine 5.8 requested | In neither WineHQ suite; yabridge 5.1.1 cannot run it either. | SC5, rule 7 |
| Wine and yabridge on 26.04 | `resolute` has only Staging 11.7 or newer, and yabridge 5.1.1 fails with Wine 9.22 or newer. | SC5, SC6 |
| i386 multiarch assumed on both releases | WineHQ publishes no i386 for `resolute`. | SC5 |
| Dash to Dock next to Ubuntu Dock | Same code lineage, likely the same schema id; not packaged in Ubuntu, so it needs a pin and a build. | SC2 |
| WhiteSur Shell theme on Shell 50 | Upstream has no directory newer than `48-0`. | SC3 |
| Blur my Shell as an apt package | Not in `noble` or `resolute`. | SC4 |
| User Themes from `gnome-shell-extensions` on 24.04 | The only `noble` package that carries it also installs other extensions. | SC4 |
| `linux-lowlatency` on 24.04 | A separate 6.8 kernel, older than the ISO's 7.0 HWE kernel. | SC9 |
| `install-sources.yaml` assumed to be one format | A list on 24.04, a version-2 dict with `variations` on 26.04. | SC10 |
| Modified layers with the `enhanced-secureboot` variations | Their snapd system label no longer matches the layers. | SC10 |
| Stale `casper/SHA256SUMS` and `.gpg` after a rebuild | Checksums would no longer match; the signature cannot be recreated. | SC10 |
| Penguins' Eggs licence unread, and assumed Node.js | Licence is MIT or GPL-2.0; it is now Go and very new. | SC8 |
| One WirePlumber config for both releases | 0.4.17 and 0.5.13 use different config formats. | SC12 |
| chroot scripts written for GNU tools | 26.04 ships `sudo-rs` and `rust-coreutils`. | SC12 |
| 40 GiB disk threshold | Too tight for 26.04.1 (about 8.3 GB install source plus the extracted trees, new squashfs and output ISO). | SC14 |
| A "safe graphics" fallback assumed on every release | 26.04 appears to have no Xorg; `nomodeset` is unverified there. | SC13 |
