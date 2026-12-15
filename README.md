# ISO Builder (working name)

A desktop wizard and a headless CLI that remaster a **stock Ubuntu Desktop ISO** (24.04 LTS tier 1, 26.04 LTS
tier 2) into a verified, bootable ISO with the WhiteSur theme stack, a low-latency audio profile, legacy-hardware
support and optional Windows `.exe` support through Wine. Hosts: **Windows 11 x64** (build work in WSL2) and
**Linux x64**.

The full specification is [`optimized-prompt.md`](optimized-prompt.md). The task that produced this tree is in
[`docs/rebuild-task.md`](docs/rebuild-task.md).

## Status

Phases 1–13, the v2 baseline and safe-run work (U0, U1) and the WhiteSur add-ons are merged into `main`. A real Ubuntu 24.04.5.1 ISO was
remastered end to end by the engine and booted under SeaBIOS and OVMF; results, including every check that did not
run, are in [`docs/test-report.md`](docs/test-report.md). Open items per phase are in [`docs/phases/`](docs/phases/).
Checkpoint 1 defaults are in [`docs/decisions.md`](docs/decisions.md) (C1-1 … C1-8) and can be changed.

User guide: [`docs/user-guide.md`](docs/user-guide.md).

## Layout

| Path | What |
|---|---|
| `cmd/isobuilder-cli/` | Headless CLI: `preflight`, `new`, `generate`, `check`, `dry-run`, `build`, `verify`, `diag` |
| `main.go`, `app.go`, `frontend/`, `wails.json` | Wails v2 desktop shell |
| `internal/` | Host adapters, preflight, project and recipe, theme/audio/legacy/wine options, archive index and search, GitHub client, compatibility checks, build runner, verification, error catalogue, diagnostics; `internal/workflow` is shared by the app and the CLI |
| `engine/` | Linux-side bash and Python scripts, embedded into the binaries and run as root in the build environment |
| `frontend/test/` | Wizard UI test against a fake engine (`node wizard-e2e.mjs`) |
| `scripts/package/` | `.deb` and AppImage packaging used by the release workflow |
| `packaging/windows/` | Windows package: `Build-Package.ps1` (PowerShell) and `build-package.sh` make the zip with `isobuilder.exe`, `isobuilder-cli.exe`, `Build-Iso.ps1`, docs and checksums |
| `marketing/` | Product page, wizard screenshots (also packed into the Windows zip) |
| `Build-Iso.ps1` | Thin Windows wrapper over the CLI |
| `scripts/ci/` | Host-scope and hygiene checks run in CI |
| `spikes/` | Phase 0 feasibility scripts for the Ubuntu remaster (not product code) |
| `docs/` | Decisions, licences, exit codes, phase docs, test report, evidence |
| `old-build/` | The earlier Vib-based build, archived for reference; never built or shipped |

## Develop on Windows

1. Install Go 1.27.5 and the Wails v2.17.2 CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2`).
2. Clone or unzip this tree anywhere **outside** OneDrive-synced folders. Line endings stay LF (`.gitattributes`).
3. `go test ./internal/... ./cmd/... ./scripts/...` and `go run ./scripts/ci/hostscope .` / `go run ./scripts/ci/hygiene .`.
4. `go run ./cmd/isobuilder-cli preflight` checks the WSL2 build environment. The spike runs inside WSL2:
   `sudo SPIKE_ISO=/path/to.iso spikes/run-all.sh` (work tree on the WSL ext4 disk, never under `/mnt/c`).

## Build the Windows programs

The `.exe` files are not committed (`*.exe` is ignored) and are only published by a tagged release, so build them from
this tree. Needs Go 1.27.5 (from `go.mod`) and Windows PowerShell. No bash or zip needed.

```powershell
powershell -ExecutionPolicy Bypass -File packaging\windows\Build-Package.ps1
```

Output: `dist\isobuilder-<version>-windows-x64\` and a `.zip` of the same name with `isobuilder.exe`,
`isobuilder-cli.exe`, `Build-Iso.ps1`, README, FEATURES, LICENCES, the wizard screenshots and `SHA256SUMS.txt`. Unzip it
outside OneDrive, then:

```powershell
.\Build-Iso.ps1 -Project C:\Projects\studio -New -Iso D:\isos\ubuntu-24.04.5-desktop-amd64.iso -Name "Studio Desk" -Id studio-desk
.\Build-Iso.ps1 -Project C:\Projects\studio -Confirm
```

Only the CLI: `go build -trimpath -o isobuilder-cli.exe ./cmd/isobuilder-cli`. On Git Bash or Linux,
`packaging/windows/build-package.sh` does the same and needs `zip`. On Linux the desktop app is
`go build -tags desktop,production,webkit2_41 -o build/bin/isobuilder .` (needs `libwebkit2gtk-4.1-dev`).

`wails build` also works, but it leaves untracked files (`build/appicon.png`, `build/windows/`, `frontend/app/wailsjs/`,
now ignored) and gives the exe Wails' generated icon instead of `packaging/windows/isobuilder-256.png`.

If the window closes at once or the app exits with code 1, end leftover `msedgewebview2.exe` processes of an earlier run
(they share `%APPDATA%\<exe name>\EBWebView`) and start it again.

## Develop on Linux

Same Go commands. The spike runs natively as root (see `spikes/README.md`). The Wails build needs
`libwebkit2gtk-4.1-dev` and the `webkit2_41` build tag.
