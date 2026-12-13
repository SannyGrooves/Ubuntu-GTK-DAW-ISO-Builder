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
