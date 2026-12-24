# <img src="marketing/assets/isobuilder.svg" width="36" height="36" alt=""> Ubuntu-GTK-DAW-ISO-Builder
<img width="3832" height="740" alt="ubuntu-daw-gtk-edition - kopie" src="https://github.com/user-attachments/assets/2e482fd7-31ed-424a-827f-9d441f2296e0" />

**Build your own Ubuntu studio ISO from the stock image.** A desktop wizard and a command line that remaster a stock
Ubuntu Desktop ISO into a verified, bootable ISO with the WhiteSur look, a low-latency audio setup, support for older
hardware and Windows `.exe` support through Wine, which you can switch off.

**Hosts:** Windows 11 x64 (the build runs inside WSL2) and Linux x64.

[Install](#installation-guide) · [Use](#usage-guide) · [Status and limits](#status-and-limits) ·
[Develop](#for-developers)

<p align="center">
  <img src="marketing/screenshots/desktop-workspace.jpg" width="900" alt="Illustration of the default desktop: top bar, dock, a file manager with a space-bar audio preview and a multitrack audio window">
  <br>
  <sub>Illustration of the default desktop, with placeholder apps and files. It is not a screenshot of a booted image.</sub>
</p>

## What goes into your ISO

- **WhiteSur look:** GTK, Shell and icon themes, translucent top bar and dock, and add-ons you switch on or off one by
  one. On 26.04 the top bar and dock keep Ubuntu's own Shell theme, because WhiteSur has none for GNOME Shell 50.
- **Glass effect (optional):** clear glass that bends what is behind it, on the top bar, dock, menus and notifications.
- **Low-latency audio:** a Kernel adjustments step with `threadirqs`, `preempt=full rcu_nocbs=all`, performance
  governor, rtirq, HD-audio power saving off, and PipeWire quantum and sample rate.
- **DAW mode and Latency Checker:** the computer is tuned while a music program runs, and a checker says what
  interrupts the sound.
- **Older hardware:** zram and adaptive effects.
- **Windows apps and plug-ins (optional):** Wine from WineHQ, in the version you pick. `.exe` and `.msi` files open with
  a double-click and `.msix` packages install into the app grid; yabridge for Windows audio plug-ins on 24.04;
  WineASIO; and your own plug-in installers, run one after another.
- **Your own system:** its name and logo, language, fonts, pointer, icon pack, terminal colours and dock.
- **Repeatable:** a history of builds whose settings you can bring back, and one zip to share them.
- **Your apps:** packages from the Ubuntu archive and projects from GitHub, pinned to a commit.
- **Checked, then booted:** the source ISO is checked against Ubuntu's signed checksums, and the finished ISO is
  checked and boot-tested in QEMU under BIOS and UEFI.

<table>
  <tr>
    <td width="50%"><img src="marketing/screenshots/desktop-search.jpg" alt="Illustration of the Ctrl+Space search launcher"></td>
    <td width="50%"><img src="marketing/screenshots/desktop-menu.jpg" alt="Illustration of the top-bar system menu"></td>
  </tr>
  <tr>
    <td align="center"><sub>Search launcher (illustration)</sub></td>
    <td align="center"><sub>System menu (illustration)</sub></td>
  </tr>
</table>

## Installation guide

There is no published release yet, so you build the app from this repository. That takes a few minutes and needs a
network connection.

| You have | Use | Where the window runs |
|---|---|---|
| Windows 11 with WSL2 | [A. Linux app inside WSL2](#a-linux-app-inside-wsl2) | Windows desktop, through WSLg |
| Windows 11 with WSL2 | [B. Windows app](#b-windows-app) | Windows |
| Ubuntu on the machine itself | [C. Linux](#c-linux) | Linux |

**For every option:** 60 GiB free on the Linux disk, 8 GiB of memory and 4 processors (the margins the pre-flight
check asks for).

### Set up WSL2 (Windows, options A and B)

In PowerShell as Administrator, then restart if asked:

```powershell
wsl --install -d Ubuntu-24.04
```

`Ubuntu-26.04` works too. Recommended settings in `%UserProfile%\.wslconfig`:

```ini
[wsl2]
memory=8GB
processors=4
nestedVirtualization=true
```

Then run `wsl --shutdown` once. Without nested virtualization the boot tests run in software and are very slow.

### A. Linux app inside WSL2

No sudo password is needed for builds, Windows paths are accepted, and the finished ISO lands in
`C:\Users\<you>\isobuilder-output`.

Open your Ubuntu distro and run:

```bash
sudo apt update && sudo apt install -y git
cd ~
git clone https://github.com/SannyGrooves/Ubuntu-GTK-DAW-ISO-Builder.git
cd Ubuntu-GTK-DAW-ISO-Builder
sudo scripts/wsl/setup.sh
GOTOOLCHAIN=auto scripts/wsl/install.sh
~/.local/bin/isobuilder-cli preflight
~/.local/bin/isobuilder
```

Keep the clone in your Linux home, not under `/mnt/c`. The app also appears in the Windows Start menu as
**ISO Builder** (after a `wsl --shutdown` if it is not there yet). More detail and troubleshooting:
[`docs/linux-wsl2-app.md`](docs/linux-wsl2-app.md).

### B. Windows app

1. Install the build tools inside Ubuntu:

   ```bash
   sudo apt update
   sudo apt install -y xorriso squashfs-tools python3 python3-yaml gpgv curl git sassc \
     libglib2.0-dev-bin libxml2-utils util-linux qemu-system-x86 ovmf
   ```

2. Install [Go](https://go.dev/dl/) 1.27.5 or newer and [Git](https://git-scm.com/download/win) on Windows.

3. In PowerShell, outside OneDrive-synced folders:

   ```powershell
   git clone https://github.com/SannyGrooves/Ubuntu-GTK-DAW-ISO-Builder.git
   cd Ubuntu-GTK-DAW-ISO-Builder
   go build -trimpath -tags "desktop,production" -ldflags "-H windowsgui" -o isobuilder.exe .
   go build -trimpath -o isobuilder-cli.exe ./cmd/isobuilder-cli
   .\isobuilder.exe
   ```

The window needs the Microsoft Edge WebView2 Runtime, which ships with Windows 11.

To get one zip with both programs, `Build-Iso.ps1`, the documentation and checksums, run this in the cloned folder. The
result is in `dist\`:

```powershell
powershell -ExecutionPolicy Bypass -File packaging\windows\Build-Package.ps1
```

### C. Linux

On Ubuntu 24.04 or 26.04:

```bash
sudo apt update && sudo apt install -y git
git clone https://github.com/SannyGrooves/Ubuntu-GTK-DAW-ISO-Builder.git
cd Ubuntu-GTK-DAW-ISO-Builder
sudo scripts/wsl/setup.sh
GOTOOLCHAIN=auto scripts/wsl/install.sh
```

The desktop app cannot ask for a sudo password. Unless your user has password-less sudo, run builds with
`~/.local/bin/isobuilder-cli` from a terminal.

### Update or uninstall (Linux and WSL2)

In the cloned folder:

```bash
git pull && GOTOOLCHAIN=auto scripts/wsl/install.sh   # then close and reopen the app
scripts/wsl/install.sh --uninstall
```

## Usage guide

### Before you start

Download a stock Ubuntu **Desktop** ISO together with its `SHA256SUMS` and `SHA256SUMS.gpg` from
[releases.ubuntu.com](https://releases.ubuntu.com/) into one folder.

| Source ISO | State |
|---|---|
| 24.04 LTS | Tier 1, tested |
| 26.04 LTS | Tier 2, tested |
| 24.10, 25.04, 25.10, 26.10 | Experimental: nobody has booted a build from them yet |

Open the app and click **Check build environment**. Anything missing is listed with the command that installs it.

The pictures below show the real wizard filled with sample data.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="marketing/screenshots/00-start-dark.png">
  <img src="marketing/screenshots/00-start-light.png" width="720" alt="The start page of the wizard">
</picture>

### 1. Project and source ISO

Pick the ISO, a project folder, and the name and id of your system. The ISO is checked against the signed checksums
before anything else.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="marketing/screenshots/01-project-and-iso-dark.png">
  <img src="marketing/screenshots/01-project-and-iso-light.png" width="720" alt="Step 1: project and source ISO">
</picture>

### 2. Sources

The three official Ubuntu archive lines are shown and locked.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="marketing/screenshots/02-sources-dark.png">
  <img src="marketing/screenshots/02-sources-light.png" width="720" alt="Step 2: package sources">
</picture>

### 3. Official Ubuntu apps

Tick music software from a list, or search the Ubuntu archive, and add apps to the **Selected apps** box. Do not add Ubuntu's own `wine` when the Wine
option is on; the Review page reports the conflict and offers to remove it.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="marketing/screenshots/03-ubuntu-apps-dark.png">
  <img src="marketing/screenshots/03-ubuntu-apps-light.png" width="720" alt="Step 3: official Ubuntu apps">
</picture>

### 4. GitHub apps

Search GitHub. Each pick is pinned to a commit and placed as a zip on every new user's desktop.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="marketing/screenshots/04-github-apps-dark.png">
  <img src="marketing/screenshots/04-github-apps-light.png" width="720" alt="Step 4: GitHub apps">
</picture>

### 5. Included and options

The theme and older-hardware support are always on. These are on by default, and you can switch each one off:

- **Audio workstation:** the settings of step 8.
- **Windows .exe apps (Wine)**, with **Open Windows apps like native apps:** double-click `.exe` and `.msi` files, and
  install `.msix` and `.appx` packages. Microsoft Store (UWP) apps cannot run.
- **Win32 subsystem:** loads the Linux kernel's NT synchronisation driver at boot, checks Wine's Windows DLLs during the
  build, and adds the `win32-subsystem` command, which shows and tests each layer between the Linux kernel and a Windows
  program. Wine uses the kernel driver on 26.04. WineHQ's packages for 24.04 are built without it, and Windows programs
  run there without the kernel part. Details: [`docs/win32-subsystem.md`](docs/win32-subsystem.md).
- **yabridge:** Windows audio plug-ins in Linux DAWs, on 24.04 only.
- **WineASIO** and the **Install Windows plug-ins** window. Below them you can add your own Windows installers, programs
  and parts; installers can run by themselves at the first sign-in.
- **Disable automatic Ubuntu updates:** with updates off, run `sudo apt update && sudo apt upgrade` yourself for
  security fixes.

These are off by default:

- **iLok License Manager:** experimental and not known to work, on 24.04 to 25.04 only. It also installs Wine 9.4,
  compiled from its official source during the first build, which takes much longer and makes the ISO larger. Later
  builds take it from the cache.
- **Penguins' Eggs:** shown in the wizard, but it cannot be built yet. Leave it off.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="marketing/screenshots/05-included-and-options-dark.png">
  <img src="marketing/screenshots/05-included-and-options-light.png" width="720" alt="Step 5: included components and options">
</picture>

### 6. Customize

Theme colour, accent, opacity and dock; older-hardware settings; removals. **Background select**
sets the desktop picture (the builder's wallpaper, two Ubuntu-DAW backgrounds, your own JPG or PNG, or Ubuntu's own).
**Change icon pack** offers the macOS 27 icons (the default), WhiteSur, Yaru, two DAW-OS packs or your own zip; the default icons are another vendor's
artwork with no licence, so do not publish or sell an ISO that holds them. More sections set the
fonts and pointer, the terminal colours, the programs in the dock, and the system's name, logo, language and time zone.
Under **Wine**, pick the branch and then the version from a list of what WineHQ publishes for your ISO's release.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="marketing/screenshots/06-customize-dark.png">
  <img src="marketing/screenshots/06-customize-light.png" width="720" alt="Step 6: customize the theme">
</picture>

### 7. Theme addon

One checkbox per WhiteSur add-on, with **Turn all on** and **Turn all off**. Blur, rounded window corners, the system
menu, the `Ctrl+Space` search launcher and the space-bar file preview are among those on by default. An add-on your ISO
cannot take is greyed out with the reason.

**Glass effect** is off by default. It puts clear, refracting glass on the top bar, dock, menus, quick settings,
notifications and volume pop-ups, through the [Liquid Glass](https://github.com/ryohsuke1231/liquid-glass) extension.
It needs a GPU and is switched off at first login on machines without one. With **Dock magnification** on, the dock
stays without glass. Choose its strength here, or adjust it later in the Extensions app, under Liquid Glass.

<table>
  <tr>
    <td width="50%"><img src="docs/evidence/glass-effect/shell-46-calendar.png" alt="Glass top bar, dock and calendar in GNOME Shell 46"></td>
    <td width="50%"><img src="docs/evidence/glass-effect/shell-50-quick-settings.png" alt="Glass top bar, dock, notification and quick settings in GNOME Shell 50"></td>
  </tr>
  <tr>
    <td align="center"><sub>GNOME Shell 46, as in 24.04 (test session)</sub></td>
    <td align="center"><sub>GNOME Shell 50, as in 26.04 (test session)</sub></td>
  </tr>
</table>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="marketing/screenshots/07-theme-addon-dark.png">
  <img src="marketing/screenshots/07-theme-addon-light.png" width="720" alt="Step 7: theme add-ons">
</picture>

### 8. Kernel adjustments

The audio settings of the finished system, set for Ubuntu 24.04, with the kernel command line they add shown at the
top. On by default: `threadirqs`, `preempt=full` with `rcu_nocbs=all` (Ubuntu's own lowlatency configuration on the
standard kernel), USB autosuspend off, the performance governor, rtirq, CPU DMA latency access for the audio group
(Ardour and Reaper keep the CPU awake only while they run), HD-audio power saving off, DAW mode and the Latency Checker.
Off unless you switch them on: the C-state limit, `nosmt`, `nohz_full=all`, `idle=poll` and `mitigations=off`. PipeWire's quantum and sample rate are here
too. See [docs/audio-tuning.md](docs/audio-tuning.md) for the source of every item.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="marketing/screenshots/08-kernel-adjustments-dark.png">
  <img src="marketing/screenshots/08-kernel-adjustments-light.png" width="720" alt="Step 8: kernel adjustments for audio">
</picture>

### 9. Review

The compatibility check. Errors block the next step; most have an **Apply fix** button. **Simulate with apt** tries
the installation in a copy of the stock image.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="marketing/screenshots/09-review-dark.png">
  <img src="marketing/screenshots/09-review-light.png" width="720" alt="Step 9: review">
</picture>

### 10. Confirm recipe

Read the recipe and every generated file, tick **I have checked this recipe**, and write it. After any later change
you confirm it again.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="marketing/screenshots/10-confirm-recipe-dark.png">
  <img src="marketing/screenshots/10-confirm-recipe-light.png" width="720" alt="Step 10: confirm the recipe">
</picture>

### 11. Build

Press **Build**. You see each stage, the log and a progress bar, and you can **Cancel**. Building again resumes:
finished stages are skipped.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="marketing/screenshots/11-build-dark.png">
  <img src="marketing/screenshots/11-build-light.png" width="720" alt="Step 11: build stages and log">
</picture>

### 12. Result

The path of your ISO, its SHA-256 and every check as passed, failed or not run, with the reason. Beside the ISO are a list
of its software with licences and a record of what made it. **History and sharing** in the side bar brings back the
settings of an earlier build, and exports or imports your settings as one zip.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="marketing/screenshots/12-result-dark.png">
  <img src="marketing/screenshots/12-result-light.png" width="720" alt="Step 12: result and checks">
</picture>

### Command line

The same engine without a window. A project made in the app works here and the other way round.

```bash
isobuilder-cli preflight
isobuilder-cli new --project ~/isobuilder-projects/studio --iso ~/Downloads/ubuntu-24.04.5-desktop-amd64.iso \
  --name "Studio Desk" --id studio-desk
isobuilder-cli generate --project ~/isobuilder-projects/studio --show-files   # read the recipe
isobuilder-cli generate --project ~/isobuilder-projects/studio --confirm      # write it
isobuilder-cli check    --project ~/isobuilder-projects/studio
isobuilder-cli build    --project ~/isobuilder-projects/studio
```

By default `build` boots the new ISO four times (BIOS, UEFI, and both again at the low-memory floor).
`--floor-boot=false` skips the second pair and `--boot-test=false` skips all boots. Before the first stage the
build checks free disk against a plan computed from the source ISO (`preflight --project <folder>` shows it), and
afterwards it deletes the boot test's copy of the ISO (`--keep-work` keeps it).

Other commands: `history` (list builds, bring settings back), `share export|import` (settings zip), `windows` (add Windows
installers or programs), `dry-run` (list the steps), `verify` (evaluate the last build again), `diag` (diagnostics zip) and
`cache export|import` (move the build cache to another machine). `isobuilder-cli <command> -h` lists the flags.

On Windows, `Build-Iso.ps1` runs the same steps. The first command shows the recipe; the second confirms it and builds:

```powershell
.\Build-Iso.ps1 -Project C:\Projects\studio -New -Iso D:\isos\ubuntu-24.04.5-desktop-amd64.iso -Name "Studio Desk" -Id studio-desk
```

```powershell
.\Build-Iso.ps1 -Project C:\Projects\studio -Confirm
```

If PowerShell blocks the script, run `Set-ExecutionPolicy -Scope Process RemoteSigned` first.

### Troubleshooting

- **A build stopped:** the message names the stage, the error code and what to do. Fix it and build again. All codes:
  [`docs/errors.md`](docs/errors.md), [`docs/exit-codes.md`](docs/exit-codes.md).
- **The WSL distro will not start:** `wsl --shutdown`, open it again; then `wsl --update` and restart Windows.
- **No window, or "root is not available" (WSL2):** see [`docs/linux-wsl2-app.md`](docs/linux-wsl2-app.md).
- **Leftover mounts:** the next build unmounts them; if that fails, `wsl --shutdown` (Windows) or reboot (Linux).
- **GitHub search rate limit:** wait until the time shown, or save a personal access token (kept in the system
  keyring only).
- **Need help:** **Copy diagnostics bundle** in the wizard (or `isobuilder-cli diag`) writes a zip with secrets,
  e-mail addresses and user names masked.

Full user guide: [`docs/user-guide.md`](docs/user-guide.md).

### Sharing your ISO

Read the redistribution notice in the recipe first: Ubuntu's trademark policy applies to remixes, and some components
(WhiteSur, Blur my Shell) carry their own licences, listed in [`docs/licences.md`](docs/licences.md) and inside the
image.

## Status and limits

- Real Ubuntu 24.04.5.1 and 26.04.1 ISOs have been remastered and booted in QEMU under BIOS and UEFI, each also at the
  low-memory floor. The latest runs, on 2026-12-21 unless noted:

  | Source ISO | Passed | Failed | Not run |
  |---|---:|---:|---:|
  | 24.04.5.1, with Wine, yabridge and iLok on | 182 | 0 | 17 |
  | 26.04.1, without Wine | 130 | 0 | 13 |
  | 24.04.5.1, with the features from Nix-DAW-OS (2026-12-24, without the low-memory floor) | 126 | 0 | 7 |

  The checks that did not run need real audio hardware or a person. The full list is in
  [`docs/test-report.md`](docs/test-report.md).
- **Not tested yet:** installing the finished ISO to a disk ([checklist](docs/manual-install-test.md)), audio latency on
  real hardware, and a full ISO build started from Windows or from inside WSL2 (no run is on record).
- Wine 9.4 for iLok builds and starts in the booted ISO. Whether iLok License Manager itself works under it is unknown.
- The Win32 subsystem works in a booted 24.04 ISO. The part for the 26.04 kernel has not been tested in a full ISO.
- The features from Nix-DAW-OS have not been tested in a 26.04 ISO. The plug-in window and the installation at the first
  sign-in have not been tried in a booted ISO.
- The glass effect has been tested in GNOME Shell 46 and 50, not yet in a full ISO.
- In ISOs built before 2026-12-23 the `Ctrl+Space` search shortcut does nothing. Update the builder and build again to fix
  it; that fix has not been tested in a full ISO yet either.
- The programs are not code-signed.
- The project has no licence of its own yet. Those of the parts it uses are in [`docs/licences.md`](docs/licences.md).
- What is planned and done is in [`docs/v2-plan.md`](docs/v2-plan.md), open items per phase in
  [`docs/phases/`](docs/phases/), and decisions you can change in [`docs/decisions.md`](docs/decisions.md).

## For developers

The specification is [`optimized-prompt.md`](optimized-prompt.md); the task that produced this tree is in
[`docs/rebuild-task.md`](docs/rebuild-task.md).

<details>
<summary>How it fits together (schematic tree)</summary>

<a href="marketing/assets/schematic-tree.svg"><img src="marketing/assets/schematic-tree.svg" width="900" alt="Schematic tree of the program"></a>

</details>

| Path | What |
|---|---|
| `cmd/isobuilder-cli/` | Headless CLI: `preflight`, `new`, `generate`, `check`, `dry-run`, `build`, `verify`, `diag`, `cache`, `history`, `share`, `windows`, `report` |
| `main.go`, `app.go`, `frontend/`, `wails.json` | Wails v2 desktop shell |
| `internal/` | Host adapters, preflight, project and recipe, theme/audio/legacy/wine options, archive index and search, GitHub client, compatibility checks, build runner, verification, error catalogue, diagnostics; `internal/workflow` is shared by the app and the CLI |
| `engine/` | Linux-side bash and Python scripts, embedded into the binaries and run as root in the build environment |
| `frontend/test/` | Wizard UI test against a fake engine (`node wizard-e2e.mjs`) |
| `scripts/package/` | `.deb` and AppImage packaging used by the release workflow |
| `scripts/wsl/` | Setup and install scripts for the Linux app, in WSL2 or on Ubuntu |
| `packaging/windows/` | Scripts that make the Windows zip |
| `Build-Iso.ps1` | Thin Windows wrapper over the CLI |
| `marketing/` | Static one-page site and its images |
| `scripts/ci/` | Host-scope and hygiene checks run in CI |
| `spikes/` | Phase 0 feasibility scripts for the Ubuntu remaster (not product code) |
| `docs/` | Decisions, licences, exit codes, phase docs, test report, evidence |
| `old-build/` | The earlier Vib-based build, archived for reference; never built or shipped |


You need Go 1.27.5. The Linux desktop app also needs `libgtk-3-dev` and `libwebkit2gtk-4.1-dev`, which
`scripts/wsl/setup.sh` installs.

```bash
go test ./...
go run ./scripts/ci/hostscope .               # the same checks as CI
go run ./scripts/ci/hygiene .
go run ./cmd/isobuilder-cli report --check
go build -trimpath -o build/bin/ ./cmd/isobuilder-cli
go build -trimpath -tags desktop,production,webkit2_41 -o build/bin/isobuilder .   # Linux desktop app
```

The Windows build commands are in [B. Windows app](#b-windows-app). The wizard test needs Node.js:

```bash
cd frontend/test && npm install && npx playwright install chromium && node wizard-e2e.mjs
```

`node frontend/test/screenshots.mjs` retakes the wizard pictures on this page. The Phase 0 spike runs with
`sudo SPIKE_ISO=/path/to.iso spikes/run-all.sh` on a Linux file system, never under `/mnt/c` (see
[`spikes/README.md`](spikes/README.md)).
