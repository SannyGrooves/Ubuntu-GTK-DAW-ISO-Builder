# Nix-DAW-OS compared with this builder

Read on 2026-12-23: Nix-DAW-OS at commit `77c993d` (NixOS with KDE Plasma) and this builder (Ubuntu with GNOME). The
question was which features of Nix-DAW-OS were missing here. The decisions are D-046 to D-050 in
[`decisions.md`](decisions.md).

## Brought over

| Feature of Nix-DAW-OS | Here | Where |
|---|---|---|
| DAW mode: tune while a music program runs, undo afterwards | `daw-mode` service and command, on by default | page 8 |
| Latency Checker with report, and its tray icon | `latency-check`, the "Latency Checker" program, an icon in the top bar | page 8 |
| Tickless kernel, idle polling, small power-saving switches | `nohz_full=all`, `idle=poll`, four kernel parameters; all off by default | page 8 |
| Audio blocks from 32 samples, rates up to 192 kHz, rate switching | the same | page 8 |
| Music software list with "Select all" | the 13 entries that are Ubuntu packages | page 3 |
| WineASIO | compiled for the image's Wine, in every new Windows folder | page 5 |
| Plug-in installer window, installers on the ISO, first-start installs | the same, as a GTK window | page 5 |
| Windows programs on the ISO, Windows parts | the same | page 5 |
| DAW-OS icon packs, own icon pack as a zip | two more packs and "My own icons" | page 6 |
| Fonts, pointer, terminal colours and opacity, dock programs | the same choices, from Ubuntu packages | page 6 |
| Glass strength | three steps or own values for the glass effect | page 7 |
| Own boot menu picture | for the boot menu theme | page 7 |
| Name, logo and web page of the system | in Settings and the boot menu | page 6 |
| Language, keyboard and time zone | for the live system | page 6 |
| Restart after a crash | `panic=30` and the hardware watchdog | page 6 |
| History of builds, restore | "History and sharing" | side bar |
| Settings zip: export and import | the same | side bar |
| Software list as CSV, record of each build | beside every ISO | result |

## Was here already

Source and package pinning, a gate before anything is written, resume and cancel, boot tests under BIOS and UEFI, Wine,
yabridge, the real-time setup (limits, `threadirqs`, `preempt=full`, rtirq, governor, C-states, `nosmt`, mitigations),
zram, wallpapers, dock position and size, the glass effect itself, automatic updates off, and a check of the settings
before a build.

## Not brought over, and why

| Feature of Nix-DAW-OS | Why not |
|---|---|
| Realtime and newest kernel | Ubuntu's installer takes the kernel from the ISO's own package pool, so another kernel means rebuilding that pool too. The standard kernel with `preempt=full rcu_nocbs=all` is Ubuntu's own low-latency setup (C1-3, D-036). On 26.04 `sudo apt install linux-realtime` adds the realtime kernel after installation |
| JACK2 server | PipeWire's JACK layer does this job (D-033) |
| Surge XT and other programs without an Ubuntu package | Only signed archive packages are preselected; a Windows or GitHub version can be added by hand |
| System generations, rollback at the boot menu | A NixOS mechanism. Ubuntu has no counterpart that fits a remastered ISO |
| Keep or discard an update of the package list | The package date in the recipe does this here: it only changes when you change it (D-031) |
| RustyFiles, KWin effects, Plasma themes, SDDM, Breeze settings | Made for KDE Plasma |
| Own accent colours | WhiteSur draws its accents as pictures in fixed colours |
| Boot splash | It is part of the installer's start file, which stays as Ubuntu made it (`whitesur-addons-report.md`) |
| QR code on the crash screen | Ubuntu's kernels are built without it |
| 32-bit WineASIO | Needs a second set of build tools; Windows DAWs of today are 64-bit |
| Own disk installer | Ubuntu's installer is used |
| Button that deletes old ISOs | The history lists them with their size; deleting stays with you |
| Signed releases | Needs a signing key of the owner |
