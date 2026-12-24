# WhiteSur ISO Builder for Windows: features

What `WhiteSur-ISO-builder.exe`, `isobuilder-cli.exe` and `Build-Iso.ps1` do. Where a feature has not been proven on a real
machine yet, the line says so. The full engineering list, with IDs and evidence, is `features.md` in the repository.

## The app on Windows

- **Eleven-step desktop wizard** (`WhiteSur-ISO-builder.exe`): one window, Back and Next, from a stock ISO to a verified ISO.
  Light and dark follow Windows.
- **Build environment check**: WSL2 reachable, Ubuntu distro running, work folder on the WSL ext4 disk (never
  `/mnt/c`), required tools, QEMU and OVMF, free disk, RAM, CPU, KVM and DNS. Anything missing comes with the
  command that installs it; the app never installs WSL or packages on its own.
- **Builds run inside WSL2**: Windows paths are converted for you, and the engine runs as root inside the distro.
  The WSL2 path has not yet been run end to end on a real Windows machine.
- **Projects you can close and reopen**: every step saves a versioned project file; reopening the folder resumes
  on the page you left.
- **Windows-safe output**: file names, case collisions, long paths and the 32-character ISO volume label are
  checked before anything is written.
- **Or run the Linux app inside WSL2** and use it on the Windows desktop through WSLg: no sudo password, Windows
  paths accepted, finished ISOs in `C:\Users\<you>\isobuilder-output` (see `docs/linux-wsl2-app.md`).
- **Portable**: unzip and run. No installer and no admin rights; needs the WebView2 runtime (built into Windows 11).

## The wizard, step by step

1. **Project and source ISO**: picks a stock Ubuntu Desktop ISO, 24.04 LTS or 26.04 LTS (tested) or 24.10, 25.04,
   25.10 or 26.10 (experimental, not yet booted; end-of-life ones build from old-releases), checks
   its size, its SHA-256 against `SHA256SUMS` and the `gpgv` signature, then reads the release, Shell version and
   layers from the image.
2. **Sources**: the three official Ubuntu lines (release, updates, security), shown and locked.
3. **Official Ubuntu apps**: offline search of the signed Ubuntu archive index (prefix and fuzzy), with component
   and size, into one Selected apps box.
4. **GitHub apps**: repository search with rate-limit handling; each pick is pinned to a commit, zipped at that
   commit with its SHA-256 and placed on each new user's desktop. Warns about archived repos, missing licences
   and repos over 200 MB. An optional token is kept in Windows Credential Manager only.
5. **Included and options**: theme and legacy support always on; audio and Wine on by default; opt-ins show why
   they are off. **Disable automatic Ubuntu updates** is on by default (recommended for WhiteSur & Audio
   Workstations).
6. **Customize**: theme, background, icon pack, audio, legacy, Wine version and removals (below), with a live theme
   preview.
7. **Theme addon**: one checkbox per WhiteSur add-on (below), with Turn all on and Turn all off; add-ons the ISO
   cannot take are greyed out with the reason, and a Not offered group says what was left out and why.
8. **Review**: 13 compatibility checks, each with a message and a fix; errors block Next and most have an
   **Apply fix** button. **Simulate with apt** tries the install in a copy of the stock image.
9. **Confirm recipe**: shows `build-recipe.yml` and every file that will be written into the image; nothing is
   written until you tick **I have checked this recipe**.
10. **Build**: progress bar, live stages and log, **Cancel** at any time (mounts are released first), and building again resumes
   from the last finished stage.
11. **Result**: ISO path, SHA-256, and every check as passed, failed or not run, with the reason.

**Copy diagnostics bundle** is on every page: a zip of logs and reports with secrets, e-mail addresses and user
names masked.

## What goes into the ISO

**WhiteSur look**
- WhiteSur GTK and Shell theme, icons and cursors, installed system-wide from pinned upstream commits.
- Colour, accent, opacity, colour scheme, Files style and Activities icon; libadwaita/GTK4 apps themed.
- Ubuntu Dock tuned: position, icon size, intellihide.
- Background select: the builder's own wallpaper (default), two more original pictures, your own JPG or PNG, or
  Ubuntu's own.
- Change icon pack: the default 27-icon pack (downloaded at build time or from your own folder), WhiteSur or
  Yaru. The default pack has no licence; the wizard and the image say not to publish or sell an ISO with it.
- User Themes, extension versions matched to the ISO's Shell; the Shell theme also builds for GNOME 47 to 50; on 26.10
  (GNOME 51) it is unchecked.
- libadwaita accent colour matched to the WhiteSur accent (GNOME 47 and newer).

**WhiteSur add-ons** (step 7; built and unit-tested, not yet checked in a booted ISO)
- On by default: Blur my Shell, Inter font with greyscale antialiasing and slight hinting, space-bar file preview
  (Sushi), magic lamp minimise, rounded window corners, a system menu in the top bar (neutral icon), Search Light
  on Ctrl+Space, and the builder's own light and dark wallpaper.
- Off by default: glass effect on the top bar, dock, menus, notifications and pop-ups (Liquid Glass), global menu bar (GNOME 48 and newer, so 25.04 and later, experimental), dock magnification
  (Dash2Dock Lite instead of Ubuntu Dock), WhiteSur login screen (registered as a GDM theme alternative, so Yaru
  updates do not undo it), WhiteSur Firefox theme (copied into each profile at login), boot menu theme on the
  installed system (3-second menu), and Flatpak apps themed.
- Every extension is pinned to a commit; rounded corners ships as a checksummed build of pinned commits.
- Weak machines turn the magic lamp, rounded corners and the glass effect off at first login, like blur.

**Updates**
- Automatic updates off by default: apt periodic jobs off, the update notifier hidden for new users, snap
  refreshes held. Manual updates still work, and no package is held, so security fixes install when you update.
- Untick the switch on step 5 to keep Ubuntu's automatic updates.

**Low-latency audio**
- `threadirqs` and `preempt=full` in the boot menu and GRUB defaults.
- Real-time limits for the `audio` group; the live user and the first installed user are added to it.
- PipeWire JACK with your quantum and sample rate; rtirq; performance CPU governor; USB autosuspend off.
- rtcqs (pinned) with a launcher to check the system.
- `mitigations=off` available, off by default, with a warning.
- DAW mode: the computer is tuned while a music program runs and set back afterwards.
- Latency Checker: a program, a report and an icon in the top bar that say what interrupts the sound.
- 32 to 2048 samples, 44.1 to 192 kHz, and more kernel switches for one-purpose machines (off by default).

**Older hardware**
- BIOS and UEFI boot.
- Effects that adapt at first login (blur off without a GPU), zram swap, compression and block-size choice.
- Optional lean build from the minimal layer.

**Windows programs and plug-ins**
- WineHQ staging or stable, key fingerprint pinned, version held, picked from the versions the ISO's release has
  (default Staging 9.21 on 24.04, the newest stable elsewhere); winetricks and `.exe`/`.msi` associations.
- With iLok (24.04 to 25.04), Wine 9.4 is compiled from its official source into `/opt/wine-9.4` during the build.
- yabridge 5.1.1 for Windows VST plug-ins (24.04).
- iLok first-login flow, opt-in and experimental.
- WineASIO, and a window that installs many Windows plug-ins one after another.
- Your own Windows installers and programs on the ISO; installers can run at the first sign-in.
- The Wine part has not yet been checked in a booted ISO.

**Your own system**
- Name, logo and web page, language, keyboard and time zone of the live system.
- Fonts, pointer, terminal colours and opacity, dock programs, and your own icon pack as a zip.
- Restart 30 seconds after a kernel crash.

**Your choices**
- Apps from the Ubuntu archive and pinned GitHub apps, removals of snaps and packages, extra files and shell
  steps, all shown on the confirm page.

## Build and verification

- Source ISO verified against Ubuntu's signed checksums before anything else.
- Extraction without loop mounts, chroot with cleanup on every exit, zstd squashfs, the source boot setup
  replayed, new `md5sum.txt` and checksums.
- Stage graph with checkpoints and input hashes: resume skips stages whose inputs did not change.
- 12 structure checks on the finished ISO.
- Boot test in QEMU under SeaBIOS and OVMF, and again at the legacy RAM floor (four boots by default).
- Theme, audio and legacy settings checked in the booted system. Installing from the ISO is a manual checklist
  for now.
- Output: `<id>-<version>-amd64.iso`, its `.sha256`, `verify.json`, a list of all software as CSV, a record of the
  build, and reports.
- History of builds: bring back the settings of an earlier one. Export and import settings as one zip.

## Command line and PowerShell

- `isobuilder-cli.exe`: `version`, `preflight [--project]`, `new`, `generate [--confirm]`, `check [--simulate]`, `dry-run`,
  `build [--boot-test=false] [--floor-boot=false] [--keep-work]`, `verify`, `history`, `share`, `windows`, `diag`, `cache`, `exit-codes`. Same engine and project
  folder as the app.
- Stable exit codes for scripts (`isobuilder-cli exit-codes`).
- `dry-run` lists every step, pin and file of a build without writing anything.
- `Build-Iso.ps1`: preflight, new project, recipe (written only with `-Confirm`), check and build in one call;
  `-NoBootTest`, `-Simulate`, `-Distro` to pick a WSL distro.

## Errors and support

- Every error names the stage, a code, the cause and what to do; network calls retry with backoff and fall back
  to the cached archive index.
- Leftover mounts from a crashed run are found and released at the next start.
- Diagnostics bundle with redaction, from the app or `isobuilder-cli diag`.

## Not in this version

- Code signing (SmartScreen asks once), an auto-updater and an installer in this zip (the release workflow also
  builds an NSIS installer).
- Antivirus and WSL disk-growth warnings, 32-bit UEFI, a lowlatency kernel option on 24.04.
- WhiteSur wallpapers (copies of another vendor's artwork), a boot splash and a sound theme are not offered.
