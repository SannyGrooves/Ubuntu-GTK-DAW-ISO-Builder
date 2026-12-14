# Phase 1: Foundations, host adapters, CI

## Goal
One shared engine with two thin host adapters, a CLI with stable exit codes, logging that cannot leak the token, and CI that enforces the host scope and LF line endings.

## Scope
Go module, Wails v2 shell, `internal/{host,hostselect,runner,preflight,logging,validate,exitcode,version}`, `cmd/isobuilder-cli`, `scripts/ci/{hostscope,hygiene}`, `.github/workflows/ci.yml`.

## What's done
- [x] Go module `isobuilder` (Go 1.27.5), dependencies: Wails v2.17.2, yaml.v3, x/sys, go-crypto, xz, go-keyring.
- [x] Wails CLI v2.17.2 installed (`%USERPROFILE%\go\bin\wails.exe`).
- [x] `.gitattributes` (LF everywhere), `.gitignore`.
- [x] `internal/host`: Adapter interface, `Output`/`Check` helpers, `ExitError`.
- [x] `internal/host/wsl2`: wsl.exe command building, path conversion both ways, distro list parsing (localized header, UTF-16), work dir refuses `/mnt/*`, exit code normalisation.
- [x] `internal/host/linuxnative`.
- [x] `internal/host/hosttest`: scripted fake adapter for tests.
- [x] `internal/hostselect`: picks the adapter; skips `docker-desktop` distros; guidance instead of installing WSL.
- [x] `internal/runner`: engine detection (Podman → Docker), streamed and redacted step logs, `StepError` with the output tail, cancellation.
- [x] `internal/preflight`: reachability first, then work dir, engine (rootless), Vib 1.1, ISO tools, git, QEMU, disk, RAM, CPU, KVM, DNS. Unreachable → all skipped.
- [x] `internal/logging`: JSON slog handler + line writer; masks registered secrets and GitHub token shapes.
- [x] `internal/validate`: reserved names, bad characters, trailing dot/space, case collisions, path length.
- [x] `cmd/isobuilder-cli`: `version`, `exit-codes`, `preflight [--distro] [--json]`; `docs/exit-codes.md` kept in step by a test.
- [x] Wails shell (`main.go`, `app.go`, `frontend/app`) with the build-environment page; compiles on Windows.
- [x] CI workflow for windows-latest and ubuntu-latest; host-scope and hygiene tools with tests.

## Errors encountered
| Symptom | Cause | Fix |
|---|---|---|
| Preflight said podman, git, xorriso were "missing" | The WSL distro never started (E-001), and every command failed with −1 | Added `PF-REACH`; if it fails, all other checks are **skipped**. Test `TestUnreachableEnvironmentSkipsEverything`. |
| Exit code printed as 4294967295 | Windows exit codes are unsigned | wsl2 adapter converts to int32 (−1). |
| WSL error text missing from the report | wsl.exe prints errors on stdout | `host.Output` falls back to stdout when stderr is empty. |
| gofmt flagged `linuxnative.go`; file started with a BOM | PowerShell 5.1 `Set-Content -Encoding utf8` writes a BOM | Removed the BOM; the hygiene check now fails on BOMs; edit files with the Bash/Write tools only. |
| `go test -race` would fail on the Windows runner | The race detector needs cgo | CI uses `-race` on Linux only. |

## Incompatibilities found and the fallback chosen
- Wails v2 on Linux needs `libwebkit2gtk-4.1-dev` and the `webkit2_41` build tag on current Ubuntu → CI installs it and passes the tag.
- The frontend is plain HTML/CSS/ES modules in `frontend/app` (no npm build), so the app builds with Go alone. `frontend/dist` was avoided because `dist` is a skipped folder in the repo checks.

## Open items
1. CI runs on GitHub and is green on both hosts (PRs #1 to #3). The Actions are still pinned by tag, not commit SHA (see `mainreport.md`, O13).
2. WSL2 and Linux runs of the adapters: unverified until E-001 is fixed (needs an elevated `Restart-Service WslService` or a reboot).
3. The GUI was compiled but not opened on screen.
4. Cancellation through `wsl.exe` kills the Windows-side process. Whether the engine process inside WSL2 stops with it is **unverified**; `internal/build` then runs chroot-down while a stage might still run. Tracked as P15 in `docs/v2-plan.md` (v2 phase U1: the sandbox runner stops the whole PID namespace on cancel; checked on Windows in U8). The earlier note about stopping a build container is retired with the container-based pipeline.

## Test evidence
- `go vet -tags desktop,production ./...` clean; `gofmt -l .` empty.
- `go test ./...` on Windows: 11 packages ok (cli, exitcode, host, wsl2, hostselect, logging, preflight, runner, validate, hostscope, hygiene).
- `go run ./scripts/ci/hostscope .` → passed; `go run ./scripts/ci/hygiene .` → passed.
- Built `build/bin/isobuilder.exe` (GUI, 17 MB) and `build/bin/isobuilder-cli.exe` (5 MB).
- `isobuilder-cli preflight` on this machine → exit 10, `PF-REACH` fail with the real `ERROR_SHARING_VIOLATION` message, 11 checks skipped.

## Exit criteria
| Criterion | Status |
|---|---|
| Both adapters pass the shared contract tests | Met for the fake and wsl2 (with scripted wsl.exe); linux-native has unit tests only |
| CLI exit codes documented and tested | Met |
| No token can reach logs | Met (tests for messages, attributes, groups, errors, streamed lines) |
| CI green on both hosts | Met (GitHub Actions, `windows-latest` and `ubuntu-latest`) |
| Host-scope and line-ending checks pass | Met locally |
