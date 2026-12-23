# WhiteSur ISO Builder for Windows

WhiteSur ISO Builder turns a stock **Ubuntu Desktop** ISO into your own
bootable ISO with the **WhiteSur** look with a translucent top bar and dock, a **low-latency audio** setup, **legacy-hardware** support and,
optionally, Windows `.exe` support through **Wine**. The wizard runs on Windows; the build itself runs inside WSL2.

![The ISO Builder wizard](screenshots/00-start-light.png)

**Source releases:** 24.04 LTS and 26.04 LTS are tested. 24.10, 25.04, 25.10 and 26.10 are accepted as
experimental: nobody has booted a build from them yet, and the Review step warns about them (24.10 to 25.10 are
past end of life, so their packages come from Ubuntu's old-releases server).

## What is in this package

| File | What it is |
|---|---|
| `WhiteSur-ISO-builder.exe` | The desktop wizard (11 steps, from stock ISO to verified ISO) |
| `isobuilder-cli.exe` | The same engine without a window: `preflight`, `new`, `generate`, `check`, `dry-run`, `build`, `verify`, `diag` |
| `Build-Iso.ps1` | PowerShell wrapper over the CLI: preflight, generate, check, build in one go |
| `FEATURES.md` | Everything the app, the CLI and the script do |
| `screenshots/` | One picture per wizard step, light and dark (`NN-step-light.png`, `NN-step-dark.png`) |
| `LICENCES.md` | Licences of the components that end up in your ISO |
| `THIRD_PARTY_NOTICES.txt` | Licences of the Go libraries built into the two programs |
| `SHA256SUMS.txt` | Checksums of the programs above |

## What you need

- **Windows 11 x64** (Windows 10 22H2 works too) with **WSL2** and an Ubuntu distro.
- The **Microsoft Edge WebView2 Runtime**. It ships with Windows 11; on Windows 10 install it from Microsoft if the
  window stays blank.
- About **40 GB free** on the WSL disk and **8 GB RAM**.
- A stock Ubuntu Desktop ISO plus its `SHA256SUMS` and `SHA256SUMS.gpg` from releases.ubuntu.com, in one folder.

## Install

1. **Install WSL2 and Ubuntu** (PowerShell as Administrator, then restart when asked):

   ```powershell
   wsl --install -d Ubuntu-24.04
   ```

2. **Install the build tools inside Ubuntu** (open "Ubuntu 24.04" from the Start menu):

   ```bash
   sudo apt update
   sudo apt install -y xorriso squashfs-tools python3 python3-yaml gpgv curl git sassc \
     libglib2.0-dev-bin libxml2-utils util-linux qemu-system-x86 ovmf
   ```

3. **Unzip this package** to a normal folder such as `C:\Tools\ISO Builder`. Keep it out of OneDrive-synced folders.

4. **Check the download** (optional, PowerShell in that folder):

   ```powershell
   Get-FileHash .\WhiteSur-ISO-builder.exe -Algorithm SHA256
   ```

   Compare the hash with the line in `SHA256SUMS.txt`.

5. **Start `WhiteSur-ISO-builder.exe`.** The program is not code-signed yet, so Windows SmartScreen may say "Windows protected
   your PC". Choose **More info**, then **Run anyway**.

6. Click **Check build environment**. Everything should say `pass`; anything missing comes with the command that
   installs it.

## Build your ISO with the wizard

| Step | What happens |
|---|---|
| 1. Project and source ISO | Pick the ISO, a project folder, the OS name and id. The ISO is checked against Ubuntu's signed checksums first. |
| 2. Sources | The three official Ubuntu lines are shown and locked. |
| 3. Official Ubuntu apps | Search the Ubuntu archive and add apps to the Selected apps box. |
| 4. GitHub apps | Search GitHub; each pick is pinned to a commit. |
| 5. Included and options | Theme and legacy support are always on; audio and Wine are on by default. iLok (24.04 to 25.04) also installs Wine 9.4, compiled during the build, which takes much longer. **Disable automatic Ubuntu updates** is on by default (recommended for WhiteSur & Audio Workstations); untick it to keep Ubuntu's automatic updates. |
| 6. Customize | WhiteSur colour, accent, opacity and dock; **Background select** and **Change icon pack**; PipeWire quantum and sample rate; zram; the Wine version from those available for the ISO's release; removals. |
| 7. Theme addon | One checkbox per WhiteSur add-on, with **Turn all on** and **Turn all off**. Add-ons this ISO cannot take are greyed out with the reason. |
| 8. Review | Compatibility check. Errors block the next step; most have an **Apply fix** button. |
| 9. Confirm recipe | Read the recipe and every generated file, tick **I have checked this recipe**, write it. |
| 10. Build | Progress bar, live stages and log, **Cancel** any time; building again resumes where it stopped. |
| 11. Result | ISO path, SHA-256 and every check as passed, failed or not run, with the reason. |

## Theme add-ons (step 7)

On by default: Blur my Shell, the Inter font with smooth text, space-bar file preview, the magic lamp minimise
effect, rounded window corners, a system menu in the top bar, the Ctrl+Space search launcher and the builder's own
wallpaper (light and dark). The magic lamp and rounded corners turn themselves off on weak machines.

Off by default: the glass effect (clear glass on the top bar, dock, menus and pop-ups; needs a GPU), a global menu bar (25.04 and later), dock magnification (replaces Ubuntu Dock, so the dock settings on
step 6 no longer apply), the login screen theme, the Firefox theme, a boot menu theme on the installed system, and
Flatpak apps themed (installs Flatpak; add Flathub yourself).

## Background and icons (step 6)

- **Background select:** the builder's own wallpaper (default), "Ubuntu-DAW (GTK Edition)",
  "Ubuntu-GTK-DAW-ISO-Builder", your own JPG or PNG, or Ubuntu's own.
- **Change icon pack:** the default pack (27 application icons, downloaded during the build, about 250 MB, or from
  a folder you point at), WhiteSur, or Ubuntu's Yaru. The default pack has no licence: do not publish or sell an
  ISO that contains it. Pick WhiteSur or Yaru for an ISO you want to share.

## Updates on the built system

With **Disable automatic Ubuntu updates** ticked (the default), the system never updates by itself, so the theme
and the audio tuning stay as built. Install security fixes yourself with Software Updater or
`sudo apt update && sudo apt upgrade`, and `snap refresh` for snaps.

## Build from PowerShell instead

```powershell
# New project from a stock ISO
.\Build-Iso.ps1 -Project C:\Projects\studio -New -Iso D:\isos\ubuntu-24.04.5-desktop-amd64.iso -Name "Studio Desk" -Id studio-desk

# Show the recipe, write it, check it and build
.\Build-Iso.ps1 -Project C:\Projects\studio -Confirm
```

Or call the CLI directly: `.\isobuilder-cli.exe build --project C:\Projects\studio`. By default `build` boots the new
ISO four times in QEMU (BIOS, UEFI, and both again at the legacy RAM floor); `--floor-boot=false` skips the floor
pair and `--boot-test=false` skips all boots.

## Troubleshooting

- **The WSL distro will not start:** `wsl --shutdown`, open it again; then `wsl --update` and restart Windows.
- **A build stopped:** the message names the stage, the error code and what to do. Fix it and build again.
- **Leftover mounts:** the next build unmounts them first; if that fails, run `wsl --shutdown`.
- **GitHub search rate limit:** wait until the time shown, or save a personal access token (kept in the Windows
  Credential Manager only).
- **Need help:** **Copy diagnostics bundle** in the wizard (or `isobuilder-cli diag`) writes a zip with secrets,
  e-mail addresses and user names masked.

## Uninstall

Delete the folder. Projects stay where you created them; the build work tree lives in WSL and goes away with
`wsl --unregister <distro>` if you no longer need that distro.

## Sharing your ISO

If you plan to share the ISO, read the redistribution notice in the recipe: Ubuntu's trademark policy applies to
remixes, and some components (WhiteSur, Blur my Shell) carry their own licences, listed in `LICENCES.md` and inside
the image.
