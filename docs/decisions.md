# Decisions

Every confirmed or corrected hypothesis, default and design choice. Each entry cites the source ID from
`optimized-prompt.md` section 1, the URL actually read, and the date it was read.

Status values: **confirmed**, **corrected**, **decided**, **open** (needs a later phase or a booted-ISO check),
**superseded** (kept so old citations resolve; never deleted).

Order: W (wording), U1–U14 (Ubuntu remaster hypotheses, brief section 2), SC notes, P0 (Phase 0 findings),
E-003, then the earlier H, D and E entries from the Vib-based build.

## W-001 Wording in the brief — decided (owner may correct)

- "Low audio" is read as **low-latency audio** (the audio-workstation profile, brief section 8).
- "Legacy hardware" is read as **older x86-64 PCs** (BIOS and UEFI, little RAM, no GPU acceleration; section 9).
- Source: `optimized-prompt.md` "Role and goal", read 2026-12-13. If either reading is wrong, the profile it names changes; nothing else does.

## Status of the earlier entries

Superseded by the Ubuntu remaster pipeline on 2026-12-13 (kept below, never deleted): H1, H2, H3, H4, H5, H7, D-002, D-005, D-006.
Still valid: H6 (theme facts, re-checked in P0-05), D-001 (Go 1.27.5 + Wails v2.17.2), D-003 (working name), D-004 (a git commit SHA stands in for sha256 on git sources), E-001, E-002.

---

## Hypotheses U1–U14 (brief section 2)

Evidence for every "observed" item comes from the Phase 0 spike run on 2026-12-13 against
`ubuntu-24.04.5.1-desktop-amd64.iso` (SHA-256 `4da4a0c9…f85a7`, signature checked, see P0-01), unless it names another source.
Spike output: `docs/test-report.md`. 26.04 facts come from the earlier `isoprobe` run (Appendix B of the brief) and the `resolute` archive indexes read 2026-12-13; **the 26.04 ISO was not rebuilt or booted in this session**.

### U1. ISO layout — confirmed for 24.04, corrected in one point
- `casper/` holds the layered squashfs: `minimal`, `minimal.standard`, `minimal.standard.live`, plus **per-language layers** `minimal[.standard].{de,en,es,fr,it,pt,ru,zh,no-languages}.squashfs`. `install-sources.yaml` is a **list** with two sources (`ubuntu-desktop-minimal` → `minimal.squashfs`, default; `ubuntu-desktop` → `minimal.standard.squashfs`), both `type: fsimage-layered`, `locale_support: langpack`, with `preinstalled_langs`.
- **Correction (new):** the language layers are not optional extras. Subiquity installs `<path>.<lang>.squashfs` (or `.no-languages`) on top of the chosen source whenever `preinstalled_langs` is set (S40 `subiquity/models/source.py`, commit `cc0fea2`, read 2026-12-13). Each language layer carries its own `var/lib/dpkg/status` and `usr/share/glib-2.0/schemas/gschemas.compiled` (and whiteouts that remove other languages), so **an installed system would lose every package and GSettings default we add** unless those layers are rebuilt or dropped.
- Decision (spike, carried to Phase 2): the single merged source (SC10) drops the language layers and `preinstalled_langs`; Subiquity then uses the path as is. `locale_support: langpack` stays, so non-preinstalled languages behave as they already do on the stock ISO (packs fetched at install time). Consequence for the owner: offline installs in a language other than English get no language packs. Alternative for Phase 2: rebuild each language layer's derived files instead (more work, keeps offline languages).
- 26.04: version-2 dict with `kernel`, `sources`, `variations` (incl. `enhanced-secureboot`) — from Appendix B, not re-run here.

### U2. Boot structure — confirmed (24.04)
- Replaying `xorriso -report_el_torito as_mkisofs` (which already includes the system-area options) with `-r -iso-level 3` reproduces the boot setup: the report of the rebuilt ISO differs from the source only in the file name and the offsets of the appended EFI partition (S27). BIOS (`boot/grub/i386-pc/eltorito.img`, GRUB2 MBR) and UEFI (appended GPT partition 2, type `28732ac1…`) both kept.
- Kernel command lines live in `boot/grub/grub.cfg` (two entries: normal, safe graphics with `nomodeset`) and `boot/grub/loopback.cfg` (same two, with `iso-scan/filename`). Memtest is BIOS-only.

### U3. Privilege — partly confirmed
- The spike ran as root: plain `chroot` with explicit binds and `policy-rc.d`, merge of overlay whiteouts and xattrs, `mksquashfs -xattrs`. Root is needed for the chroot and for writing ownership, device nodes and `trusted.*` xattrs. The ISO was read with `xorriso -osirrox`, never loop-mounted.
- **Open:** user-namespace chroot (`unshare`) and rootless Podman were not tested; WSL2 not tested (E-001). Default stays `sudo`, asked once with the reason.
- **WSL2 (2026-12-15):** in the owner's WSL distro the default user's `sudo` needs a password (`sudo -n true`: "interactive authentication is required"); the app must never type it. `wsl.exe -d <distro> -u root` gives root without a password and is how the spike ran there. So on the Windows host the WSL2 adapter runs the chroot steps as root through `-u root` (`internal/host/wsl2/wsl2.go`); on native Linux the app asks once for `sudo` (or `pkexec`) and says why. `unshare` and rootless Podman are not tested yet.

### U4. Kernel and installer — confirmed and corrected
- The merged root (`minimal` + `minimal.standard`) has **no kernel**; the kernel (`7.0.0-31-generic`) is only in the live layer. The installer installs the kernel named in the live layer's `/etc/subiquity/kernel-meta-package` (`linux-generic-hwe-24.04`) from the ISO's own apt pool (`/dists/noble`, `/pool`). Kernel packages installed into our chroot therefore do **not** reach the installed system.
- **Correction to SC9:** `noble` also has `linux-lowlatency-hwe-24.04` 7.0.0-44.44~24.04.1 (source `linux-meta-hwe-7.0`): "generic Linux kernel and headers with lowlatency boot configuration" — the same model as `resolute`. Its `lowlatency-kernel` 1.3~24.04.1 package only adds `/etc/default/grub.d/99-lowlatency.cfg` with `preempt=full rcu_nocbs=all`. Source: S42 noble-updates index via apt, read 2026-12-13.
- That also confirms that Ubuntu's generic kernel accepts `preempt=full` (Canonical ships it as the lowlatency configuration) and that Ubuntu reads `/etc/default/grub.d/*.cfg`. `CONFIG_PREEMPT_DYNAMIC` itself is to be read from `boot/config-7.0.0-31-generic` in the live layer in Phase 5.
- Real-time kernel: not checked (needs an Ubuntu Pro statement). Hidden until shown free.

### U5. Desktop — confirmed, one correction
- GNOME Shell 46.0 (`46.0-0ubuntu6~24.04.14`), GDM 46.2, Xorg `xserver-xorg-core` 21.1.12 present.
- **Dock schema id:** Ubuntu Dock (`ubuntu-dock@ubuntu.com`) uses **`org.gnome.shell.extensions.dash-to-dock`**, with Ubuntu's defaults in `10_ubuntu-dock.gschema.override` under the desktop-specific section `[…:ubuntu]`. A second Dash to Dock would share that schema id: SC2 confirmed.
- **Correction:** Ubuntu's default extensions are not a GSettings default. They are `enabledExtensions` in the session-mode file `/usr/share/gnome-shell/modes/ubuntu.json`: `ubuntu-dock@ubuntu.com`, `ubuntu-appindicators@ubuntu.com`, `ding@rastersoft.com`, `tiling-assistant@ubuntu.com`. Our computed `enabled-extensions` reads that list and adds User Themes and Blur my Shell.
- Extension support: Ubuntu's four extensions list Shell 45–46; Blur my Shell v78 lists 46–51; User Themes from `gnome-shell-extensions` 46.1-2 matches 46.

### U6. Live layer — confirmed: a live-layer step is needed
- `minimal.standard.live` contains its own `var/lib/dpkg/status`, `usr/share/glib-2.0/schemas/gschemas.compiled`, `etc/default/grub`, `etc/casper.conf`, and the kernel. It does **not** contain `/etc/dconf`, `/etc/skel` or `usr/share/gnome-shell/extensions`.
- casper builds the live session from `LAYERFS_PATH=minimal.standard.live.squashfs` (initrd `conf/conf.d/default-layer.conf`) and stacks every parent layer by stripping suffixes, so language layers are not used in the live session.
- Spike approach (`65-live-layer.sh` in the product): recompile `gschemas.compiled` from the union of root and live schemas into the live layer, and merge the dpkg status (customized root + live-only stanzas).

### U7. Users and groups — corrected; mechanism open
- Live user: casper's `25adduser` runs `user-setup`, which adds the user to the groups in the debconf value `passwd/user-default-groups` (default `adm cdrom dip lpadmin plugdev sambashare debian-tor libvirtd users`). **No `audio`.** A preseeded value on the ISO (or in the live layer's debconf) can add it.
- Installed user: Subiquity takes its default groups from the `users-and-groups` resource inside its snap (`adm cdrom dip lpadmin plugdev sambashare debian-tor libvirtd users lxd`, filtered to groups that exist). **No `audio`**, and the snap cannot be edited.
- Proposal for Phase 5: live user via the debconf default; installed users via a first-boot/first-login unit that adds members of `sudo` to `audio`, or `pam_group`. To be tested on an installed system. Alternative: write the real-time limits for `@users` as well; decision deferred to Phase 5.

### U8. Snaps — observed
- Live layer seed: `core22`, `ubuntu-desktop-bootstrap` (the installer). Root seed: `bare`, `core24`, `firefox`, `firmware-updater`, `gnome-46-2404`, `gtk-common-themes`, `mesa-2404`, `snap-store`, `snapd-desktop-integration`, `snapd`, `thunderbird`. The installer snap must stay; the rest are removal candidates (removal only, never adding snaps). Removal safety is checked in Phase 9.

### U9. Legacy baselines — partly measured
- Boot measured in QEMU **software emulation** (no KVM in this cloud session), 4 vCPUs, 4 GiB RAM, an x86-64-v2 CPU model: about 8.5 minutes to the marker under both firmwares (P0-12). The live session runs on that CPU level, which is a first data point for the CPU baseline. RAM floor, CPU baseline and constrained runs are **not run** yet (Phase 5).
- Rebuilt ISO is 6.15 GB (6,147,835,904 bytes): no single-layer DVD.

### U10. Theme install — confirmed, two corrections
- Non-interactive system-wide install in a chroot works at tag `2026-09-10`: `install.sh -d /usr/share/themes -c light -c dark -o normal --silent-mode --shell -i simple` (`--shell` consumes the arguments after it, so it goes last). With Shell 46 the installer picks its native `46-0` Shell theme (SC3).
- **Correction:** the installer needs `USER`/`LOGNAME` set: it derives `MY_HOME` from `getent passwd "$USER"`, which exits 2 in a clean `env -i` chroot and aborts the install.
- **Correction:** `-l` (libadwaita) **refuses to run as root** ("Do not run '--libadwaita' option with sudo!"). The spike runs it as `nobody` with a throwaway `HOME` and copies `~/.config/gtk-4.0` to `/etc/skel/.config/gtk-4.0`.
- **New finding (rule 10):** the installer's default Activities icon (`ICON_VARIANTS[0]`) is another vendor's logo; the generator must always pass a neutral `--shell -i` value (`simple` in the spike). Every other value names an OS or distro; only `simple` and `gnome` are neutral.
- **New finding:** the installer also installs a `gnome-theme-switcher` app to `/usr/bin` and a `.desktop` file. Keep or remove: owner's call (recorded as open).
- Installing the build dependencies **upgraded** five packages already in the image (`libglib2.0-0t64`, `libglib2.0-bin`, `libglib2.0-data`, `gir1.2-glib-2.0`, `libxml2`) because the ISO is older than `noble-updates`. That conflicts with SC11's "no upgrade" spirit; see P0-08.
- GSettings precedence: Ubuntu sets `gtk-theme`, `icon-theme`, `cursor-theme` and the dock in `[schema:ubuntu]` sections. A desktop-specific section wins over a plain one in the Ubuntu session (S20), so the override sets every key in both a plain and a `:ubuntu` section, in `99_<os-id>.gschema.override` (sorts after `10_*`). Effective values are read in the booted image (P0-12).
- GDM theming (`tweaks.sh -g`) not tried: stays opt-in and off.

### U11. Wine, yabridge, iLok — evidence re-checked, decision waits for Checkpoint 2
- yabridge tags: latest `5.1.1` = `1f0ef8266660028ba97401c4f9c6da31bb97ff2b`; release tarball `yabridge-5.1.1.tar.gz` sha256 `d11f0307412b5566b09a75ed4aa191266db56d22f4de4d20e4fbde6296cd1a47`. **Nuance:** the README *at the 5.1.1 tag* says "tested … using Wine Staging 9.19"; the README on `master` says 9.21 and that 9.22 and 10.x do not work with 5.1.1. The Wine 9.22 fix is under "Unreleased" in the changelog. Source S54, read 2026-12-13.
- WineHQ's repository (`dl.winehq.org`) is blocked by this session's network policy: WineHQ suite contents were **not** re-checked here (Appendix B3 stands).
- Ubuntu's own `wine`: 9.0~repack-4build3 in `noble`, 10.0~repack-12ubuntu1 in `resolute`; `winetricks` 20240105-2 / 20250102-1build1.

### U12. Penguins' Eggs — re-checked
- Tags: latest `v26.12.12` = `c635c0b8e0d7c102721431c36fbf893aca8023ab` (S31, read 2026-12-13). Not run on either ISO: still open.

### U13. Redistribution — open
- S41 not re-read this session (`ubuntu.com` is outside the session's network allowlist). The wizard notice text stays a Phase 10 item.

### U14. Install automation — open
- Not attempted. The spike boots the live session only; the installed-system check is reported as `not run`.

---

## Stable choices SC1–SC14

Adopted as written in the brief, with these Phase 0 notes:
- **SC2** confirmed (U5: shared schema id `org.gnome.shell.extensions.dash-to-dock`).
- **SC3** confirmed for 24.04 (Shell 46 → native `46-0`). 26.04 not re-run.
- **SC4** confirmed for 24.04: User Themes comes from `gnome-shell-extensions` 46.1-2 (which also installs 12 other extensions, none enabled). Blur my Shell v78 from the upstream release asset, sha256 `b8d48caf…050fa`.
- **SC9** corrected (U4): `linux-lowlatency-hwe-24.04` exists and is the same 7.0 kernel plus `preempt=full rcu_nocbs=all`. Proposal for the owner: offer it on 24.04 too, under the same rule as 26.04 (only after a booted-ISO check, never duplicating its parameters). Because the installer installs the kernel from the ISO pool (U4), choosing it would also mean adding it to the pool or to the installer's kernel setting: Phase 5.
- **SC10** extended (U1): also drop the language layers and `preinstalled_langs`.
- **SC11** needs a decision (P0-08).
- **SC14** measured: peak work tree 20 GB for 24.04 plus the 6.25 GB source ISO (P0-12). 60 GiB stays as the threshold until 26.04 is measured.

---

## Phase 0 findings

### P0-01 Source ISO check — passed
`ubuntu-24.04.5.1-desktop-amd64.iso` downloaded from https://releases.ubuntu.com/24.04.5.1/ (S38) on 2026-12-13: 6,250,332,160 bytes, SHA-256 `4da4a0c9035da8e68a59a838674f403f0a54472c78a83b4fb7f78d03588f85a7` matches `SHA256SUMS`, and `SHA256SUMS.gpg` verifies with `gpgv` against `/usr/share/keyrings/ubuntu-archive-keyring.gpg` (key `843938DF228D22F7B3742BC0D94AA3F0EFE21092`, "Ubuntu CD Image Automatic Signing Key (2012)"). This closes the B6 item "GPG signatures not checked" for 24.04.

### P0-02 Pipeline decision — decided
Kept from Cubic (S37 via the old analysis, S39): template from the `xorriso` report; merge `minimal` + `minimal.standard`; `minimal.standard.squashfs` as a symlink to the merged layer; one install source; recompute checksums; `xorriso -as mkisofs`.
Changed: no loop mounts (`xorriso -osirrox` + `unsquashfs`); plain `chroot` instead of `systemd-nspawn`; zstd instead of gzip; `install-sources.yaml` keeps its form (list or dict); a live-layer step (U6); language layers dropped (U1); `casper/SHA256SUMS` regenerated, `.gpg` dropped.
Rejected: loop mounting; `systemd-nspawn` (needs systemd as PID 1, not given in WSL); rebuilding from debootstrap or an OCI image (loses the installer layers and the ISO pool). Fallback if the merged single source fails in Phase 2: keep both sources and rebuild each language layer's derived files.

### P0-03 Overlay whiteouts — confirmed
`minimal.standard` has 5 whiteouts (character devices 0:0, e.g. stale `swcatalog` files); no opaque directories. `minimal.standard.live` has 2; the `en` language layer has 4,991. Stock layers use xz with 128 KiB blocks.

### P0-04 Apt sources — confirmed
24.04 ships deb822 `/etc/apt/sources.list.d/ubuntu.sources` (`noble noble-updates noble-backports`, `noble-security`, all four components, `Signed-By: /usr/share/keyrings/ubuntu-archive-keyring.gpg`) and a comment-only `sources.list`. The three locked lines of section 5 are written in deb822 form; `noble-backports` is in the stock file but not in the locked list (owner: keep or drop?).

### P0-05 Theme pins re-checked (S16, S43, S44, S17)
- WhiteSur-gtk-theme: no newer tag than `2026-09-10` (`99247ecd…`); HEAD `d5782652d412137e26fb8ff55b55a5572e4c6995`. Licence MIT.
- WhiteSur-icon-theme: tag `2026-09-10` = `73d8040da51a9ed74e47c7366e7e9ff437601a5c` (also HEAD). Licence **GPL-3.0** (`COPYING`).
- WhiteSur-cursors: **no tags**; pinned to commit `e190baf618ed95ee217d2fd45589bd309b37672b` (2025-04-05). Licence **GPL-3.0** (`LICENSE`).
- Blur my Shell: tag `v78` = `66c7e7a282f6cbee7b3d36004a7aca91d8ce35af`; release asset `blur-my-shell@aunetx.shell-extension.zip` sha256 `b8d48cafae520c13ccb5a1648024db1b539aa35573f22074b682676375b050fa`; `metadata.json` version 78, Shell 46–51.

### P0-06 rtcqs moved — source link change
`github.com/autostatic/rtcqs` no longer resolves. PyPI points to https://codeberg.org/rtcqs/rtcqs. Latest release 0.6.7, MIT; sdist `rtcqs-0.6.7.tar.gz` sha256 `8561b27a45491563fb47e0fcd26fbba2a5d3241fde125269202cad4c9a680bce`, wheel sha256 `5ed97e28c23f9499374a1706d306c91d8173faf1f0e3954c2d7e2e9659dcf2dc` (https://pypi.org/pypi/rtcqs/json, 2026-12-13). S49 now means the Codeberg repo; pin the PyPI sdist by sha256.

### P0-07 Package availability (B6 items) — read 2026-12-13
| Package | noble (via apt, -updates) | resolute (release index) |
|---|---|---|
| sassc | 3.6.1+20201027-2 | 3.6.1+20201027-2build1 |
| libglib2.0-dev-bin | 2.80.0-6ubuntu3.10 | 2.88.0-1 |
| libxml2-utils | 2.9.14+dfsg-1.3ubuntu3.10 | 2.15.2+dfsg-0.1 |
| winetricks | 20240105-2 | 20250102-1build1 |
| wine (distro) | 9.0~repack-4build3 | 10.0~repack-12ubuntu1 |
| pipewire-jack | 1.0.5-1ubuntu3.3 | 1.6.2-1ubuntu1 |
| zram-tools | 0.3.3.1-1.1 | 0.3.7-1build1 |
| systemd-zram-generator | 1.1.2-3 | 1.2.1-2 |
| linux-lowlatency-hwe-24.04 | 7.0.0-44.44~24.04.1 | — |
| linux-lowlatency | 6.8 series (Appendix B5) | 7.0.0-14.14 |
| rtirq-init | 20150216-3 | 20150216-3build1 |
| gnome-shell-extensions | 46.1-2 | 50.0-1 |
| gnome-shell-extension-user-theme | absent | 50.0-1 |
The `resolute` `InRelease` lists i386 among its architectures (Ubuntu's partial i386 set); WineHQ's lack of i386 for `resolute` (SC5) is unchanged.

### P0-08 apt safety vs build dependencies — open, owner decision
Installing WhiteSur's build dependencies pulled newer `libglib2.0*`, `gir1.2-glib-2.0` and `libxml2` from `noble-updates` (P0-10 / U10). Options: (a) accept upgrades of non-held packages and record them in the manifest (simplest; the installed system gets them anyway on first update); (b) build the theme outside the image (in the build environment or a throwaway chroot) and copy only the output in, so the image keeps its stock versions; (c) pin to a dated snapshot matching the ISO (SC11; `snapshot.ubuntu.com` not reachable from this session). Recommendation: (b), because it also removes the purge step.

### P0-09 install-sources.yaml rewrite (24.04) — done in the spike
One source `ubuntu-desktop`, `default: true`, `path: minimal.standard.squashfs`, `size` = bytes of the merged root, no `preinstalled_langs`, list form kept. Whether the installer accepts it is **not run** (U14).

### P0-10 Effective defaults (spike override) — see P0-12
Override `99_isobuilder.gschema.override`: GTK `WhiteSur-Dark`, icons `WhiteSur-dark`, cursors `WhiteSur-cursors`, `color-scheme='prefer-dark'`, User Themes `WhiteSur-Dark`, buttons `close,minimize,maximize:`, `enabled-extensions` = Ubuntu's four + User Themes + Blur my Shell, dock `BOTTOM`, `extend-height=false`, `dock-fixed=false`, `intellihide=true`, `dash-max-icon-size=48`, `transparency-mode='DYNAMIC'` (all keys confirmed in the installed `org.gnome.shell.extensions.dash-to-dock` schema; `glib-compile-schemas --strict` passed). Wallpaper: not set (no licensed asset free of other vendors' marks chosen yet, rule 10).

### P0-11 Go toolchain and earlier code — reused
The `old-build/` Go module builds and tests with Go 1.27.5 on Linux (`GOTOOLCHAIN=go1.27.5` from proxy.golang.org). Retired: `internal/runner` (Podman/Docker runner) and the preflight checks `PF-ENGINE` and `PF-VIB`; `PF-ISO-TOOLS` now checks `xorriso`, `unsquashfs`, `mksquashfs`, `gpgv`; `PF-NET` resolves `archive.ubuntu.com`. The host-scope check skips `old-build/`, `upstream/`, `isos/` and `work/`, and allows the brief's own rule-10 sentences.

### P0-12 Spike measurements (run 3) — recorded
Machine: cloud Linux container, Ubuntu 24.04, 4 vCPUs, 15 GiB RAM, no `/dev/kvm`. Verify 13 s; extract and merge 95 s;
chroot customization 32 s (network-bound); `mksquashfs` zstd of the 6.6 GB root 141 s (→ 2.86 GB), live layer 34 s;
`xorriso` 18 s; about 6.5 minutes in all. Peak work tree 20 GB plus the 6.25 GB source ISO. Boot to the marker
under software emulation: SeaBIOS 511 s, OVMF 501 s. Details: `docs/test-report.md`.

### P0-13 What the booted checks found — fixed in the spike
- WhiteSur's libadwaita files are absolute symlinks into the build user's home; copied to `/etc/skel` they dangle. Relink to the sibling file (THM-10).
- Blur my Shell's release zip has no compiled schema in its own `schemas/` directory, and the extension reads that directory first: it failed to enable. Compile there too (THM-07).
- A boot-to-marker check alone is not enough: run 1 "passed" while the session had crashed. The marker unit now copies the Shell journal, and the theme check fails on crashes and extension errors; screenshots are kept.
- QEMU `-cpu max` under software emulation makes Mesa's llvmpipe segfault and GNOME Shell crash — the stock ISO too (control boot). Boot tests use an x86-64-v2 CPU model (`qemu64,+ssse3,+sse4.1,+sse4.2,+popcnt,+cx16`); with it the session starts cleanly under both firmwares.

---

## Checkpoint 1 outcome (2026-12-13)

The owner replied "Continue with phases left to build" without answering the seven Checkpoint 1 questions. Each question gets the default below. Every default is a recipe option or a single file, so the owner can change it later without a rebuild of the app.

### C1-1 Language packs — default: drop
The per-language layers are removed and `install-sources.yaml` lists one merged source without `preinstalled_langs` (U1, SC10). Offline installs in other languages get no language packs; the installer fetches them when online. Recipe key: `iso.language_layers: drop` (the only value implemented).

### C1-2 Theme build dependencies — default: build outside the image (P0-08 option b)
WhiteSur GTK, icons and cursors are built in the **build environment** into a staging tree and copied into the root. `sassc`, `libglib2.0-dev-bin` and `libxml2-utils` are build-environment requirements (preflight PF-THEME-TOOLS), so the image keeps its stock `libglib2.0*` and `libxml2` and no purge step is needed. The libadwaita (`-l`) output is written with `HOME` pointing at the staged `/etc/skel`.

### C1-3 Lowlatency kernel on 24.04 — default: not offered
SC9 stays as written: the ISO's own kernel plus `threadirqs preempt=full` (its config has `CONFIG_PREEMPT_DYNAMIC=y` and `CONFIG_IRQ_FORCED_THREADING=y`, read from `/boot/config-7.0.0-31-generic` in the live layer). `linux-lowlatency-hwe-24.04` 7.0.0-44 exists (SC9 correction) but has had no booted-ISO check, so the option is shown disabled with that reason.

### C1-4 `gnome-theme-switcher` — default: removed
WhiteSur's installer is run outside the image (C1-2), so nothing it adds besides the theme files reaches the image. Recipe key `theme.keep_theme_switcher` is not offered.

### C1-5 `noble-backports` — default: kept as Ubuntu ships it
The engine does not edit the stock `ubuntu.sources`; the three locked lines are what the build itself installs from. The wizard shows `<suite>-backports` as "stock, kept". Changing this is one line in `engine/20-chroot-up.sh`.

### C1-6 Audio group — default: system unit adds admin users to `audio`
`isobuilder-audio-group.service` (oneshot, every boot, before the display manager) adds each member of `sudo` with UID ≥ 1000 to `audio`. This covers the live user (casper puts it in `sudo`) and the first installed user (subiquity's `users-and-groups` includes `sudo`). Limits stay on `@audio` only. Live session of product build 3 (2026-12-13, serial check): the live user is in `audio`, rtprio 95, memlock unlimited — passed. This does not separate the unit's effect from casper's own group list. Installed-system check: not run (U14).

### C1-7 E-001 — no action
No elevated command is run on the owner's machine. The WSL2 checks stay **not run**.

### C1-8 Checkpoint 2 (Phase 6 Wine check)
The owner's instruction was to continue with every remaining phase and stop only for real blockers. The Wine check is re-done and written to `docs/phases/phase-06-wine.md`; the SC5 proposal (Staging 9.21 on 24.04, Stable 11.0 on 26.04, held) is used as the default `wine.version` and listed in the PR so the owner can change it. Wine 5.8 is not available in either suite; it is accepted only as an explicit source-build option (rule 7: never swapped silently).

## Phases 1–13 decisions (2026-12-13)

### D-008 rtcqs: command line only
rtcqs 0.6.7's GUI needs FreeSimpleGUI, which Ubuntu does not package (S49, PyPI page read 2026-12-13). The image ships `/usr/local/bin/rtcqs` (CLI) and a launcher that runs it in a terminal. The GUI is not shipped.

### D-009 inotify sysctl not applied
The linuxaudio.org system-configuration page (S46) gives no inotify value, and S47 (Arch wiki) could not be read (bot wall, E-002). No value is invented, so no inotify sysctl is written.

### D-010 Swappiness with zram
With zram active the swap device is RAM, so the zram unit sets `vm.swappiness=100`; without zram, the audio profile's `vm.swappiness=10` (S46) applies. Checked in build 3: no zram in a 6 GiB VM (limit 4096 MiB), swappiness 10.

### D-011 WhiteSur installer runs as `nobody`, without `--silent-mode`
`--silent-mode` requires root in the pinned WhiteSur release; as root the installer would also place `gnome-theme-switcher` in the host's `/usr/bin`. The installer runs as `nobody` through `setpriv`, with `TERM=xterm`, stdin `/dev/null` and a 20-minute timeout, into a staging directory that is copied into the image. The Shell background is `-b blank` (no vendor wallpaper).

### D-012 Package search latency budget
Search answers within 50 ms at the 95th percentile on a 100 000-package index, without the trigram index (measured 15 ms, 9 ms with it, on the 4-vCPU cloud container while a build ran). Test: `internal/search TestLatencyBudget` (50 ms without the race detector; under `-race` a 5x allowance, since the instrumented code is not what ships).

### D-013 PipeWire quantum check in a VM
PipeWire 1.0.5's `pipewire.conf` has `vm.overrides = { default.clock.min-quantum = 1024 }`, so in QEMU the graph runs at 1024 whatever the drop-in says. The boot check reports the quantum as **not run** with that reason when it sees min-quantum 1024 in a VM; the drop-in itself (`default.clock.quantum = 128`) is in the image.

### D-014 Wine not booted in this session
`dl.winehq.org` is not reachable from the cloud container (proxy allow list), so no ISO with Wine was built here. Wine, yabridge and iLok checks are **not run**; the Wine stage is covered by unit tests and the exact-version check against the WineHQ index.

### D-015 GitHub error text is redacted
A test showed a server can echo request headers into an error body, which put the token into an error message. Every GitHub error body now passes through `github.Redact` (the token itself plus token-shaped strings).

### D-016 One workflow for the app and the CLI
`internal/workflow` holds create, gate, confirm, build, verify and simulate. The wizard (`app.go`) and the CLI call the same functions, so a project folder works in both.

### D-017 apt simulation in a separate work directory
`check --simulate` (section 11 check 2) extracts a fresh stock root into `<work>-simulate`, so the build's own root is never touched. Wine packages are not simulated there; the Wine stage checks their exact versions.

### D-018 Release tools pinned by repository variables
The AppImage step needs `APPIMAGETOOL_URL` (a tagged release asset) and `APPIMAGETOOL_SHA256` as repository variables. Without them the step fails instead of using a moving "continuous" build. The values were not looked up here (GitHub API access to that repository was not available in this session).

### D-019 Lean build = Ubuntu's default selection (2026-12-14)
The lean option previously changed nothing. It now keeps only the `minimal` layer (what Ubuntu's installer calls the default installation) and leaves out what the `minimal.standard` layer adds (the extended selection). The standard layer's dpkg status remains the base the live layer is diffed against, so the live session's package list stays consistent. Our own packages (theme, audio, legacy, apps) are installed on top as usual.

### D-020 Boot test at the legacy hardware floor (2026-12-14)
Section 15 asks for a boot "in a constrained QEMU machine under both firmwares". `build` now adds `boot-bios-floor` and `boot-uefi-floor` (on by default, `--floor-boot=false` to skip): memory from the recipe's hardware floor (4096 MiB), 2 vCPU. Verification expects zram active and effects reduced there, and zram off in the 6144 MiB runs.

### D-021 Ubuntu 26.04 layout differences (2026-12-14) — **superseded by the release profile (D-030)**
On 26.04.1 the kernel and its config are in the `minimal` layer (24.04: live layer), and the casper `*.manifest` files are unified diffs (`+name<TAB>version`). `00-analyze.sh` looks for the config in the live layer, then in `minimal`, and keeps both layers for `10-extract.sh`; `analyze.py` reads both manifest styles. Found by the first 26.04 product run, which reported an empty GNOME Shell version.

### D-022 Installer cdrom apt source parked during the build (2026-12-14) — **superseded by the release profile (D-030)**
The 26.04.1 root ships `/etc/apt/sources.list.d/cdrom.sources` (`file:///cdrom`, signed by the ISO's one-time key) for the installer. The ISO is not mounted inside the build chroot, so `apt-get update` failed on it. `20-chroot-up.sh` renames any source naming `file:/cdrom` or `cdrom:` to `*.isobuilder-parked`, and `59-chroot-down.sh` puts it back unchanged, so the shipped image keeps Ubuntu's own file. 24.04.5.1 has no such file and is unaffected.

### D-023 Build sandbox and project lock (v2 U1, 2026-12-14)
Every build, `new` analysis and `check --simulate` now starts `engine/run-sandboxed.sh` before anything is written into the work dir (`build.Runner.Lock`).

**The project lock (P8):**
- The keeper takes `flock` on `<work>/.lock`.
- A second build of the same project gets exit code **16** ("another build is using this project") with the holder's PID, host and start time.
- A lock is never left stale: the kernel releases a flock when its holder dies, so no `--force-unlock` is needed. This replaces the stale-lock idea in `iso-builder-updatev2.md` U1.

**The sandbox (P2):**
- The keeper creates one private mount and PID namespace (`unshare --mount --propagation private --pid --fork --mount-proc`) per build.
- Its PID 1 waits for EOF on the keeper's stdin, which `internal/build` holds open.
- `lib.sh` makes every engine script re-enter that namespace with `nsenter`. Chroot binds, `/proc` and every other mount therefore never appear in the host's mount table.
- One namespace for the whole build, rather than one per script, is what lets the binds from `20-chroot-up.sh` survive between stages.
- When the build ends, or the builder crashes or is killed, stdin closes. The namespace's init then exits, and the kernel kills what is left and drops every mount.

**Cancel and failure (P15):**
- Before chroot-down, `internal/build` kills every process in the namespace except its init. A stage whose starter (sudo, `wsl.exe`) is already gone is stopped too.

**Manual runs:**
- A script run by hand outside a sandbox stops with "no build sandbox".
- `ISOBUILDER_SANDBOX=0` skips the sandbox for a manual debugging run only.

**Checked:**
- `scripts/ci/sandbox-test.sh`, run as root in CI.
- A real 24.04 build killed with SIGKILL during chroot-up, theme, audio, legacy and apps.
- Ctrl+C during theme.
- Two builds at once.

All of these are recorded in `docs/phases/v2-u1-safe-runs.md`. WSL2 behaviour (V1, V2) is **not run** until U8.

## Environment notes (this session)

### D-024 WhiteSur add-ons and automatic updates off (2026-12-14)
Owner's request: add the add-ons from `docs/whitesur-addons-report.md` and turn Ubuntu's automatic updates off by default, with a wizard switch.
- **Updates (UPD-01)**: on by default, page 5 checkbox "Disable automatic Ubuntu updates" with the note "recommended for WhiteSur & Audio Workstations". It writes `/etc/apt/apt.conf.d/99<os-id>-no-auto-updates` (all `APT::Periodic` values 0, after Ubuntu's `20auto-upgrades`), hides the update notifier for new users through `/etc/skel/.config/autostart`, and holds snap refreshes with a boot unit (`snap refresh --hold`). Manual updates still work. Packages are **not** held, so security fixes install whenever the user updates.
- **26.04 Shell theme and Blur my Shell on**: the pinned WhiteSur commit builds `gnome-shell.css` for Shell 50 (checked 2026-12-14 by running its `install.sh` with the Shell shim at 50; it uses its 48 styles plus the "Gnome50 compat" fixes). `native_shell_majors` now lists 49 and 50, and the 26.04 blur gate is removed. **Not yet booted on 26.04.**
- **Archive add-ons**: `fonts-inter` (universe: 4.0 noble, 4.1 resolute; family "Inter") with `font-name`, `document-font-name`, `font-antialiasing='grayscale'`, `font-hinting='slight'`; `gnome-sushi` (universe; 46.0 noble, 50.0 in resolute-updates). `accent-color` is written only for Shell 47+ (GNOME's enum; grey maps to slate). The override was compiled with `--strict` against `gsettings-desktop-schemas` 46.0 and 50.0.
- **Pinned extensions** (git commit pins, copied like Blur my Shell, schemas compiled): Compiz alike magic lamp effect `69f0a5a` (Shell 45–51), Logo Menu v24.6 `e2a2034` (46–50, default icon `start-here-symbolic`, no vendor logos in its icon set), Search Light `591cadb` (gnome-47 branch, 45–47) and `4e93e0e` (main, 48–50), shortcut Ctrl+Space. The adaptive-effects script also turns the magic lamp off on weak machines.
- **Deferred**: Rounded Window Corners Reborn needs a TypeScript build and its only tagged release lists Shell 46–48; GDM theme, Firefox theme, GRUB/Plymouth, wallpaper art stay as in the report.
### D-025 "Theme addon" wizard page (2026-12-14)
Owner's request: every add-on from `docs/whitesur-addons-report.md` as a checkbox on a new wizard page named "Theme addon", including the items D-024 left out.
- **Page**: page 7 between Customize and Review (Review, Confirm recipe, Build and Result become 8–11). `ThemeAddons(release, shell)` returns the list from `theme.Addons`; rows the ISO cannot take are disabled with the reason, and a "Not offered" group explains what is left out. Blur my Shell, the login screen and the five D-024 add-ons moved here from page 6.
- **Rounded corners**: Rounded Window Corners Reborn is TypeScript and the build host has no Node, so `scripts/vendor/build-rounded-corners.sh` compiles two pinned commits (`f484422` for Shell 46–49, `0543f16` for 49–50) into deterministic zips in `engine/vendor`. Pin kind `vendored`: `15-fetch.sh` checks the sha256 and unpacks. On by default; the adaptive-effects script turns it off on weak machines with the magic lamp.
- **Dock magnification**: Dash2Dock Lite `98ef2ae` (Shell 45–50). Ubuntu Dock is a session-mode extension, so it is put in `disabled-extensions`, which `_getEnabledExtensions` subtracts (gnome-shell 46 `extensionSystem.js`). This leaves SC2's Ubuntu Dock as the default; magnification is opt-in.
- **Global menu**: Orbit Global Menu `317fb41` (subdir `global-menu@unmade.space`, Shell 48–51), so 26.04 only; opt-in and marked experimental.
- **Login screen**: the WhiteSur Shell theme is compiled into a gresource (css `url("assets/…")` rewritten to `resource:///org/gnome/shell/theme/assets/…`, WhiteSur's own gresource XML) and registered with `update-alternatives` for `gdm-theme.gresource` at priority 100. Yaru's entry stays at 15, so Yaru updates do not undo it and removing ours falls back. Off by default.
- **Wallpaper**: rule 10 rules out WhiteSur's wallpapers. The builder's own drawing (the one on the marketing page) is rendered by `scripts/vendor/render-wallpapers.mjs` into `engine/vendor`, set through `picture-uri`/`picture-uri-dark` and listed in `gnome-background-properties`. On by default.
- **Firefox**: WhiteSur `other/firefox` (the WhiteSur variant only; the variant named after another vendor's OS release is never copied) is staged in `/usr/share/<os>/firefox-chrome`; a first-login script copies it into each snap or deb profile and sets `toolkit.legacyUserProfileCustomizations.stylesheets`. Off by default.
- **Boot menu**: grub2-themes `4c5a771` files in its own 1080p layout with the builder's background (its `background-whitesur.jpg` is vendor-like), other vendors' OS icons removed, `GRUB_TIMEOUT_STYLE=menu` for 3 s on the installed system. The live ISO menu is unchanged. Off by default.
- **Flatpak**: installs `flatpak` and gives Flatpak apps the theme at first login with `flatpak override --user`. Flathub is not added. Off by default.
- **Not offered**: WhiteSur wallpapers (rule 10), a boot splash (no freely licensed one; needs an initrd rebuild), a sound theme (none found), the newer WhiteSur-based theme (a replacement, named after another vendor's OS release).
### D-026 Linux app optimized for WSL2 (2026-12-15)
Owner's request: read the README, find what is missing for a Linux app, and write a Linux app optimized for WSL2. Gap list and results: [`linux-wsl2-app.md`](linux-wsl2-app.md).
- **Not a third host.** Rule 1 stays: two hosts. The app that runs inside a WSL2 distro is the `linuxnative` adapter with a WSL2 mode, found by `DetectWSL` (kernel string, `/etc/wsl.conf`, binfmt interop, `/mnt/wslg`). The `host.Adapter` contract did not change; two optional interfaces were added (`host.Environmental`, `host.Elevator`) so preflight and the app can ask the adapter what it knows.
- **Root without a password.** In WSL2 with interop, `Run` calls `wsl.exe -d $WSL_DISTRO_NAME -u root --exec …`. A GUI has no terminal for sudo, and a sudo credential can expire in a long build. `wsl.exe -u root` needs no password and is the same route the Windows app already uses. Probed in the owner's distro: multi-line arguments intact, stdin EOF reaches the child (the sandbox keeper depends on it), `unshare` works, about 0.9 s per call. Outside WSL2 the sudo path is unchanged. `PF-ROOT` reports which method is used.
- **Work and output.** The work directory must be on the distro's Linux disk (`PF-WORKDIR` now fails for 9p, drvfs, ntfs, fuseblk, vfat, exfat, cifs, smb). Projects default to `~/isobuilder-projects`; finished ISOs default to `C:\Users\<you>\isobuilder-output` (the Windows profile is read with `cmd.exe %USERPROFILE%`), and the result page can open Explorer on it.
- **Windows paths are accepted** in every path field and converted with the Windows adapter's own rules (`C:\x` to `/mnt/c/x`, honouring `[automount] root`).
- **New preflight checks:** `PF-THEME-TOOLS` (named in C1-2, now real), `PF-ENGINE-TOOLS`, `PF-ROOT`, `PF-WSL`, `PF-WSLG`, `PF-WSL-INTEROP`, `PF-WSLCONFIG`. KVM is probed as root. WSL1 fails (no `unshare` sandbox); missing WSLg, interop and a small `.wslconfig` warn.
- **Window.** Wails Linux options: software GPU policy (WebKitGTK on WSLg's GPU path blanks the window on some drivers), program name `isobuilder` matching `StartupWMClass`. In WSL2 only, `WEBKIT_DISABLE_DMABUF_RENDERER=1` and `NO_AT_BRIDGE=1` are set when the user has not set them.
- **Not done, on purpose.** No new error-catalogue entries (`docs/errors.md` is generated). No ISO staging from `/mnt/c`. No AppImage changes (needs FUSE 2). No graphical sudo prompt for a plain Linux machine.
- **Verified in the owner's Ubuntu 26.04 distro (2026-12-15, after the owner's go-ahead to install packages):** `setup.sh` as root through `wsl.exe`, `install.sh` (Go 1.27.5 toolchain fetched by the Go tool, cgo link against GTK 3 and WebKitGTK 4.1), 17 of 17 preflight checks, and the app window opened under WSLg showing the WSL2 banner from the real backend. A zip from Windows leaves `:Zone.Identifier` markers that Go refuses to embed, so `install.sh` builds from a clean copy (G18).
- **Not verified:** a full ISO build from the Linux app, clicks on Browse and "Show in Windows Explorer" in the real window, the Start menu entry, and the Playwright e2e. Tracked for U8.
### D-027 Every Ubuntu Desktop release from 24.04 to 26.10 (2026-12-15)
Owner's request: add experimental support for Ubuntu 26.10 (GNOME 51), then "all Ubuntu versions from 24 till 26.10, normal and LTS". Facts were read on 2026-12-15 from the Ubuntu archive, Launchpad, `dl.winehq.org` and the upstream extension repositories; no ISO was downloaded and **none of the four new releases has been built or booted**. The published file lists of all six ISOs (not the ISOs) were read: each has `casper/minimal.squashfs`, `minimal.standard.squashfs`, `minimal.standard.live.squashfs`, `install-sources.yaml` and the matching manifests, which is what `00-analyze.sh` needs; 24.10 and later also carry the `*.enhanced-secureboot` layers that 26.04 already has.
- **One table.** `internal/release` lists 24.04 (noble, Shell 46), 24.10 (oracular, 47), 25.04 (plucky, 48), 25.10 (questing, 49), 26.04 (resolute, 50) and 26.10 (stonking, 51). `isoinfo.Supported`, `recipe.Validate`, `compat`, `theme.Resolve` and the wizard ask it instead of comparing against "24.04" and "26.04". `engine/00-analyze.sh` is a shell script and keeps its own list; `TestEngineListMatches` fails if the two differ.
- **Tiers.** 24.04 LTS stays tier 1 and 26.04 LTS tier 2 (SC1). The four interim releases are **tier 3, experimental**: the engine accepts them, the compatibility step shows `CMP-RELEASE-EXPERIMENTAL`, and the wizard labels them. Interim releases get nine months of support, so 24.10 (2025-07), 25.04 (2026-01) and 25.10 (2026-07) are already past end of life on 2026-12-15 and raise `CMP-RELEASE-EOL`; 26.10 ends 2027-07.
- **Old archive.** Ubuntu moves an end-of-life release from `archive.ubuntu.com` to `old-releases.ubuntu.com`, and not on one day. `20-chroot-up.sh` asks the archive for `dists/<suite>/Release`; when it is gone it points the chroot's apt at old-releases for the build, keeps each edited file as `*.isobuilder-orig`, and `59-chroot-down.sh` puts it back, so the shipped image keeps Ubuntu's own sources. If neither server has the suite the build stops with a plain message.
- **User Themes.** 24.04 has no split package (`gnome-shell-extensions`, SC4); every later release has `gnome-shell-extension-user-theme`.
- **Wine.** `dl.winehq.org` has suites for all six. i386 exists for noble, oracular and plucky only. The default is Staging 9.21 with yabridge on 24.04 and the newest `winehq-stable` the suite has elsewhere (10.0.0.0 on 24.10, 11.0.0.0 on 25.04 to 26.10). yabridge stays 24.04-only (SC6); its refusal message now names the release.
- **GNOME Shell 51.** WhiteSur's installer maps every Shell from 48 up to its 48 style, so its Shell theme is offered on 51 with the warning `THM-SHELL-UNCHECKED`. The login-screen theme is **not offered above Shell 50**: Shell 51 rewrote the sign-in screen and the WhiteSur gresource was made for the old one. Logo Menu has a second pin (`ext-logo-menu-51`, v25.2, lists 49 to 51) used only on Shell 51, so 49 and 50 builds stay reproducible. Blur my Shell, magic lamp and the global menu already list 51. **Left out on 51, with the reason shown:** Rounded Window Corners (the pinned builds list 49 and 50; upstream main lists only 51 and needs a vendored build with `scripts/vendor/build-rounded-corners.sh`, which needs Node), Search Light (lists 48 to 50) and Dash2Dock Lite (lists 45 to 50).
- **Not done, on purpose.** No release older than 24.04 and no flavour (Kubuntu, Xubuntu, Server). The GNOME OS nightly ISO is not Ubuntu and is still refused. `docs/errors.md` was regenerated for the new `SRC-ISO` wording.
- **Not verified.** A real ISO of 24.10, 25.04, 25.10 or 26.10: the `.disk/info` line and the `install-sources` form (the file lists show the files, not their content), the archive fallback against a live end-of-life suite, and every theme option on a booted Shell 47 to 51. Tracked as U15.

### E-003 Cloud Linux session (2026-12-13)
- Phase 0 ran in a cloud Linux container (Ubuntu 24.04, root, 4 vCPUs, 15 GiB, 61 GB free, **no KVM**), not on the owner's Windows machine. E-001 still blocks the WSL2 run.
- Network allowlist: `releases.ubuntu.com`, `archive.ubuntu.com`, GitHub, PyPI and proxy.golang.org reachable; **`dl.winehq.org` and `ubuntu.com` blocked**, so WineHQ (U11) and the IP policy (U13) were not re-read.
- The GitHub REST API could not read third-party repositories from this session; tags were read with `git ls-remote` and files from shallow clones at the pinned refs.

### D-028 Background select and icon pack on page 6; the default icons are another vendor's (2026-12-15)
Owner's request: "Background select" and "Change Icon pack" in the theme options, with `https://github.com/zagnut531/macOS-27-Icons` as the default pack. The owner also put a copy of it on their disk.
- **The owner overrides rule 10 for icons.** The pack (zagnut531/macOS-27-Icons) is PNG exports of another vendor's application icons and states no licence. It is the default because the owner asked for it. The wizard, the check `CMP-THM-ICONS-LICENCE` (information) and `/usr/share/doc/<os>-icons27/README` in the image say not to publish or sell such an image. WhiteSur and Yaru are the alternatives. The pictures are not stored in this repository.
- **Not an icon theme upstream:** PNG files in dated folders. The build makes `<os>-icons27` (`engine/lib/iconpack.py`): 27 applications mapped to Linux icon names, the newest copy of each, scaled to 256 and 512 px by the image's own GdkPixbuf, inheriting WhiteSur, Adwaita and hicolor. Snap applications (Firefox, App Center) name their icon by path and keep their own.
- **Source:** pin `iconpack-macos27` at commit `f5d2e9117058e370ca99ed7d9ca4a59769e0a3c7` (about 250 MB), or the folder the user names, which is used as it is and not compared with the pin.
- **Background:** the builder's wallpaper (default), "Ubuntu-DAW (GTK Edition)", "Ubuntu-GTK-DAW-ISO-Builder" (original drawings, one picture for light and dark, in `engine/vendor`), the user's JPG or PNG, or Ubuntu's own (the Wallpaper add-on off).
- **Existing projects** get the new default icon pack, so their recipe changes and has to be confirmed again (rule 3).
- **Checker fix:** `one-dock` failed on every image with dock magnification, because Dash2Dock Lite was not counted as a dock.

---

# Earlier entries (Vib-based build)

Kept as written apart from the superseded marks. H6, D-001, D-003, D-004, E-001 and E-002 still apply.

### D-029 Per-stage checkpoint hash (v2 U2, 2026-12-16)
Closes P1 (O1). The single hash over every engine file is replaced by one hash per stage (`internal/build/stagehash.go`).

**What a stage's hash covers:**
- the previous stage's hash, the stage ID and its arguments;
- its own script, `lib.sh` and `lib/jget.py`;
- the engine files it declares in `Uses`: helpers (`lib/*.py`, `lib/*.sh`) and vendored files it names (`vendor/*.jpg`; vendored zips are covered by their sha256 pin in `pins`);
- the inputs it declares in `Reads`: `build.json` keys (a key covers everything under it), `*` for the whole input, `@overlay` (every overlay file), `@overlay:<prefix>` (overlay files under one path), `@bundles` (the offline bundles). `work`, `source.iso` and `os.id` are read by every stage.

**Declarations cannot drift.** `TestStageDeclarations` reads every script and fails when it calls a `lib/` helper, `jget`s a key, reads `$INPUT` whole (or hands it to a helper without declaring the keys that helper reads, `helperInput`), names a vendored file, or reads the overlay or bundles without a matching declaration. `TestDeclarationCheckCatchesPlantedDependency` proves the check fails on a planted dependency. Both run in the normal `go test ./...` CI step.

**Deviation from the plan (rule 14): a stage that writes the system image restarts from extract.** The plan says a change to `audio.*` restarts at `audio`. A real test showed this is wrong: after `audio.rtirq` was turned off, the resumed build skipped the earlier stages and reran `audio`, but `rtirq-init` was still installed in the image, because the root from the earlier run was kept and a stage only adds packages. So the stages that change the root (`theme`, `audio`, `legacy`, `wine`, `yabridge-ilok`, `apps`, flag `WritesRoot`) restart from a fresh `extract` when their inputs changed after an earlier finish. A stage that never finished (a crash or cancel) still resumes in place, as before. Stages after `chroot-down` (manifest, live layer, boot, squash, iso, verify) and their helpers still restart where they changed.

**State.** When a stage runs, the checkpoints of it and every later stage are dropped first, so a crash cannot leave a stale later checkpoint that matches by accident. The old `InputHash` field now holds the format marker `v2`; a state written by v1 has no matching per-stage hashes, so its first v2 resume reruns everything once.

**Checked** on a real 24.04.5.1 work dir: a boot-script change, a `lib.sh` change and audio changes, plus a full build with four boots (112 passed, 0 failed, 13 not run). Timings are in `docs/phases/v2-u2-stage-hash.md`.

### D-030 Release profile: one place for release differences (v2 U3, 2026-12-20)
Closes P4 (O4). `00-analyze.sh` and `lib/analyze.py` write a `layout` block into `analysis.json`; the stages read it through `need_layout` and `lget` in `lib.sh` instead of knowing layer names or releases.

**What the layout holds:** the shape (`layered-minimal-standard-live`), the base, standard and live layer names and their order, the layer with the kernel config, the manifest format (`diff` or `plain`) and whether `.manifest.full` lists exist, the `install-sources.yaml` form (`list` or `dict`), the language layers, the extra layer families (`enhanced-secureboot`), the exact casper files to drop, the apt sources to park during the build (added by `analyze.py root` after extract) and the GNOME Shell major version.

**Readers:** `10-extract.sh`, `20-chroot-up.sh`, `60-manifest.sh`, `80-squash.sh` (with `lib/install_sources.py`), `95-verify.sh` and `97-boot-test.sh`. `59-chroot-down.sh` and `65-live-layer.sh` had no release branches; chroot-down restores whatever chroot-up parked. The accepted release list moved from `00-analyze.sh` into `analyze.py` (`SUPPORTED`); `internal/release` stays the source and its test now reads `analyze.py`.

**Unknown layouts stop.** A layer stack no shape matches, an unknown layer family, a missing kernel config, an unknown `install-sources.yaml` form or an unsupported release stops `analyze` with "unknown ISO layout: …". The error catalogue maps it to SRC-LAYOUT and the new exit code **17**. Nothing is guessed.

**Fixtures** (`testdata/layouts/`): `analyze.py facts` turns a real ISO's file names and a few header lines into a facts file (no ISO content); `24.04.5.1` and `26.04.1` are checked against recorded layouts, and two unknown fixtures (a single `filesystem.squashfs`, an unknown `nvidia` family) must stop. `TestNoReleaseBranchesOutsideTheProfile` fails if any engine script other than `analyze.py` names a release, code name or layer name outside a comment.

**Bugs found and fixed on 26.04 (rule 14, recorded deviations from what v1 did):**
- The `enhanced-secureboot` layers and every language layer's `.manifest.full` stayed on the ISO, because `80-squash.sh` deleted by a pattern that did not match them. SC10 said to drop them. They are now dropped from the layout's list.
- `install_sources.py` removed a top-level `variations` key, but 26.04 keeps `variations` inside each source. The kept `ubuntu-desktop` source still offered `enhanced-secureboot`, pointing at Ubuntu's unchanged layer, so choosing TPM-backed encryption in the installer would have installed stock Ubuntu. The source's `variations` are now removed. Subiquity then uses the source's own `path` and `size` (`subiquity/models/source.py`, `CatalogEntry.__attrs_post_init__`, read 2026-12-20). A new structure check, `no-stale-layers`, and the stricter `install-sources` check guard both.
- **Correction to D-021:** 24.04.5.1's layer manifests are diffs too; only 26.04.1 has `.manifest.full` lists beside them. `60-manifest.sh` now writes the manifests in the source's own format (diffs, plus full lists where the source has them) instead of full lists everywhere. Subiquity does not read these files (no reference in its source, 2026-12-20).

**Checked** with real builds of 24.04.5.1 and 26.04.1 with boot tests; results in `docs/phases/v2-u3-release-profile.md`.

### D-031 Repeatable packages and an offline cache (v2 U4, 2026-12-21)
Closes P3 (O3) and P10 (O10).

**apt snapshot.** A project carries `packages.snapshot`, a UTC time `YYYYMMDDTHHMMSSZ`. `generate` fills it with the time it first runs and saves it, so the recipe shown at the confirmation gate names it (`packages.snapshot`, `packages.snapshot_url`). Validation refuses a malformed time, one before 2023-03-01 (when the service starts) or one more than an hour ahead. `20-chroot-up.sh` checks that `https://snapshot.ubuntu.com/ubuntu/<ts>/dists/<suite>{,-updates,-security}/InRelease` exist, then points the root's `archive.ubuntu.com` and `security.ubuntu.com` lines at the snapshot for the build only; `59-chroot-down.sh` restores the originals, so the image ships Ubuntu's normal sources. `components.json` records `apt_snapshot`. The plan's fallback (exact versions) was not needed: the snapshot service serves noble, plucky and resolute with their `-updates` and `-security` pockets, and its Release files have no `Valid-Until`.

**WineHQ packages from a verified cache.** A new pin kind `aptrepo` names a signed repository, a suite, architectures, a key pin and exact `name=version` packages. `lib/aptcache.py fetch` downloads the `InRelease`, checks it with `gpgv` against the pinned WineHQ key (fingerprint D43F…672F), checks every `Packages.gz` against the Release SHA256 list, resolves the exact-version dependencies between WineHQ's own packages, and stores each `.deb` by its sha256. `verify` repeats every check; `repo` writes a flat local repository from the cache. `50-wine.sh` installs only from that repository (`[trusted=yes]` is safe here because every file was checked against the signed index first; the local source is removed afterwards) and parks WineHQ's real source so the image keeps it. Libraries and winetricks still come from Ubuntu at the snapshot.

**A tampered cache is never refetched silently.** A cached `.deb`, index, pinned file or git checkout that no longer matches its pin stops the build with "sha256 mismatch" (SRC-HASH, exit 14); the message says which folder to remove to fetch it again. Cached git checkouts are checked with `git fsck` and `git diff --quiet HEAD`.

**Moving the cache.** `isobuilder-cli cache export|import --project DIR FILE` writes or reads one tar archive with a `CACHE-SHA256SUMS` list of every file. Import checks every sum, refuses links that point outside the archive and files not on the list, then replaces the matching cache entries. A mismatch stops with exit 14.

**Booted Wine checks.** The boot-test copy (never the product image) carries a pinned sample program, 7-Zip 26.00's `7zr.exe` (LGPL-2.1-or-later, sha256 4bec0bc5…58ba). The boot check runs `wine 7zr.exe i` as the live user in a throw-away prefix (Mono and Gecko switched off), `yabridgectl status` as the live user, and `/opt/wine-9.4/bin/wine --version` when iLok is on. Launching iLok License Manager stays **not run**: PACE's installer is not bundled (SC7).

### D-032 Windows apps by default: .exe, .msi and .msix open like native apps (2026-12-21)
Requested by the owner: "add native .exe and .msix support to the iso builder to support windows app by default on ubuntu."

**What the image gets** (when Wine is on and `wine.windowsApps` is on, both the default; installed by `50-wine.sh` from `engine/winapps/`, no network):
- `/usr/bin/wine-run`: starts a program with the system's Wine. `.msi` goes to `msiexec /i`, `.lnk`/`.bat`/`.cmd`/`.url` to `start /unix`, `.msix`/`.appx` to `msix-install`; `.dll`, `.sys`, `.ocx`, `.cpl` and `.efi` are refused with a message. From the file manager (`--open`) it first changes to the program's folder and shows errors in a zenity dialog.
- `/usr/lib/binfmt.d/windows-exe.conf` (`:windows-exe:M::MZ::/usr/bin/wine-run:`): `./setup.exe` runs from a terminal once it has the executable bit, like on Debian's opt-in `wine-binfmt`. systemd-binfmt loads it at boot.
- Desktop entries `wine-run.desktop` and `msix-install.desktop` (hidden from the app grid) and defaults in `/etc/xdg/mimeapps.list` for the shared-mime-info types `application/x-msdownload`, `x-dosexec`, `vnd.microsoft.portable-executable`, `x-ms-ne-executable`, `x-msi`, `x-ms-shortcut`, `x-bat`, `msix`, `appx`, `msixbundle`, `appxbundle` (all defined by shared-mime-info 2.4, the version in 24.04; read from `/usr/share/mime/packages/freedesktop.org.xml` on 2026-12-21). `lib/mimeapps.py` only fills gaps: a default already in the file wins. Without the defaults, Archive Manager would open `.msix` files, because MSIX is a subclass of zip.
- `/usr/bin/msix-install` (Python 3, standard library only). MSIX/APPX are signed zip (OPC) packages; Windows installs them through its AppX deployment service, which Wine does not implement, so there is no "native" Linux installer to reuse. The tool picks the x64, neutral or x86 package from a bundle, reads `AppxManifest.xml`, unpacks the package (percent-decoded names, unsafe paths refused) into `<prefix>/drive_c/Program Files/WindowsApps/<Name>_<Version>_<Arch>`, copies `VFS/System*` DLLs next to the program (the app folder comes first in Windows' DLL search order, so the prefix's system32 is not touched) and `VFS/Fonts` into the prefix, makes a launcher with the package's name and largest logo, and records what it wrote for `--remove`. `--list` lists installs.

**What it refuses, with the reason shown:** Universal Windows Platform apps (an `EntryPoint` other than `Windows.FullTrustApplication`, or `RuntimeBehavior="windowsApp"`): Wine runs Win32 desktop programs only. ARM-only packages. Framework packages. Encrypted Store packages (`.emsix`/`.eappx`).

**Known limits, said in the install dialog:** the package signature is not checked (Wine has no Windows certificate store); `Registry.dat` is not imported; framework dependencies are not installed. For `Microsoft.VCLibs` the dialog suggests `winetricks vcrun2022`; Windows App SDK and WinUI dependencies are named as likely not to work.

**Status:** unit-tested without Wine (`engine/winapps_test.go`: a desktop MSIX, a bundle, refusals, the launcher dispatch, the mimeapps merge). **Not booted yet:** a booted check (double-click association, `./7zr.exe` through binfmt, an MSIX install) belongs with the boot-test work in U5.

### D-034 yabridge for iLok plugins, and the Wine 9.4 build in the cache (2026-12-21)
Asked by the owner: "add yarnbridge by default in the iso builder to support ilok plugins". yabridge was already on by default for new 24.04 projects (`wine.Defaults`); it stays unavailable on 26.04 and later, where no released yabridge works with the Wine they can install (SC6). What was missing is that iLok-protected plugins need the same Wine and prefix as iLok License Manager (Wine 9.4 in `~/.wine-ilok`), while yabridge started every plugin with the system Wine.

**Selector.** yabridge 5.1.1 starts its Wine host with `$WINELOADER` when it is set and executable (`src/plugin/utils.cpp`, read 2026-12-21), and gives it the plugin's own prefix in `WINEPREFIX` (README, "Wine prefixes"). With iLok and yabridge on, `/usr/libexec/<os-id>/wine-select` is set as `WINELOADER` for the session (`/etc/environment.d/90-<os-id>-yabridge-ilok.conf`) and for login shells (`/etc/profile.d`). It runs `/opt/wine-9.4/bin/wine` for `~/.wine-ilok` and `/usr/bin/wine` for every other prefix. Wine overwrites `WINELOADER` with its own path when it starts (`dlls/ntdll/unix/loader.c`, wine-9.21), so plain Wine use is not affected.

**Installing iLok plugins.** `wine-ilok` runs a program in the iLok prefix with Wine 9.4. The first-login script hands that prefix's VST2 (`Program Files/Steinberg/VstPlugins`), VST3 and CLAP folders to `yabridgectl add` and syncs. The wizard turns yabridge on when iLok is ticked on 24.04; switching it off again is allowed.

**Build cache.** `55-yabridge-ilok.sh` keeps the compiled Wine 9.4 as `cache/wine-ilok-build-<id>.tar` with its sha256, where `<id>` hashes the source commit, the suite, the build packages and the configure options. A rebuild unpacks it instead of compiling; a hash mismatch stops the build (exit 14, as D-031). It moves with `cache export|import`.

**Not run:** iLok License Manager itself and an iLok-protected plugin (PACE's installer and the plugins are not redistributable, SC7).

### D-035 Trustworthy, faster boot tests: readiness gate, boot scheduler, verification policy (v2 U5, 2026-12-21)
Closes P5 (O5), P6 (O6) and P14 (O14).

**Readiness gate.** `boot-check.sh` no longer sleeps 150 s and retries "Failed to connect". It waits, against one deadline (900 s, or `isobuilder.ready_timeout=<s>` on the test copy's kernel command line), for `graphical.target`, the live user's session bus, the `org.gnome.Shell` bus name (`gdbus wait`), the Shell's extensions finished loading (`ListExtensions` on `org.gnome.Shell`: every extension has a state, one is ACTIVE, two answers 5 s apart match; GNOME Shell 50 marks the extension being loaded as ERROR until it succeeds), `IsSessionRunning` from the session manager, and the adaptive-effects stamp. Then it reports `ready|yes`. Otherwise it reports `ready|not ready: <step>`, and the checks that need the session are marked **not ready**, never failed. Deviation found on the first real boot (rule 14): `org.gnome.Shell.Extensions` is also a D-Bus-activated service name (the extension preferences app), so `gdbus wait` for it never returns. The gate timed out and correctly reported "not ready". It now calls the interface on `org.gnome.Shell` instead.

**Boot scheduler.** One `boot-test` stage builds the test copy once and runs every boot. A boot starts while the running boots plus this one leave 2 GiB of the memory free at the start, and their vCPUs fit the host's CPUs. Under TCG, boots that share cores only slow each other down. With 4 CPUs and 15 GiB, the two 4-vCPU boots run one after the other and the two 2-vCPU floor boots run together. KVM is used when `/dev/kvm` is writable. `boot-<id>.json` records the accelerator, vCPUs and how many boots ran at once; `boot-matrix.json` records the wall time. The test copy is rebuilt when the ISO, the check script, the boot script or the Wine choices change. Before, a stale copy was reused when only the check script changed.

**Verification policy.** Each check is `required`, `hardware-only` (governor, PipeWire quantum, latency) or `manual` (the installer test, until U6, and iLok License Manager, which needs PACE's installer, SC7). Exit 22 only when a required check did not run or was not ready. Hardware-only and manual checks are still listed with their reasons. The summary line says which kind the not-run checks are.

**V7: the stock extensions.** The boot journal showed `ubuntu-dock`, `ubuntu-appindicators` and `tiling-assistant` throwing in `disable()` about a minute after login, ending in state ERROR. The cause was the adaptive-effects autostart: it ran `gnome-extensions disable` after the Shell had loaded its extensions, and GNOME Shell then disables and re-enables every extension enabled after the one it turns off. The script now runs as a user unit before `graphical-session-pre.target`, and writes `org.gnome.shell disabled-extensions` before the Shell starts. Units named `user:<unit>` are enabled with `systemctl --global`. New check `extensions-active`: every enabled extension must be ACTIVE. The extension list is read with one `gnome-extensions list --enabled --details` call (a second call came back empty under load), retried at most 3 times.

**V7: `ding` not loaded.** This is Ubuntu's design, not a fault. The live layer from livecd-rootfs (`minimal.standard.live.squashfs`) ships `livecd-rootfs.gschema.override` with `disabled-extensions=['ding@rastersoft.com']`, so the live session starts as an installer-only session without desktop icons. `ubuntu-desktop-installer.service` runs `gnome-extensions enable ding@rastersoft.com` when the installer closes. The adaptive-effects script merges into the existing list, so it keeps that entry. New check `extensions-loaded`: an extension that is enabled but not loaded passes only when it is in the live user's `disabled-extensions`; the detail names it and explains `ding`.

**Also in U5:**
- Booted checks for D-032: the `.exe` default handler, `binfmt_misc`, `./7zr.exe` through binfmt, and `msix-install` on a small package built around the sample program in the test copy.
- rtcqs's swappiness warning under zram is explained next to the check (D-010).
- Diagnostics: which processes hold the package lock, and whether the desktop portals are up.
- The Wine checks share one throw-away prefix: under TCG each new prefix cost minutes of `wineboot`. The main 24.04 boots went from 941 s to about 600 s.
- Not-ready test: `ISOBUILDER_BOOT_READY_TIMEOUT=<s>` and `ISOBUILDER_BOOT_PLANT_SLOW_SHELL=<s>` (a `sleep` before GNOME Shell starts, test copy only). A short timeout alone did not test the path, because the session was already up when the check began.

## Hypotheses from section 2

### H1. Vib builds an OCI image, not an ISO — confirmed, command names corrected — **superseded by the Ubuntu remaster pipeline** (2026-12-13)

- Vib generates a Containerfile from `recipe.yml`; an engine (Docker or Podman) builds the image. Vib itself never produces an ISO.
- **Correction:** the command that only writes the Containerfile is `vib build` (with `--output`/`-o` for the file name). `vib compile --runtime docker|podman` generates *and* builds. `vib test` validates that a recipe loads. Without `--runtime`, Vib uses Docker if available, then Podman.
- Vib runs on glibc Linux only, so on Windows it must run inside WSL2.
- Sources: S2 https://docs.vanillaos.org/vib/en/getting-started (2026-12-13); S1 https://dev-vib.vanillaos.org/ (2026-12-13, consistent with S2); S3 https://github.com/Vanilla-OS/vib (2026-12-13, latest release v1.1.0).
- Consequence: `internal/vib` uses `vib test` for validation, `vib build -o` to capture the Containerfile shown read-only at the gate, and the engine builds the image (`vib compile --runtime <engine>` or engine build of the captured Containerfile).

### H2. Second stage: OCI image to bootable ISO — decided — **superseded by the Ubuntu remaster pipeline** (2026-12-13)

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

### H3. Immutable-root limits — partly confirmed — **superseded by the Ubuntu remaster pipeline** (2026-12-13)

Read from the Vanilla OS image recipes (S6, 2026-12-13):

- Derived images must run `lpkg --unlock` before apt and `lpkg --lock` after (custom-image `recipe.yml`). The generator always brackets package modules with these.
- The desktop image copies `/etc` to `/sysconf` (`rsync -a /etc/ /sysconf/`) and runs an `fsguard` module over `/usr/bin`. **Open:** whether files a derived image adds to `/etc` and `/usr/bin` survive ABRoot and FsGuard checks. The spike must test both; until then the compat checker warns on writes to `/etc` and new files in `/usr/bin`.
- The custom-image template writes `image-info/image-name` and sets it in `/usr/share/abroot/abroot.json`; the generator does the same.
- Flagged by the compat checker (heuristics, warnings): DKMS packages, maintainer scripts that write outside `/usr`, maintainer scripts that need a running systemd.
- ABRoot internals (S4) were not read this session: **open** for Phase 6.

### H4. Vib 1.1 recipe schema and git sources — confirmed — **superseded by the Ubuntu remaster pipeline** (2026-12-13)

- Recipe fields: `name`, `id`, `vibversion` (1.1 accepts ≥ 1.0.0), `stages`, `includespath`, `finalize`. Stage fields: `id`, `base`, `singlelayer`, `labels`, `env`, `args`, `runs`, `modules`, `adds`, `addincludes`, `copy`, `cleanup`, `expose`, `cmd`, `entrypoint`. Module: `name` (unique), `type`, type-specific fields, optional nested `modules`. Source: `type` (`git`, `tar`, `file`, `local`), `url`, `checksum` (SHA-256), `branch`|`tag`|`commit`, `packages`, `path`, `only-arches`. Sources are mounted at `/sources/<module-name>`.
- Built-in module types: `apt` (with `options`: `no_recommends`, `install_suggests`, `fix_missing`, `fix_broken`), `cmake`, `dpkg-buildpackage`, `go`, `make`, `meson`, `shell` (with `commands`, `cleanup`), `flatpak`, `includes`.
- `commit` may be `latest`; the generator never emits `branch` or `commit: latest` (rule 4) — only a 40-hex commit.
- Sources: S2 https://docs.vanillaos.org/vib/en/recipe-structure, …/use-modules, …/built-in-modules, …/project-structure (all 2026-12-13); S6 custom-image `recipe.yml` (uses `singlelayer`).

### H5. Base image suite and GNOME Shell version — corrected — **superseded by the Ubuntu remaster pipeline** (2026-12-13)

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

### H7. Kernel options — open — **superseded by the Ubuntu remaster pipeline** (2026-12-13)

- The core image installs its kernel through `modules/01-kernel.yml` (S6 core-image `recipe.yml`). Real-time and custom kernels are not verified, so the wizard offers **stock only** until the spike proves otherwise.

---

## Design decisions

### D-001 Stack: Go 1.27.5 + Wails v2.17.2
- Go 1.27.5 is the latest stable (go.dev/dl JSON, 2026-12-13); installed at `C:\Users\LLM\sdk\go1.27.5` with checksum verified.
- Wails v3.1.0 (2026-11-01) and v2.17.2 (2026-12-08) are both maintained (Go module index, 2026-12-13). **Chose v2.17.2**: S25 documents v2, v2 has a built-in NSIS installer, and it is mature. The engine has no Wails imports, so a later move to v3 touches only `cmd/isobuilder` and the frontend bindings.

### D-002 Do not link Vib's Go packages — **superseded by the Ubuntu remaster pipeline** (2026-12-13)
- Vib is GPL-3.0 (S3). Importing its packages would bind this app to the GPL. The app mirrors the recipe schema from S2 and runs the `vib` binary as a separate process.
- The project's own licence is **open** for the owner to choose; nothing in the code forces one.

### D-003 App name and module path
- Working name "ISO Builder"; Go module `isobuilder`; binaries `isobuilder` (desktop) and `isobuilder-cli` (headless).

### D-004 Pinned git sources
- Vib git sources accept `commit`. The generator emits only full 40-hex commit SHAs. A git commit SHA is itself a content hash of the tree, so for git sources it stands in for the sha256 required by rule 4; archives and files always carry `checksum` (sha256).

### D-005 Image naming like the custom-image template — **superseded by the Ubuntu remaster pipeline** (2026-12-13)
- Like S6 custom-image: write `includes.container/image-info/image-name` and `base-image-name`, then set the name in `/usr/share/abroot/abroot.json` and remove `/image-info`.

### D-006 Locked Debian sources and the sid base (see H5) — **superseded by the Ubuntu remaster pipeline** (2026-12-13)
- The three trixie lines are kept verbatim and locked (user requirement) with APT pin priority 100. Search shows trixie data; the compatibility checker shows the version that will really be installed from the base repo.

### D-007 Preflight thresholds (provisional) — values kept as provisional; see SC14 and P0-12
- The spike has not run (see Environment E-001), so thresholds are provisional: free disk ≥ 60 GiB in the build environment, RAM ≥ 8 GiB, 4+ CPUs recommended. Marked provisional in the UI until measured.

### U15. Releases 24.10, 25.04, 25.10 and 26.10 — open
- Added in D-027 from archive, Launchpad, WineHQ and upstream facts only. No ISO of these releases was downloaded: the layer layout, the `install-sources` form, the archive fallback and every theme option on Shell 47 to 51 stay unbooted. Wine facts read 2026-12-15: i386 at WineHQ for noble, oracular and plucky only.

---

## Environment notes

### E-001 WSL2 distro could not start (2026-12-13)
- `Ubuntu-26.04` failed with `Wsl/Service/CreateInstance/MountDisk/HCS/ERROR_SHARING_VIOLATION`: its `ext4.vhdx` was attached to Windows as disk 6.
- Tried with the owner's approval: `wsl --shutdown`, `wsl --unmount`, `Dismount-DiskImage`. The disk stayed attached; releasing it needs an elevated shell (restart `WslService`) or a reboot.
- Effect: the feasibility spike, Vib integration tests and every Linux-side check are **not run** in this session.
- **Cleared 2026-12-15** by the owner's reboot: `Ubuntu-26.04` starts (kernel 6.18.54.1-microsoft-standard-WSL2, 8 vCPUs, 15 GiB RAM, 806 GB free on its ext4 disk).

### E-002 Web access
- Plain `curl` fetches of web pages were blocked by the session's permission classifier; sources were read with the in-app browser instead.

---

## Source link changes
- S6: the useful repositories are `custom-image`, `desktop-image`, `core-image`, `pico-image`, `installer-image` and `live-iso` under https://github.com/Vanilla-OS.
- S31: penguins-eggs.net/docs/gui is in Italian with machine-translation links; the GUI is a separate Go/Fyne app (`penguins-gui`) that drives the `eggs` CLI.

### D-033 Audio tuning additions from S58 (2026-12-21)
The owner asked to add the audio optimizations from S58 (oneuptime.com, "How to Tune Ubuntu for Audio Production Workloads", 2026-03-02, read 2026-12-21). Most of its steps were already in the profile (rtprio 95, memlock, audio group, performance governor, PipeWire JACK, 48 kHz). Added:
- `@audio - nice -19` in the limits file (on).
- C-state limit `processor.max_cstate=1 intel_idle.max_cstate=1` as a new option, **off** by default with a gate warning (`CMP-CSTATE`, fix `cstate-off`), because it raises power use and heat. S58 gives `idle=nomwait` for AMD; it was not used because `processor.max_cstate` already limits acpi_idle, which AMD uses, and one vendor-neutral line fits an ISO that boots on any machine.
- `rt-tests` and a cyclictest launcher with S58's command (on).
Left out, with reasons in docs/audio-tuning.md: the lowlatency kernel (SC9, C1-3), JACK2/QjackCtl, IRQ pinning, PipeWire min/max quantum. Nothing here was booted yet.

### D-036 Kernel adjustments page and 24.04 audio stability (2026-12-21)
The owner asked to focus on system audio stability for Ubuntu 24.04 and to put the audio optimizations on a new wizard page named "Kernel adjustments". The audio options moved from page 6 to a new page 8; Review, Confirm recipe, Build and Result are now pages 9 to 12. A project saved on old page 8 or later reopens one page earlier in the flow (no data is lost). Added, each with its source in docs/audio-tuning.md:
- `rcu_nocbs=all` with `preempt=full` (on): Ubuntu's own lowlatency boot configuration for the 24.04 generic kernel (S42), so no separate kernel is needed.
- `/dev/cpu_dma_latency` for the audio group (on): rtcqs's Power Management check; Ardour's udev rule.
- HD-audio power saving off (on): docs.kernel.org HD-Audio notes (S59).
- `nosmt` (off, warned `CMP-SMT`): rtcqs's SMT check.
Older saved projects get the three new on-by-default options switched on when opened. Nothing here was booted yet.

### D-043 Win32 subsystem option (2026-12-21)
The owner asked for a Windows API layer in the image, laid out as in the architecture diagram of Impossible OS, with Ubuntu in the place of Impossible OS. (D-040 to D-042 are used by pull request 20.)
- **Decision.** Keep the diagram's chain (kernel, object manager and registry, native API, Win32 subsystem, applications) and fill each box with the part that already does that job on Ubuntu: the Linux kernel with its `ntsync` driver, wineserver, `ntdll` and `win32u`, and Wine's kernel32, user32, gdi32 and other DLLs. The full mapping is in `docs/win32-subsystem.md`.
- **Not used: Impossible OS's own code.** Its Win32 layer is mostly unwritten (its `docs/services/win32-api-surface.md`: "there is no DLL a program can call"), its NT code depends on its own scheduler, memory manager and file system, and it is GPL-3.0-only, which in our reading cannot be combined with Linux's GPL-2.0-only code. From Impossible SDK (MIT) the function list is used as a build check.
- **Kernel part.** `/usr/lib/modules-load.d/win32-ntsync.conf` loads `ntsync`, which Ubuntu's kernels 7.0.0-14, -31 and -38 carry as a module. The driver makes `/dev/ntsync` usable by every user (mode 0666, upstream's choice). systemd ignores a module that a kernel lacks.
- **Wine version.** Wine uses the driver from 10.16; yabridge 5.1.1 needs Wine 9.21. The 24.04 default stays 9.21 with yabridge. `CMP-WIN32-NTSYNC` (information, never blocks) offers Wine Stable 11.0.0.0 without yabridge. (Corrected by D-044: not on 24.04.)
- **Old projects** keep the option off, because their confirmed recipe was written without it.
- **Limits.** Windows drivers (`.sys`) and Microsoft Store apps cannot run. The build check proves that functions exist, not that they behave as on Windows.

### D-044 The kernel part depends on the Wine build, not only its version (2026-12-21)
D-043 took "Wine 10.16 or later" as the rule for the kernel's NT sync driver and offered 24.04 users Wine Stable 11.0.0.0 in place of yabridge. That switch would have cost them yabridge and gained nothing.
- **Found.** Wine contains the `/dev/ntsync` code only when it is built against kernel headers that know the driver. In WineHQ's packages for 24.04 it is absent from 9.21, 10.16, 11.0.0.0, 11.23 and 12.0~rc2; in those for 25.04, 25.10 and 26.04 it is present from 10.15 on in the versions read. The table is in `docs/win32-subsystem.md`.
- **Decision.** The wizard decides by release and version. On 24.04 `CMP-WIN32-NTSYNC` says that the kernel part is not used and offers no switch; the build then has no `win32-ntsync-used` check. The driver is still loaded on 24.04, for a Wine that someone builds or installs later.
- **Added.** `win32-subsystem test` starts a Windows program and uses System32, the registry, files and the driver. The boot test runs it as `win32-program`, which fails the verification when the program does not get through.
- **Not done.** Building Wine from source for 24.04 with newer headers would give the kernel part there, but yabridge 5.1.1 would still need 9.21.

### D-045 Glass effect (2026-12-23)
The owner asked for a "glass effect" theme option based on https://github.com/ryohsuke1231/liquid-glass.
- **Decision.** One checkbox, "Glass effect", on page 7 (Theme addon), off by default. It installs the Liquid Glass extension (MIT) from commit `9962d0b` (its default branch; there is no release tag). Its `metadata.json` lists Shell 46 to 51, so one pin serves every supported release. The compiled JavaScript is in the repository, so nothing is built.
- **What is glass.** The top bar (one pill), dock, menus, quick settings, notifications, volume pop-ups and the desktop's right-click menu. The extension's large desktop clock and its own search launcher are on by default upstream and are switched off here: the option is about the effect, and the builder already has a search launcher. Users can turn them on in the extension's preferences. With these defaults the extension makes no network requests; its weather features are off.
- **With Blur my Shell.** Both would blur the same surfaces, and the blur shows through the glass. Liquid Glass's own override is switched on, so Blur my Shell gives way on pop-ups, top bar and dock and keeps the overview.
- **With Dock magnification.** Liquid Glass does not know Dash2Dock Lite, so `THM-GLASS-DOCK` warns that the dock stays without glass.
- **Weak machines.** The adaptive-effects script turns it off with the other effects.
- **Extension defaults go into the extension's own folder.** GNOME Shell's `getSettings()` reads an extension's `schemas/` folder when there is one, so the system-wide override never reached an extension. Checked in GNOME Shell 46: without the change Liquid Glass ran with its own defaults, and **Search Light had no shortcut at all**, so Ctrl+Space did nothing in earlier images. `30-theme.sh` now compiles a `99_<os-id>.gschema.override` into that folder too, which fixes both.
- **Checked.** The add-on step was run on its own, and its result was loaded in GNOME Shell 46.0 (24.04) and 50.1 (26.04), headless with software rendering, together with WhiteSur, Blur my Shell, Ubuntu Dock and the default add-ons. The extension was active in both, the defaults above were in effect, and the top bar, dock, calendar, quick settings and notifications were glass (`docs/evidence/glass-effect/`). Shell 47, 48, 49 and 51 rest on upstream's list. No ISO with this option was built or booted.

### D-046 DAW mode, Latency Checker and more tuning from Nix-DAW-OS (2026-12-23)
The owner asked to compare this builder with Nix-DAW-OS (github.com/SannyGrooves/Nix-DAW-OS, commit `77c993d`) and to bring over what is missing. The whole comparison is in `docs/nix-daw-os-comparison.md`; D-046 to D-050 hold the decisions.
- **DAW mode** (on for new projects). A small service watches for music programs. While one runs, the CPU stays at full speed and awake and the sound card's interrupts go first; when it closes, every changed value goes back. `daw-mode on|off|auto|status` switches it by hand, for members of the `audio` group. It complements the performance governor (a static setting); it does not replace it.
- **Latency Checker** (on). Measures interrupts, driver work and wake-up times for some seconds and says in plain words what is in the way. A status icon in the top bar shows DAW mode and starts the measurement.
- **Off by default:** `nohz_full=all`, the small power-saving parameters, and `idle=poll`, which warns (`CMP-IDLEPOLL`) because every core runs at full power all the time.
- **PipeWire:** 32 to 2048 samples and 44.1 to 192 kHz are offered, and PipeWire can follow the rate of the program that plays. 32 shows a note (`CMP-SMALL-QUANTUM`).
- **Old projects** keep all of it off, because their confirmed recipe was written without it.

### D-047 Windows plug-in installers, Windows parts and WineASIO (2026-12-23)
- **WineASIO** (on with Wine). Compiled in a temporary root from commit `b5e6681`, against the Wine version of the image, and linked to PipeWire's JACK library. It is listed in Wine's own `wine.inf`, so every new Windows folder has the ASIO driver without a step by the user. 64-bit only: Windows DAWs of today are 64-bit, and the 32-bit driver would need a second set of build tools.
- **"Install Windows plug-ins"** (on with Wine). A window that runs any number of `.exe` and `.msi` installers one after another, without questions where the installer's maker is known.
- **The user's own files** (none by default). The recipe names each by path and SHA-256, and the build copies it only when the hash still matches. They wait in the window above, or install by themselves at the first sign-in. The live session never installs them. `CMP-WINDOWS-REDIST` warns that most makers do not allow passing installers on.
- **Windows parts** (none by default) come from their makers through winetricks at the first sign-in, so nothing of Microsoft's is on the ISO.

### D-048 More choices for the look (2026-12-23)
Interface and terminal fonts, pointer, pointer size, 28 terminal colour schemes or 16 colours of your own, terminal opacity, the strength of the glass effect, the programs in the dock, an own picture for the boot menu, the two DAW-OS icon packs and an own icon pack as a zip.
- Every font and pointer is a package of both LTS archives, so nothing new is fetched for them.
- An own icon zip is unpacked with checks: no paths outside its folder, no programs, a limit on its size.
- The default for each choice is the image as it was before.
- **Kept as it is:** the default icon pack stays the same (D-028). The DAW-OS packs are the owner's own artwork and suit an ISO that is shared.

### D-049 The system's name, language and restart after a crash (2026-12-23)
- **Name** (on for new projects). Settings and the boot menu show the project's name and version. Only `PRETTY_NAME`, the logo and the web page change in `os-release`; `ID`, `NAME` and `VERSION_ID` stay Ubuntu's, because apt, the release upgrade, snaps and the boot loader read them. A small script puts the name back after an update of `base-files`.
- **Language, keyboard, time zone** (Ubuntu's own by default). The live system starts with them. The language is written to `/etc/locale.conf`, which systemd and the desktop read; `/etc/default/locale` stays Ubuntu's link to it. The installer still asks, and its answers win on the installed system.
- **Restart after a crash** (on for new projects). `panic=30` restarts 30 seconds after a kernel panic, and systemd uses a hardware watchdog where the machine has one.
- **Not taken:** the QR code on the crash screen, because Ubuntu's kernels are built without it.

### D-050 History, settings zip and software list (2026-12-23)
- Every finished build keeps its settings and recipe in `<project>/history`. Bringing them back also brings back the date of the Ubuntu packages (D-031). What they replace goes into the history first.
- **Export settings** writes one zip with every choice, the pictures and the icon zip. Windows installers and the paths of the computer are never in it. **Import settings** checks the whole zip before it writes anything, and keeps the project's name, source ISO, folders and Windows files. Shell steps of an imported zip are shown at the gate like every other (rule 3).
- Beside each ISO: `<iso>.software.csv` lists every package with version, licences and home page, and `<iso>.build.json` says which settings, sources and packages made it.
- **Not taken:** the button that deletes old ISOs. The history shows which ISO files are still there and how large they are; deleting stays with the user.
