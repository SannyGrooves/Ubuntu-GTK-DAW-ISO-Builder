# ISO Builder (working name)

A desktop wizard and a headless CLI that remaster a **stock Ubuntu Desktop ISO** (24.04 LTS tier 1, 26.04 LTS
tier 2; 24.10, 25.04, 25.10 and 26.10 experimental, D-027) into a verified, bootable ISO with the WhiteSur theme stack, a low-latency audio profile, legacy-hardware
support and optional Windows `.exe` support through Wine. Hosts: **Windows 11 x64** (build work in WSL2) and
**Linux x64**.

The full specification is [`optimized-prompt.md`](optimized-prompt.md). The task that produced this tree is in
[`docs/rebuild-task.md`](docs/rebuild-task.md).

## Status

Phases 1–13 are built on branch `phases-01-13` (stacked on `phase-00-research`). A real Ubuntu 24.04.5.1 ISO was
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
| `scripts/wsl/` | Setup and install scripts for the Linux app in a WSL2 distro (`setup.sh`, `install.sh`, `Setup-WslApp.ps1`) |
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

## Develop on Linux

Same Go commands. The spike runs natively as root (see `spikes/README.md`). The Wails build needs
`libwebkit2gtk-4.1-dev` and the `webkit2_41` build tag.

## Linux app and WSL2

The Linux build also runs **inside a WSL2 distro** and opens on the Windows desktop through WSLg. In WSL2 it gets
root from `wsl.exe -u root`, so there is no sudo password, and it accepts Windows paths and writes the finished ISO
to a Windows folder. Setup, what was missing, what was checked and what is open: [`docs/linux-wsl2-app.md`](docs/linux-wsl2-app.md).

```powershell
.\scripts\wsl\Setup-WslApp.ps1 -Distro Ubuntu-26.04          # plan only, changes nothing
.\scripts\wsl\Setup-WslApp.ps1 -Distro Ubuntu-26.04 -Yes -Build
```

Inside the distro: `sudo scripts/wsl/setup.sh` then `scripts/wsl/install.sh`.
