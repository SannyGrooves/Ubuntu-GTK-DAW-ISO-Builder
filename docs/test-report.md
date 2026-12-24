# Test report

Every check is `passed`, `failed` or `not run` with the reason (rule 6). A feature counts as working only with
evidence from a booted ISO.

## Phase 0 spike, Ubuntu 24.04.5.1 — 2026-12-13

**Environment:** cloud Linux container (Ubuntu 24.04 host, root, 4 vCPUs, 15 GiB RAM, **no KVM**), QEMU 8.2
software emulation (TCG), 4 vCPUs and 4 GiB for the guest, `-vga std`, SeaBIOS and OVMF 4M (non-secure-boot
firmware). Not the owner's Windows machine; WSL2 not run (E-001).

**Source ISO:** `ubuntu-24.04.5.1-desktop-amd64.iso`, 6,250,332,160 bytes, SHA-256
`4da4a0c9035da8e68a59a838674f403f0a54472c78a83b4fb7f78d03588f85a7` — matches `SHA256SUMS`; signature good
(Ubuntu CD Image Automatic Signing Key 2012).

**Output ISO:** 6.15 GB (run 3: 6,147,848,192 bytes). Test ISO only: serial console on the kernel command line
and a marker unit in the live layer.

### Runs

Each run starts from a fresh extraction (`run-all.sh`). Fixes between runs came from what the booted ISO showed.

| Run | Change | SeaBIOS boot | OVMF boot | Live session |
|---|---|---|---|---|
| 1 | first build (`-cpu max`) | passed, marker after 491 s | not run (fixed bugs first) | GNOME Shell showed "Oh no! Something has gone wrong" (screenshot `docs/evidence/run1-bios-session.png`); `/etc/skel/.config/gtk-4.0/gtk.css` **dangling** |
| 2 | relink GTK4 files; journal capture | passed, 831 s (CPU shared with the control boot) | passed, 500 s | journal: Blur my Shell failed (`schemas/gschemas.compiled` missing); llvmpipe segfault → "GNOME Shell crashed with signal 11"; installer snap aborted |
| control | **stock** 24.04.5.1 ISO, same QEMU (`-cpu max`, 2 vCPUs) | — | — | "Sorry, Ubuntu 24.04 has experienced an internal error" over the failed-session screen (`docs/evidence/control-stock-iso-1200s.png`): the crash is the emulator, not our changes |
| 3 | compile Blur my Shell's own schemas; guest CPU `qemu64,+ssse3,+sse4.1,+sse4.2,+popcnt,+cx16` (x86-64-v2 level) | passed, 511 s | passed, 501 s | GNOME Shell started, WhiteSur Shell theme loaded, no crash and no extension errors in the journal; installer window open (`docs/evidence/run3-bios-live-desktop.png`, `run3-uefi-live-desktop.png`) |

### Checks (run 3)

From `spikes/40-theme-check.sh` (full output and serial logs in `docs/evidence/spike-run3/`):

```
exists /usr/share/themes/WhiteSur-Dark           passed   
exists /usr/share/themes/WhiteSur-Light          passed   
exists /usr/share/icons/WhiteSur-dark            passed   
exists /usr/share/icons/WhiteSur-cursors         passed   
exists /etc/skel/.config/gtk-4.0/gtk.css         passed   
extension user-theme@gnome-shell-extensions.gcampax.github.com passed   lists Shell 46
extension blur-my-shell@aunetx                   passed   lists Shell 46
extension ubuntu-dock@ubuntu.com                 passed   lists Shell 46
exactly one dock                                 passed   
live bios: gtk-theme = 'WhiteSur-Dark'           passed   
live bios: icon-theme = 'WhiteSur-dark'          passed   
live bios: cursor-theme = 'WhiteSur-cursors'     passed   
live bios: color-scheme = 'prefer-dark'          passed   
live bios: user-theme name = 'WhiteSur-Dark'     passed   
live bios: dock-position = 'BOTTOM'              passed   
live bios: blur-my-shell@aunetx                  passed   
live bios: user-theme@gnome-shell-extensions.gcampax.github.com passed   
live bios: ubuntu-dock@ubuntu.com                passed   
live bios: no extension errors                   passed   
live bios: GNOME Shell session                   passed   no crash in the journal
live bios: gdm active                            passed   
live uefi: gtk-theme = 'WhiteSur-Dark'           passed   
live uefi: icon-theme = 'WhiteSur-dark'          passed   
live uefi: cursor-theme = 'WhiteSur-cursors'     passed   
live uefi: color-scheme = 'prefer-dark'          passed   
live uefi: user-theme name = 'WhiteSur-Dark'     passed   
live uefi: dock-position = 'BOTTOM'              passed   
live uefi: blur-my-shell@aunetx                  passed   
live uefi: user-theme@gnome-shell-extensions.gcampax.github.com passed   
live uefi: ubuntu-dock@ubuntu.com                passed   
live uefi: no extension errors                   passed   
live uefi: GNOME Shell session                   passed   no crash in the journal
live uefi: gdm active                            passed   
installed system (after the installer)           not run  U14: installer automation is not part of the spike
```

Boot structure: the rebuilt ISO's El Torito/system-area report equals the source's apart from file name and EFI-partition offsets (`el_torito.txt` vs `out-el_torito.txt`). `casper-md5check` finished in the live session (UEFI log).

### Timings and disk (run 3, 4 vCPUs, no KVM)

| Step | Seconds |
|---|---:|
| verify (sha256 + gpgv) | 13 |
| analyze + extract + merge | 95 |
| fetch pinned sources (cached) | 0 (first fetch: a few seconds) |
| chroot customization (theme stack + 1 package) | 32 |
| mksquashfs root, zstd default level (6.6 GB → 2.86 GB) | 141 |
| mksquashfs live layer (1.9 GB → 1.24 GB) | 34 |
| xorriso | 18 |
| **ISO built, total** | **about 6.5 minutes** |
| boot to the marker, SeaBIOS (TCG, 4 vCPUs) | 511 |
| boot to the marker, OVMF (TCG, 4 vCPUs) | 501 |

Peak work tree: 20 GB (`root` 6.6 GB, `live` 1.9 GB, ISO tree incl. new squashfs, output ISO 6.15 GB), plus the
6.25 GB source ISO. Network-bound steps (apt in the chroot) took about 35 s on this link.

### Not run, with the reason

| Check | Why |
|---|---|
| Installer run and installed-system boot (U14) | Installer automation not attempted in Phase 0; the GSettings defaults, `/etc/skel` and the `audio` group after install are therefore unverified. |
| `gnome-extensions list --enabled` in the user session | The marker unit runs as a system service; it reads the effective defaults (`gsettings` memory backend with `XDG_CURRENT_DESKTOP=ubuntu:GNOME`) and the Shell journal, not the user session's enabled list. |
| GTK3, GTK4/libadwaita and Snap app theming | Needs screenshots of apps in the user session (Phase 4). |
| KVM boot timings, constrained-machine boots (U9) | No `/dev/kvm` in this environment. |
| 26.04.1 rebuild and boot | Not downloaded in this session (time); the dict form of `install-sources.yaml` is not yet handled. |
| WSL2 run | E-001 on the owner's machine. |
| Secure Boot (OVMF `secboot`) | Not tried; the shim/GRUB files were not modified, so it is expected to behave like the stock ISO. |

Note: the serial logs and boot.txt in `docs/evidence/spike-run3/` had their carriage returns converted to line feeds so the repo hygiene check passes. The content is otherwise unchanged.

## Product build, Ubuntu 24.04.5.1 — 2026-12-13 (phases 1–13)

**Environment:** same cloud Linux container as the spike (4 vCPUs, no KVM), CLI `isobuilder-cli build` from branch
`phases-01-13`, root through the Linux adapter. Not WSL2 (E-001).

**Project:** `Studio Desk` / `studio-desk`, version 2026.12.13, defaults (theme, audio, legacy) plus `qjackctl` and one
shell step; **Wine and yabridge off** because `dl.winehq.org` is not reachable from this container (D-014).
Created with `isobuilder-cli new`, recipe written with `generate --confirm`.

### Runs

| Build | Result | Cause | Fix |
|---|---|---|---|
| 1 | failed at `theme` | WhiteSur `--silent-mode` needs root | run as `nobody` without it (D-011) |
| 2 | failed at `manifest` | `null` lists from Go read as `None` in Python | `(x or [])` |
| 3 | **ISO built**; BIOS and UEFI boots reached the live desktop | — | — |

### Build 3 timings (TCG, no KVM)

| Stage | Time |
|---|---|
| verify-source + analyze | 5 s |
| extract (ISO tree + unsquashfs) | 89 s |
| fetch-pinned (cached) + chroot-up | 9 s |
| theme (outside build + install) | 14 s |
| audio, legacy, apps | 21 s |
| manifest, live layer, boot | 1 s |
| squash (zstd, 128K) | 203 s |
| iso (xorriso) + structure verify | 47 s |
| boot test BIOS / UEFI | 601 s / 670 s (incl. test-copy build) |

**Output:** `studio-desk-2026.12.13-amd64.iso`, 6,212,712,448 bytes, SHA-256
`7f54922175a84d9cf926244fd04f7993298376ac66b230825abe6c74c88db1d6`.

### Verification (`verify.json`, `docs/evidence/build3/`)

**60 passed, 0 failed, 7 not run.**

- ISO: 12 structure checks passed (label, El Torito BIOS and UEFI, `md5sum.txt`, `casper/SHA256SUMS`, one install source, layers).
- Boot: SeaBIOS and OVMF both reached GDM and the live session (`docs/evidence/build3-bios-live.png`, `build3-uefi-live.png`).
- Theme: `WhiteSur-Dark` GTK and Shell, `WhiteSur-dark` icons, `WhiteSur-cursors`, `prefer-dark`, dock BOTTOM at 48 px,
  six extensions in `enabled-extensions`, 0 extension errors, GTK4 files in `/etc/skel`.
- Audio: kernel command line `threadirqs preempt=full usbcore.autosuspend=-1`; limits file; live user in `audio` with
  rtprio 95 and memlock unlimited; audio-group unit enabled; swappiness 10; rtcqs 0.6.7 ran (threaded IRQs OK; the
  mitigations warning is expected).
- Legacy: adaptive effects reduced ("no GPU render node"), animations off; zram not started (6 GiB VM above the
  4096 MiB limit, as designed).

**Not run, with the reason:**
- `pipewire-quantum` (BIOS, UEFI): PipeWire's own `vm.overrides` raise min-quantum to 1024 inside a VM, so quantum 128
  cannot be observed (D-013). The build's first evaluation reported this as **failed**; after reading `pipewire.conf`
  the check was changed to report not run in a VM and `verify` was run again on the same reports.
- `governor` (BIOS, UEFI): no cpufreq in the VM.
- `latency` (BIOS, UEFI): needs audio hardware.
- `install`: installer and installed-system boot not automated (U14; `docs/manual-install-test.md`).
- Wine, yabridge, iLok: not built in this session (D-014).

Also observed: `gnome-extensions list --enabled` for the live user shows four extensions; Blur my Shell is switched off
by the adaptive-effects script (no GPU), and the desktop-icons extension (`ding`) is not loaded in the live session.

## Build 4: lean build with floor boots, Ubuntu 24.04.5.1 — 2026-12-14

**Project:** `studio`, legacy `lean` on (D-019), Wine off (D-014), `qjackctl` and one shell step. Same container (4 vCPUs, no KVM).

**Output:** 5,709,985,792 bytes (build 3: 6,212,712,448), SHA-256
`c4b921288025255e58b22674efd5f0e932e03caf7a755a365db48a28ff45d814`. Extracted root 4.5 GB, live layer 1.8 GB.
Extract 90 s, squash about 2.6 min, ISO 35 s.

| Boot | Machine | Result | Time |
|---|---|---|---|
| BIOS | 6144 MiB, 4 vCPU | live desktop | 562 s |
| UEFI | 6144 MiB, 4 vCPU | live desktop | 571 s |
| BIOS floor | 4096 MiB, 2 vCPU | live desktop | 791 s |
| UEFI floor, first run | 4096 MiB, 2 vCPU | **failed** `one-dock`: "Failed to connect to GNOME Shell" | 780 s |
| UEFI floor, rerun | 4096 MiB, 2 vCPU | live desktop, 4 extensions listed | 801 s |

The first UEFI floor failure was the check itself: it asked GNOME Shell for its extensions before the Shell answered on
2 vCPUs (`docs/evidence/build4/serial-uefi-floor-first.log`). `boot-check.sh` now retries for up to 5 minutes while the
answer is "Failed to connect". Only that boot was run again.

**Verification (`docs/evidence/build4/verify.json`): 112 passed, 0 failed, 13 not run.** At the floor zram is active,
swappiness is 100 and adaptive effects report "reduced: RAM below 4096 MiB, no GPU render node"; rtcqs warns that
swappiness 100 is high, which is expected with zram (D-010). Not run: governor, PipeWire quantum and latency on each of the
4 boots (reasons as in build 3), and the install test (U14).

Observed, not judged: the UEFI floor screenshot (`docs/evidence/build4-uefi-floor-live.png`) shows the installer window in
a light style and an "Unable to lock" notice; build 3 showed it dark.

## Build 5: Ubuntu 26.04.1 — 2026-12-14

**Source:** `ubuntu-26.04.1-desktop-amd64.iso`, `sha256sum -c` against `SHA256SUMS` OK, signature passed.
**Project:** `studio26`, defaults plus `qjackctl`; Wine and yabridge off (D-014). Floor boots skipped (`--floor-boot=false`)
to save time; they were run on build 4.

| Run | Result | Cause | Fix |
|---|---|---|---|
| `new` | empty GNOME Shell version and kernel config | 26.04 layout (D-021) | read both layers and both manifest styles |
| 1 | failed at `chroot-up` | the root's `cdrom.sources` (`file:///cdrom`) breaks `apt-get update` | park it during the build (D-022) |
| 2 | **ISO built**; BIOS and UEFI reached the live desktop | — | — |

Analysis: Ubuntu 26.04 (resolute), GNOME Shell 50 (50.1 in the boot), kernel with dynamic preemption, `install-sources.yaml`
in dict form (kept, "one source, dict form kept"). There is no WhiteSur Shell theme for Shell 50, so the Shell keeps
Ubuntu's own theme (finding `CMP-THM-SHELL-NATIVE`); GTK, icons and cursors are WhiteSur.

**Output:** `studio26-2026.12.14-amd64.iso`, 6,390,632,448 bytes, SHA-256
`9ddf213260157438637cb6379ba627ba5cfc898f807b7dc3d6609e30a3d546d7`. Extracted root 8.0 GB, live layer 854 MB.
Extract to ISO about 7 min (squash 3.6 min); boots BIOS 670 s, UEFI 690 s (6144 MiB, 4 vCPU, TCG).

**Verification (`docs/evidence/build5-26.04/verify.json`): 60 passed, 0 failed, 7 not run** (exit code 22, "a check could
not run"). The same checks as build 3 are not run, for the same reasons. Screenshots: `docs/evidence/build5-26.04-bios-live.png`,
`build5-26.04-uefi-live.png` (the "Welcome to Ubuntu" installer over the desktop; the dock is not visible behind it).

## v2 U0 baseline: Ubuntu 24.04.5.1 — 2026-12-14

`main` at `475a35d`, with the build 3 settings and boot tests for both firmwares. **62 passed, 0 failed, 7 not run.** The two new checks are the zram checks, added with the floor boots (D-020).

ISO: 6,212,745,216 bytes, SHA-256 `02748b3a48806847666302b57b2533d1fcc0eca68c21503b92afb0f1b0a8bf26`. It is not byte-identical to build 3, because the apt packages float (P3).

| Stage | Time |
|---|---|
| Extract | 59 s |
| Squash | 165 s |
| ISO and structure verify | 40 s |
| Boot BIOS | 511 s |
| Boot UEFI | 511 s |

Peak disk was about 28.4 GiB above the starting point. Details are in `docs/phases/v2-u0-baseline.md`, and the evidence is in `docs/evidence/v2/u0/`.

### Other test runs

- `go test ./...`: 30 packages pass on Linux (Go 1.27.5). `GOOS=windows go vet` of `internal/` and `cmd/` and a
  Windows build of the desktop app succeed (cross-compiled; not run on Windows).
- `node frontend/test/wizard-e2e.mjs`: 15 of 15 steps pass (Chromium, fake engine). Screenshot `docs/evidence/wizard-result-page.png`.
- `shellcheck -x` clean on `engine/`; hygiene and host-scope checks pass.

## Features from Nix-DAW-OS: Ubuntu 24.04.5.1 — 2026-12-24

Same kind of machine as above (4 vCPUs, no KVM). The project had nearly every new option on: German language, keyboard
and time zone, own name and logo, DAW-OS Glass icons, other fonts and pointer, `nohz_full` and the power-saving
parameters, DAW mode, Latency Checker, Wine Staging 9.21 with WineASIO and yabridge, and one plug-in installer and one
program of the user. Evidence: `docs/evidence/nix-daw-os/24.04.5.1/`.

- **Result:** 126 checks passed, 0 failed, 7 not run. BIOS booted in 641 s, UEFI in 661 s.
- **Found by the first boot and fixed:** the desktop was English, because systemd reads `/etc/locale.conf` and only
  `/etc/default/locale` had been written. The checks for WineASIO and the Win32 subsystem asked the wrong question, and
  the one for the Latency Checker took seven minutes.
- **How it was built:** in three runs, not one. After the language fix the build went on from the "system" stage in the
  same root, so the theme, audio and Wine stages did not run again.
- **Fixed afterwards, not booted again:** the Latency Checker's icon was in the top bar twice in the UEFI boot, because
  it started before the AppIndicators extension. It now waits for it; tested with a stand-in for the extension.
- **Not tried in a booted ISO:** the plug-in window, the installation at the first sign-in, a music program switching
  DAW mode on by itself, `idle=poll`, the glass effect and the boot menu picture (they need a GPU or an installed
  system), and any of these options on 26.04.

## Verification results on record

<!-- generated:builds (isobuilder-cli report; do not edit by hand) -->
Every `verify.json` under `docs/evidence/`, counted by `isobuilder-cli report`.

| Evidence | Passed | Failed | Not run | Info | Failed checks | Not-run checks |
|---|---:|---:|---:|---:|---|---|
| `build3` | 60 | 0 | 7 | 1 | — | `bios:governor`, `bios:pipewire-quantum`, `bios:latency`, `uefi:governor`, `uefi:pipewire-quantum`, `uefi:latency`, `install` |
| `build4` | 112 | 0 | 13 | 1 | — | `bios:governor`, `bios:pipewire-quantum`, `bios:latency`, `uefi:governor`, `uefi:pipewire-quantum`, `uefi:latency`, `bios-floor:governor`, `bios-floor:pipewire-quantum`, `bios-floor:latency`, `uefi-floor:governor`, `uefi-floor:pipewire-quantum`, `uefi-floor:latency`, `install` |
| `build5-26.04` | 60 | 0 | 7 | 1 | — | `bios:governor`, `bios:pipewire-quantum`, `bios:latency`, `uefi:governor`, `uefi:pipewire-quantum`, `uefi:latency`, `install` |
| `nix-daw-os/24.04.5.1` | 126 | 0 | 7 | 1 | — | `bios:governor`, `bios:pipewire-quantum`, `bios:latency`, `uefi:governor`, `uefi:pipewire-quantum`, `uefi:latency`, `install` |
| `v2/ilok-yabridge/final-build` | 79 | 0 | 9 | 1 | — | `bios:governor`, `bios:pipewire-quantum`, `bios:latency`, `bios:ilok`, `uefi:governor`, `uefi:pipewire-quantum`, `uefi:latency`, `uefi:ilok`, `install` |
| `v2/ilok-yabridge/first-build` | 77 | 0 | 9 | 1 | — | `bios:governor`, `bios:pipewire-quantum`, `bios:latency`, `bios:ilok`, `uefi:governor`, `uefi:pipewire-quantum`, `uefi:latency`, `uefi:ilok`, `install` |
| `v2/u0` | 62 | 0 | 7 | 1 | — | `bios:governor`, `bios:pipewire-quantum`, `bios:latency`, `uefi:governor`, `uefi:pipewire-quantum`, `uefi:latency`, `install` |
| `v2/u1` | 62 | 0 | 7 | 1 | — | `bios:governor`, `bios:pipewire-quantum`, `bios:latency`, `uefi:governor`, `uefi:pipewire-quantum`, `uefi:latency`, `install` |
| `v2/u4/24.04.5.1/build-1` | 71 | 0 | 7 | 1 | — | `bios:governor`, `bios:pipewire-quantum`, `bios:latency`, `uefi:governor`, `uefi:pipewire-quantum`, `uefi:latency`, `install` |
| `v2/u5/24.04` | 182 | 0 | 17 | 1 | — | `bios:governor`, `bios:pipewire-quantum`, `bios:latency`, `bios:ilok`, `uefi:governor`, `uefi:pipewire-quantum`, `uefi:latency`, `uefi:ilok`, `bios-floor:governor`, `bios-floor:pipewire-quantum`, `bios-floor:latency`, `bios-floor:ilok`, `uefi-floor:governor`, `uefi-floor:pipewire-quantum`, `uefi-floor:latency`, `uefi-floor:ilok`, `install` |
| `v2/u5/26.04` | 130 | 0 | 13 | 1 | — | `bios:governor`, `bios:pipewire-quantum`, `bios:latency`, `uefi:governor`, `uefi:pipewire-quantum`, `uefi:latency`, `bios-floor:governor`, `bios-floor:pipewire-quantum`, `bios-floor:latency`, `uefi-floor:governor`, `uefi-floor:pipewire-quantum`, `uefi-floor:latency`, `install` |
| `v2/u7/24.04.5.1` | 73 | 0 | 7 | 1 | — | `bios:governor`, `bios:pipewire-quantum`, `bios:latency`, `uefi:governor`, `uefi:pipewire-quantum`, `uefi:latency`, `install` |
<!-- /generated:builds -->
