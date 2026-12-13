# Phase report

A running handoff log, one section per finished phase, so work can resume from here if a session ends.
Full detail lives in `docs/phases/phase-NN-*.md` and `docs/decisions.md`.

---

## Phase 0: Research and feasibility — finished 2026-12-13 (spike not run)

**What is built**
- `docs/decisions.md`: hypotheses H1–H7 confirmed or corrected with sources; design decisions D-001…D-007; environment notes E-001, E-002.
- `docs/licences.md`.
- `spikes/` — six scripts and a hand-written Vib recipe that prove recipe → image → ISO → boot → theme check.
- `internal/theme/assets/theme-defaults.py` — writes the GSettings vendor override, keeping already-enabled extensions.
- Toolchain: Go 1.27.5 at `C:\Users\LLM\sdk\go1.27.5` (on the user PATH).

**Errors**
- WSL2 distro `Ubuntu-26.04` cannot start: its `ext4.vhdx` is attached to Windows as disk 6 (`ERROR_SHARING_VIOLATION`). `wsl --shutdown`, `wsl --unmount`, `Dismount-DiskImage` did not help. Needs an elevated `Restart-Service WslService`, or a reboot.
- `curl` web fetches were blocked by the session classifier; sources were read in the in-app browser.

**Incompatible / corrected**
- Vanilla OS base images are Debian **sid** (dated snapshot), not trixie. The locked trixie sources are kept with APT pin priority 100, and the compatibility checker warns.
- `vib build` only writes the Containerfile; `vib compile` builds. Vib is GPL-3.0, so it is run as a process, never linked.
- WhiteSur's GTK4 option is per-user → copied to `/etc/skel`.
- Kernel choice: stock only until verified.

**What needs to be done**
- Run `bash spikes/run-all.sh` inside a working WSL2 distro or on a Linux host; record thresholds, the image's GNOME Shell version, and whether `base: build` works.
- Confirm WhiteSur options at the pinned commit; confirm GSettings override precedence; read the Penguins' Eggs licence.

---

## Phase 1: Foundations, host adapters, CI — finished 2026-12-13 (CI not run)

**What is built**
- Go module `isobuilder` (Go 1.27.5, Wails v2.17.2); Wails CLI installed.
- `internal/host` (+ `wsl2`, `linuxnative`, `hosttest` fake), `internal/hostselect`, `internal/runner`, `internal/preflight`, `internal/logging` (token redaction), `internal/validate` (Windows-hostile names), `internal/exitcode`, `internal/version`.
- `cmd/isobuilder-cli`: `version`, `exit-codes`, `preflight [--distro] [--json]`; `docs/exit-codes.md`.
- Wails GUI shell (`main.go`, `app.go`, `frontend/app/`) with the build-environment page.
- `.github/workflows/ci.yml` (windows-latest + ubuntu-latest), `scripts/ci/hostscope`, `scripts/ci/hygiene`, `.gitattributes`.
- Tests: 11 packages green on Windows; both repo checks pass; GUI and CLI binaries build.

**Errors**
- Preflight first reported tools as "missing" when WSL never started → fixed with a reachability check; everything else is now "skipped".
- wsl.exe exit code 4294967295 and errors on stdout → normalised to −1, message captured.
- PowerShell 5.1 wrote a BOM into a Go file → removed; hygiene check now catches BOMs.

**Incompatible**
- Wails on Linux needs webkit2gtk-4.1 + the `webkit2_41` tag (handled in CI).
- Race detector needs cgo → `-race` on the Linux runner only.

**What needs to be done**
- Push to a remote and get CI green; then pin the Actions to commit SHAs.
- Fix WSL (E-001) and run `isobuilder-cli preflight` + `spikes/run-all.sh` for real.
- Open the GUI once on screen.
- Next: Phase 2, the recipe engine.
