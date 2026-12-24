# User guide

ISO Builder turns a stock **Ubuntu Desktop** ISO into your own bootable ISO with the WhiteSur look, a low-latency audio setup, legacy-hardware support and, optionally, Windows `.exe`, `.msi` and `.msix` support through Wine.

**Supported source releases:** 24.04 LTS (tier 1) and 26.04 LTS (tier 2) are the tested ones. 24.10, 25.04, 25.10 and 26.10 (interim releases) are accepted as **experimental**: they go through the same engine, but nobody has booted a build from them yet, and the first three are past end of life, so the build takes their packages from `old-releases.ubuntu.com`. The Review page lists them as warnings. 26.10 has GNOME Shell 51: the login-screen theme, Rounded Window Corners, Search Light and dock magnification are not offered there, and the WhiteSur Shell theme is unchecked.

## What you need
- **Windows 11 x64** with WSL2 and an Ubuntu distro (`wsl --install -d Ubuntu-24.04`), or **Linux x64** with `sudo`.
- In the build environment: `xorriso squashfs-tools python3 python3-yaml gpgv curl git sassc libglib2.0-dev-bin libxml2-utils util-linux qemu-system-x86 ovmf`. The pre-flight check lists what is missing and the command to install it.
- About 40 GB free on the Linux side (WSL's ext4 disk, never `/mnt/c`) and 8 GB RAM. (Pre-flight asks for 60 GiB free and 4 processors as its safe margin.)
- Or run the **Linux app inside WSL2** and use it on the Windows desktop through WSLg: no sudo password, Windows paths accepted, the finished ISO lands in `C:\Users\<you>\isobuilder-output`. Setup: [`linux-wsl2-app.md`](linux-wsl2-app.md).
- The ISO and its `SHA256SUMS` / `SHA256SUMS.gpg` from releases.ubuntu.com, in the same folder.

## The wizard
1. **Project and source ISO.** The ISO is checked against the signed checksums before anything else.
2. **Sources.** The three official Ubuntu lines are locked.
3. **Official Ubuntu apps** and 4. **GitHub apps** fill one Selected apps box. GitHub picks are pinned to a commit and placed as zips on each new user's desktop. Page 3 starts with a list of music software (Ardour, LSP, Calf and x42 plug-ins, Dragonfly Reverb, Carla and more), with "Select all".
5. **Included and options.** The theme and legacy support are always on; audio and Wine are on by default; Penguins' Eggs, iLok (only on 24.04 to 25.04) and yabridge (only on 24.04) are opt-in or unavailable, with the reason shown. Ticking iLok also installs Wine 9.4 in `/opt/wine-9.4`, compiled from its official source during the build, which takes much longer and makes the ISO larger. On page 6 the Wine version is picked from the versions of the ISO's release. "Disable automatic Ubuntu updates" is on by default (recommended for WhiteSur & Audio Workstations): the built system never updates by itself, so the theme and audio tuning stay as built. Run Software Updater or `sudo apt update && sudo apt upgrade` yourself for security fixes, and `snap refresh` for snaps. Untick it to keep Ubuntu's automatic updates. "Your Windows software" is at the bottom of this page, see [below](#your-windows-software).
6. **Customize.** Theme colour, accent, opacity and dock; audio, legacy, Wine, removals.
   - **Background select:** the builder's wallpaper (default), "Ubuntu-DAW (GTK Edition)", "Ubuntu-GTK-DAW-ISO-Builder", your own JPG or PNG, or Ubuntu's own.
   - **Change icon pack:** the macOS 27 icons (default), WhiteSur, or Ubuntu's Yaru. For the default pack you can point at your own copy; left empty, the build downloads it (about 250 MB). Those icons have no licence: do not publish or sell an image that holds them. The two DAW-OS packs, WhiteSur and Yaru can be shared. "My own icons (zip)" takes an icon theme as a zip.
   - **Fonts and pointer, Terminal, Programs in the dock:** each starts with "Ubuntu's own" or "Usual", which changes nothing. "My own colours" for the terminal starts from the scheme you chose last.
   - **Name, language and start:** the name and logo that Settings and the boot menu show, the language, keyboard and time zone of the live system (the installer still asks), and a restart after a crash.
7. **Theme addon.** One checkbox per WhiteSur add-on from `docs/whitesur-addons-report.md`, with "Turn all on" and "Turn all off".
   - On by default: Blur my Shell, Inter font and smooth text, space-bar file preview, magic lamp minimise, rounded window corners, the top-bar system menu, the Ctrl+Space search launcher, and the builder's own wallpaper.
   - Off by default: glass effect (clear, refracting glass on the top bar, dock, menus, quick settings, notifications and volume pop-ups; needs a GPU; tune it later in the Extensions app under Liquid Glass), global menu bar (GNOME Shell 48 and newer, so 25.04 and later), dock magnification (replaces Ubuntu Dock with Dash2Dock Lite, so the dock settings on page 6 no longer apply), login screen theme, Firefox theme (copied into each Firefox profile at the next login after Firefox first runs), boot menu theme (installed system only, shown for 3 seconds), and Flatpak apps (installs Flatpak and themes Flatpak apps; add Flathub yourself).
   - The glass effect has a strength once it is on, and the boot menu theme takes your own picture.
   - An add-on the ISO cannot take is greyed out with the reason. The "Not offered" group lists what was left out and why: the WhiteSur wallpapers (copies of another vendor's artwork), a boot splash, a sound theme and the newer WhiteSur-based theme.
8. **Kernel adjustments.** The audio settings of the finished system. DAW mode and the Latency Checker are on, see [below](#daw-mode-and-latency-checker). Every item with its source: [`audio-tuning.md`](audio-tuning.md).
9. **Review.** Errors block the next step; most have an "Apply fix" button. "Simulate with apt" tries the install in a copy of the stock image.
10. **Confirm recipe.** Read the recipe and every generated file, tick "I have checked this recipe", write it.
11. **Build.** Stages, log, Cancel. Build again to resume: finished stages are skipped.
12. **Result.** ISO path, SHA-256, and every check as passed, failed or not run with the reason. Beside the ISO are `<iso>.software.csv` (every program with version and licence) and `<iso>.build.json` (which settings and sources made it).

## History and sharing

**History and sharing** in the side bar lists every finished build. **Use these settings** brings back the settings of one, with the date of its Ubuntu packages, so the same versions are installed again. The settings you had are kept as a new entry.

**Export settings** writes one zip with every choice, your pictures and your icon zip. Your Windows installers and the folders of your computer are not in it. **Import settings** reads such a zip into the open project and keeps its name, source ISO, folders and Windows files. A zip from someone else can hold shell steps: read page 10 before you confirm.

## DAW mode and Latency Checker

- **DAW mode** tunes the computer while a music program runs and undoes it when the program closes. It knows the usual programs, Windows ones under Wine too; page 8 takes more names. In the built system, `daw-mode status` shows what it does, and `daw-mode on`, `off` and `auto` switch it.
- **Latency Checker** is in the menu and behind the icon in the top bar. It measures for some seconds and says whether the computer is ready for music, and which driver or program is in the way.

## Your Windows software

Needs Wine. On page 5:

- **WineASIO:** Windows music programs find an ASIO driver named WineASIO, which plays through PipeWire. A Windows folder (Wine prefix) that you bring along from another system gets it with `WINEPREFIX=<folder> wineboot -u`.
- **Installers:** pick any number of `.exe` and `.msi` files. In the built system they wait in **Install Windows plug-ins**, where you can add more files, or they install by themselves at the first sign-in. For a kind of installer the builder does not know, type the maker's switches for an installation without questions, or answer its window.
- **Programs that need no installation** get a menu entry.
- **Windows parts** such as Visual C++ are downloaded from their makers at the first sign-in.

Nothing is installed in the live session. The log of the first sign-in is in `~/.local/share/windows-programs/first-start.log`.

## Windows apps

With Wine on (the default) and "Open Windows apps like native apps" ticked (also the default, page 5), the built system treats Windows programs like its own:

- **`.exe`, `.msi`, `.lnk`, `.bat`:** double-click in Files to run them with Wine. Installers put their shortcuts in the app grid as usual.
- **Terminal:** `chmod +x setup.exe && ./setup.exe` works, or run `wine-run setup.exe`.
- **`.msix`, `.appx`, `.msixbundle`, `.appxbundle`:** double-click to install. The app appears in the app grid. `msix-install --list` shows what is installed and `msix-install --remove <Name>` removes it.

Only classic Windows desktop programs can run. Microsoft Store (UWP) apps, ARM-only packages and encrypted Store downloads are refused with the reason. If an MSIX app needs Microsoft's Visual C++ runtime, run `winetricks vcrun2022` once.

### Win32 subsystem

"Win32 subsystem" on page 5 is on for new projects; a project saved before it existed keeps it off until you tick it. In the built system:

- `win32-subsystem status` shows every layer: the Linux kernel, its NT sync driver, wineserver (objects and registry), the native API, the Win32 DLLs and the window drivers.
- `win32-subsystem test` starts a small Windows program and checks that it reaches System32, the registry and Ubuntu's files, and whether waits run in the Linux kernel. It uses a temporary Wine prefix and leaves yours alone.
- `win32-subsystem check` lists which functions of Impossible SDK's list the installed DLLs have. It shows that a function exists, not that it behaves as on Windows.

Whether Wine uses the kernel's NT sync driver depends on the Ubuntu release. On 26.04 the default Wine uses it. On 24.04 none of the WineHQ versions we checked does, so page 5 only says so and there is nothing to switch. Windows programs run either way. Windows drivers (`.sys`) cannot run.

## Command line
`isobuilder-cli new|generate|check|dry-run|build|verify|diag|history|share|windows --project <folder>`; on Windows `Build-Iso.ps1 -Project <folder> [-Confirm]`. `build` boots the ISO four times by default (BIOS, UEFI, and both again at the legacy RAM floor); `--floor-boot=false` skips the floor pair and `--boot-test=false` skips all boots. The build first checks free disk against a plan computed from the source ISO (shown on the build page and by `isobuilder-cli preflight --project <folder>`) and stops with exit code 10 when it does not fit; afterwards it deletes the boot test's copy of the ISO unless `--keep-work` is given (D-042). Only one build of a project runs at a time; a second one stops with exit code 16 and says which process holds it. Builds run in a private namespace, so a crash or a killed builder leaves no mounts behind (D-023). Exit codes: `docs/exit-codes.md`. Errors and their fixes: `docs/errors.md`.

## Troubleshooting
- **WSL distro will not start:** `wsl --shutdown`, open it again; then `wsl --update` and restart Windows.
- **Linux app in WSL2 (no window, blank window, "root is not available", work folder on a Windows drive):** see the troubleshooting list in [`linux-wsl2-app.md`](linux-wsl2-app.md).
- **Build stopped:** the message names the stage, the error code and what to do. Fix it and build again.
- **Leftover mounts:** the next build unmounts them first; if that fails, `wsl --shutdown` (Windows) or reboot (Linux).
- **Rate limit on GitHub search:** wait until the time shown, or save a personal access token (kept in the OS keyring only).
- **Need help:** "Copy diagnostics bundle" (or `isobuilder-cli diag`) writes a zip with secrets, e-mail addresses and user names masked.

## Sharing your ISO
If you plan to share the ISO, read the redistribution notice in the recipe: Ubuntu's trademark policy applies to remixes, and some components (WhiteSur, Blur my Shell) carry their own licences, listed in `docs/licences.md` and inside the image.
