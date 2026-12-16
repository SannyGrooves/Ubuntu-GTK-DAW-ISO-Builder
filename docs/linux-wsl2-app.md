# Linux app and the WSL2-optimized app

This file answers one request: read the README, find what is missing for a Linux app, and write a Linux app that is
optimized for WSL2. It lists the gaps that were found, what was written, how it was checked, and what is still open.
The decision behind it is [D-026](decisions.md).

## What it is

The Linux build of the desktop app (Wails, GTK 3 and WebKitGTK 4.1) running **inside a WSL2 distro**, drawn on the
Windows desktop by WSLg. It is the same `linuxnative` host as on a plain Linux machine. It is **not** a third host:
the spec says WSL2 is a part of the Windows host, and this change keeps that. What changed is that `linuxnative` now
knows when it runs inside WSL2 and behaves differently where WSL2 is different.

| | Windows app (`wsl2` adapter) | Linux app in WSL2 (`linuxnative`, new WSL2 mode) | Linux app on a Linux machine |
|---|---|---|---|
| Window | Windows (WebView2) | Windows desktop through WSLg | Native |
| Build runs | in WSL2, started with `wsl.exe -u root` | in the same distro | same machine |
| Root for the build | `wsl.exe -u root` | `wsl.exe -d <distro> -u root`, **no password** | `sudo` (password) |
| Paths | Windows paths converted | Linux paths; Windows paths pasted into a field are converted | Linux paths |
| Finished ISO | Windows folder | `C:\Users\<you>\isobuilder-output` by default, shown in Explorer | a folder of your choice |

## Gaps found (README and the code behind it)

The README says Linux x64 is a host and "the Wails build needs `libwebkit2gtk-4.1-dev`". Reading the adapter,
preflight, app and packaging showed what stood between that sentence and an app that works in WSL2.

| # | Gap | Effect | Status |
|---|---|---|---|
| G1 | `linuxnative` ran every command as `sudo -p … --`. A GUI has no terminal to type the password in, and a sudo credential can expire in the middle of a 30-minute build. | The app cannot start a build from the Start menu. | **Fixed.** In WSL2 root comes from `wsl.exe -d <distro> -u root --exec`, with no password. Elsewhere the sudo path is unchanged and preflight says when there is no terminal. |
| G2 | No preflight check that root works (`PF-ROOT`, planned as U3). | A build failed late with a sudo error. | **Fixed.** `PF-ROOT` runs `id -u` as root with a 90 s limit and names the fix per method. |
| G3 | `PF-THEME-TOOLS` is named in C1-2 and the fake backend, but did not exist. `sassc`, `glib-compile-schemas`, `xmllint` were never checked. | The theme stage died in the middle of a build. | **Fixed.** Fails before the build, with the apt package to install. |
| G4 | The engine needs `python3` with PyYAML, `curl`, `unshare`, `nsenter`, `flock`. Nothing checked them. | Same, in the sandbox keeper and the recipe stage. | **Fixed.** `PF-ENGINE-TOOLS`. |
| G5 | The work directory could be on a Windows drive (`/mnt/c`, 9p). `PF-WORKDIR` checked that it is writable, not what file system it is. | A build on `/mnt/c` is 5 to 20 times slower, and permissions, symlinks and `mknod` break. | **Fixed.** `PF-WORKDIR` fails for 9p, drvfs, ntfs, fuseblk, vfat, exfat, cifs and smb. `WorkDir` refuses a Windows drive. |
| G6 | KVM was probed as the normal user. `/dev/kvm` is `root:kvm` and the user may not be in `kvm`. | A false "no KVM", so slow software boots. | **Fixed.** Probed as root when root is free, with the nested virtualization hint for WSL2. |
| G7 | No WSL checks: WSL1, WSLg, Windows interop, `.wslconfig` memory and processors. | WSL1 cannot run the sandbox; no WSLg means no window; low memory kills the QEMU boot test. | **Fixed.** `PF-WSL`, `PF-WSLG`, `PF-WSL-INTEROP`, `PF-WSLCONFIG`. |
| G8 | Paths: `C:\Users\me\x.iso` typed into a Linux app became `<cwd>/C:\Users\me\x.iso`. | The most likely first mistake in WSL2. | **Fixed.** `NormalizePath` converts it with the same rules as the Windows adapter, on every path field and in `CreateProject`. |
| G9 | No default folders. | The user had to invent a project folder and find the ISO later. | **Fixed.** Projects in `~/isobuilder-projects`, output in `C:\Users\<you>\isobuilder-output`, file dialog starting in Windows Downloads. |
| G10 | No way to open the result in Windows. | The ISO is on a `\\wsl.localhost` path. | **Fixed.** The result page shows the Windows path and a button that runs `explorer.exe /select,`. |
| G11 | Wails Linux options were not set, and WSLg needs two environment settings. | A blank window or a crash with some GPU drivers; a flood of accessibility-bus warnings. | **Fixed.** `platform_linux.go`: software GPU policy, program name for window matching, and in WSL2 only `WEBKIT_DISABLE_DMABUF_RENDERER=1` and `NO_AT_BRIDGE=1` unless you already set them. |
| G12 | The `.deb` did not install the icon, and the desktop entry had no window class. | A blank icon in the Windows Start menu. | **Fixed.** Both icons installed; `StartupWMClass=isobuilder`. `Recommends: sudo, xdg-utils`. |
| G13 | No way to set up a fresh distro. | The build tools and the GTK development files had to be found by hand. | **Fixed.** `scripts/wsl/setup.sh`, `install.sh` and `Setup-WslApp.ps1`. |
| G14 | HOST-08: VHDX growth and cleanup guidance. | The distro disk only grows. | **Open** (planned in U7). A hint to run `fstrim` and `wsl --manage <distro> --set-sparse` is in the troubleshooting list below. |
| G15 | AppImage needs FUSE 2 (`libfuse2t64`) and WSL has none by default. | The AppImage does not start. | **Open.** Use the `.deb` or `install.sh`, or `--appimage-extract-and-run`. |
| G16 | On a Linux machine with a password-only sudo there is still no graphical password prompt. | The Linux desktop app cannot start a build there. | **Open.** Preflight says so. The CLI, started from a terminal, works. |
| G17 | CI cannot run WSL2. | The WSL2 mode is covered by unit tests and a run in a real distro, not by CI. | **Open**, by nature. |
| G18 | A zip unpacked from Windows leaves a `<name>:Zone.Identifier` marker file beside every file (400 here). Go refuses to embed `frontend/app` when one is inside it. Found when the first real build failed. | `go build` stops with "cannot embed file … invalid name". | **Fixed.** `install.sh` builds from a clean copy in `~/.cache/isobuilder-build/src` when markers exist. Your tree is not touched; delete the markers yourself if you want (`find . -name '*:Zone.Identifier' -delete`). |

## What was written

**Go**

- `internal/host/linuxnative/wsl.go`: WSL detection (`DetectWSL`) from the kernel string, `/etc/wsl.conf`,
  `/proc/sys/fs/binfmt_misc`, `/mnt/wslg` and the environment; path conversion; the Windows profile folder; the
  `host.EnvInfo` report. Every input is injected, so the tests need no WSL.
- `internal/host/linuxnative/linuxnative.go`: root through `wsl.exe -d <distro> -u root --exec` when WSL2 and
  interop are present, otherwise the old sudo path; `ToLinuxPath` and `WorkDir` aware of Windows drives.
- `internal/host/env.go`: the optional interfaces `Environmental` and `Elevator`, so `internal/preflight` asks the
  adapter instead of reading the platform itself. The `host.Adapter` contract is unchanged.
- `internal/preflight/extra.go`: the new checks (G2 to G7).
- `app_wsl.go`: `Environment`, `NormalizePath`, `WindowsPath`, `Reveal` for the wizard.
- `platform_linux.go`, `platform_other.go`: Wails Linux options and the WSLg environment.

**Wizard** (`frontend/app/main.js`, a few lines on pages Start, 1 and 11): the WSL2 banner, Windows-path
conversion in the path fields, default folders, the Windows path and the Explorer button on the result page. On a
plain Linux machine or Windows nothing changes; the fake backend answers `Environment` as "not WSL2".

**Packaging and setup**

- `scripts/package/deb.sh`, `isobuilder.desktop`: icons, window class, `Recommends`.
- `scripts/wsl/setup.sh`: installs the run-time and build packages; `--dry-run` shows the plan and needs no root.
- `scripts/wsl/install.sh`: builds and installs the app for the current user into `~/.local`; `--uninstall` removes it.
- `scripts/wsl/Setup-WslApp.ps1`: runs the two above from Windows PowerShell. It runs `setup.sh --dry-run` first and
  installs as root through `wsl.exe -u root` only with `-Yes`.

## Install and run

From Windows PowerShell, with this tree inside the distro's Linux home (not under `C:`):

```powershell
.\scripts\wsl\Setup-WslApp.ps1 -Distro Ubuntu-26.04
.\scripts\wsl\Setup-WslApp.ps1 -Distro Ubuntu-26.04 -Yes -Build
```

The first line only shows what is missing. The second installs it as root in the distro, builds the app and puts it in
the Start menu. Without Windows, inside the distro: `sudo scripts/wsl/setup.sh` and then `scripts/wsl/install.sh`.

Then `~/.local/bin/isobuilder-cli preflight` checks the machine, and `~/.local/bin/isobuilder` opens the window.

Requirements (the same thresholds preflight uses): Windows 11 with a current WSL that includes WSLg
(`wsl --update`), an Ubuntu 24.04 or 26.04 distro, 60 GiB free in the distro, 8 GiB memory and 4 processors for the
VM (`%UserProfile%\.wslconfig`, `[wsl2]`). For KVM-speed boot tests add `nestedVirtualization=true` under `[wsl2]`
and run `wsl --shutdown`; without `/dev/kvm` the boot tests run in software and are slow.

## How the WSL2 mode decides

1. Kernel string has `microsoft` or `wsl`: it is WSL. `microsoft-standard` or `wsl2` in it: version 2.
2. Interop is on when the binfmt entry `WSLInterop` (or `WSLInterop-late`) exists **and** `wsl.exe` is found.
3. Root uses `wsl.exe` only when WSL2, interop and the distro name (`WSL_DISTRO_NAME`) are all present. If interop is
   switched off in `/etc/wsl.conf`, the adapter falls back to sudo and `PF-ROOT` explains why.
4. `WSL_UTF8=1` is passed through `WSLENV` so `wsl.exe` prints UTF-8, and the command's working directory is the
   Windows drive mount, so Windows programs get an ordinary drive folder and not a `\\wsl.localhost\…` one (which
   `cmd.exe` rejects).

## Checked, and not checked

| | Result |
|---|---|
| `go build`, `go vet`, `gofmt`, `go test` of the packages touched, Windows and Linux | pass |
| New unit tests (about 25 host tests, preflight tests) run as a normal user **inside the Ubuntu 26.04 distro** | pass |
| `isobuilder-cli preflight` run inside the distro, no terminal | every WSL2 check passes; `PF-THEME-TOOLS` fails because `sassc` and `xmllint` are not installed there, which is the intended result |
| `wsl.exe -d <distro> -u root --exec` from inside the distro: no password, multi-line arguments intact, stdin EOF reaches the child, `unshare` works | pass, about 0.9 s per call |
| Wizard in a browser against the fake backend: banner, Windows path converted, default folders, result page, Explorer call | pass |
| `shellcheck` on the new scripts, `setup.sh --dry-run`, `Setup-WslApp.ps1` plan mode and a wrong distro name | pass |
| `scripts/wsl/setup.sh` run for real as root through `wsl.exe -u root` (with the owner's go-ahead) | pass: 8 packages and their dependencies installed, exit 0 |
| `scripts/wsl/install.sh`: Go 1.27.5 fetched by `GOTOOLCHAIN=auto`, **cgo link against GTK 3 and WebKitGTK 4.1**, app (20.8 MB) and CLI (13.1 MB) installed in `~/.local` | pass |
| `isobuilder-cli preflight` from the installed CLI, no terminal | **17 of 17 pass**, including `PF-ROOT` (root through `wsl.exe`, no password), `PF-KVM` (`/dev/kvm` usable) and `PF-WSLG` |
| The app launched under WSLg | pass: window "ISO Builder (Ubuntu-26.04)" opened on the Windows desktop and rendered. The real backend produced the WSL2 banner ("Running inside WSL2 (Ubuntu-26.04)", output to `C:\Users\<you>\isobuilder-output`). `WEBKIT_DISABLE_DMABUF_RENDERER=1` and `NO_AT_BRIDGE=1` reached the WebKit helper processes. |
| `.deb` built with `deb.sh` (not installed): control file, both icons, desktop entry present | pass |
| Playwright e2e (`wizard-e2e.mjs`) | **not run** (no Playwright in the distro). The same flow (start, environment check, bad id, create project) was driven by hand in a browser against the fake backend, in plain and WSL2 mode. |
| A full ISO build started from the Linux app | **not run** (needs a source ISO and a long run) |
| Clicking buttons in the real window (Browse, Reveal in Explorer), and the Windows Start menu entry | **not run**. WSLg had not yet listed the new entry in the Start menu; it reads the desktop files when the distro starts, so it should appear after `wsl --shutdown`. |

## Troubleshooting

- **"PF-ROOT: root is not available"**: the distro has interop off, or the app is not in WSL2. Turn interop on
  (`[interop] enabled=true` in `/etc/wsl.conf`, then `wsl --shutdown`), or run from a terminal with `sudo`.
- **"PF-WORKDIR: the work directory is on a Windows drive"**: pick a folder under the Linux home.
- **No window under WSLg**: `wsl --update`, `wsl --shutdown`, and check `echo $WAYLAND_DISPLAY` is `wayland-0`.
- **Console lines `MESA-EGL: warning: … /dev/dri/renderD128: Permission denied` and `Failed to get atspi registered
  event listeners`**: seen on the first launch and harmless. Your user is not in the `render` group, so WebKit uses
  software rendering, which is what the app asks for anyway; the accessibility line comes from WebKit's own helper.
- **Blank or black window**: the app already uses the software renderer. Start it with
  `WEBKIT_DISABLE_COMPOSITING_MODE=1 isobuilder` and report the GPU driver.
- **The distro disk grew and does not shrink**: delete finished projects, run `sudo fstrim -av` in the distro, then
  from Windows `wsl --shutdown`. `wsl --manage <distro> --set-sparse true` makes the disk shrink by itself, but some
  WSL versions mark it unsafe and ask for `--allow-unsafe`; read `wsl --manage --help` on your version first. This is
  the manual form of HOST-08.
- **AppImage will not start**: `sudo apt install libfuse2t64`, or use `isobuilder.AppImage --appimage-extract-and-run`.

## Open items

- A full ISO build started from the Linux app in WSL2, and a click-through of Browse and "Show in Windows Explorer" in
  the real window. Record them in `docs/phases/` with U8's Windows run.
- The Start menu entry on a clean machine (G12): confirm after `wsl --shutdown`.
- HOST-08 cleanup and VHDX guidance in the app (U7).
- A graphical sudo prompt for a Linux machine without WSL (G16).
- Staging a source ISO from `/mnt/c` to the distro's disk is not done: reading one large file over 9p is acceptable,
  and the verify step reads it once.
