# Phase 13: Packaging, release and end-to-end

## Goal
Installable builds for both hosts.

## Scope
`.github/workflows/release.yml`, `scripts/package/{deb.sh,appimage.sh}`, `Build-Iso.ps1`, README, `docs/user-guide.md`.

## What's done
- [x] Release workflow on a `v*` tag: Windows portable zip (app, CLI, `Build-Iso.ps1`) and NSIS installer via Wails; Linux `.deb` and AppImage; `SHA256SUMS`; a draft release.
- [x] `Build-Iso.ps1`: preflight → (new) → generate (`-Confirm` to write) → check (`-Simulate`) → build, with plain messages per exit code.
- [x] `.deb` built locally from the CLI binary as a smoke test (`dpkg-deb -c` lists `/usr/bin/isobuilder{,-cli}` and the desktop file).
- [x] CI: shellcheck of `engine/`, the wizard UI test on both runners.

## Open items
- The release workflow has not run (no tag pushed). The AppImage step needs `APPIMAGETOOL_URL` and `APPIMAGETOOL_SHA256` repository variables (D-018).
- End-to-end runs on a clean Windows 11 + WSL2 machine and a clean Linux machine: not run.
- GitHub Actions are referenced by tag, not by commit SHA (open since Phase 1).

## Exit criteria
Not met yet: artifacts and clean-machine evidence are open.
