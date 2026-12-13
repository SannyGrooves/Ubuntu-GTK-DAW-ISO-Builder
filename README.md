# ISO Builder (working name)

A desktop wizard and a headless CLI that remaster a **stock Ubuntu Desktop ISO** (24.04 LTS tier 1, 26.04 LTS
tier 2) into a verified, bootable ISO with the WhiteSur theme stack, a low-latency audio profile, legacy-hardware
support and optional Windows `.exe` support through Wine. Hosts: **Windows 11 x64** (build work in WSL2) and
**Linux x64**.

The full specification is [`optimized-prompt.md`](optimized-prompt.md). The task that produced this tree is in
[`docs/rebuild-task.md`](docs/rebuild-task.md).

## Status

**Phase 0 (research and feasibility) is done and waiting at Checkpoint 1** for the owner's reply.
See [`phasereport.md`](phasereport.md), [`docs/phases/phase-00-research.md`](docs/phases/phase-00-research.md),
[`docs/decisions.md`](docs/decisions.md) and [`docs/test-report.md`](docs/test-report.md).

## Layout

| Path | What |
|---|---|
| `cmd/isobuilder-cli/` | Headless CLI (`version`, `exit-codes`, `preflight` so far) |
| `main.go`, `app.go`, `frontend/`, `wails.json` | Wails v2 desktop shell |
| `internal/` | Host adapters (WSL2, Linux), preflight, logging with redaction, exit codes, validation |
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
