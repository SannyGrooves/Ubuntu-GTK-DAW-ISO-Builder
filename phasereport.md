# Phase report

A running handoff log, one section per finished phase, so work can resume from here if a session ends.
Full detail lives in `docs/phases/phase-NN-*.md`, `docs/decisions.md` and `docs/test-report.md`.
The earlier Vib-based log is in `old-build/phasereport.md`.

---

## Rebuild from old-build + Phase 0 (Ubuntu remaster) — 2026-12-13, stopped at Checkpoint 1

**What is built**
- `old-build/`: the earlier Vib-based project, archived unchanged (no `.git`, binaries or `work/`).
- Repository root: the Go module from `old-build/` carried over (host adapters, preflight, logging, exit codes,
  validation, CLI, Wails shell, CI checks). Retired: `internal/runner` and the Vib and container-engine preflight checks.
- `spikes/`: a new Phase 0 spike for the Ubuntu remaster pipeline that ran end to end on
  `ubuntu-24.04.5.1-desktop-amd64.iso`: verify → extract (no loop mounts) → theme stack in a plain chroot →
  live-layer fix-up → zstd squashfs → one install source → xorriso replay → headless QEMU boot (SeaBIOS and OVMF)
  → theme check.
- Docs: `docs/decisions.md` (W-001, U1–U14, SC notes, P0-01…P0-12, E-003), `docs/licences.md`, `features.md`
  (new IDs), `development.md` (replaces `development-vib.md`), `docs/phases/phase-00-research.md`,
  `docs/test-report.md`, `docs/rebuild-task.md`, evidence in `docs/evidence/`.

**Errors (found by the booted checks, fixed in the spike)**
- WhiteSur's libadwaita files were symlinks to the build user's home → dangling in `/etc/skel`. Relinked.
- Blur my Shell's release zip has no compiled schema in its own `schemas/` directory → the extension failed to
  enable. Now compiled there.
- WhiteSur's installer aborts in a clean chroot without `USER`; its `-l` refuses root. Both handled.

**Incompatible / corrected**
- Language layers shadow dpkg status and compiled schemas after install (U1) → dropped with the single source.
- The kernel is not in the merged root; the installer installs it from the ISO pool (U4).
- Ubuntu's default extensions come from `modes/ubuntu.json` (U5); its GSettings defaults use `:ubuntu` sections.
- Neither the live user nor the installed user is in `audio` by default (U7).
- `linux-lowlatency-hwe-24.04` exists on noble (SC9 correction).
- Installing build deps upgrades image packages (P0-08, owner decision).
- Under QEMU software emulation GNOME Shell crashes in llvmpipe — the stock ISO too (control boot).

**What needs to be done (after the owner replies to Checkpoint 1)**
- Answer the Checkpoint 1 questions in `docs/phases/phase-00-research.md`.
- Copy `daw-iso/docs/cubic-analysis.md` into `docs/`.
- Run the spike on 26.04.1 and inside WSL2 once E-001 is fixed; boot with KVM for real timings.
- Then Phase 1.

---

## Phases 1–13 and the definition-of-done work — 2026-12-13 to 2026-12-14 (merged to `main`)

- Phases 1 to 13 built (PR #2); definition-of-done work (PR #3): floor boot tests, real lean build, `check --simulate`
  on a real ISO, Ubuntu 26.04.1 support (D-019 to D-022).
- Real builds: 24.04.5.1 (builds 3 and 4) and 26.04.1 (build 5), all booted under BIOS and UEFI; 0 failed checks.
- Still open: WSL2 on a real Windows PC (E-001), Wine booted (D-014), installer test (U14), hardware-only audio checks,
  release workflow (D-018).
- Full state, errors, open items and the schematic analysis: `mainreport.md` and `docs/schematics/`.

---

## Linux app optimized for WSL2 (D-026) — 2026-12-15

**What is built**
- `linuxnative` has a WSL2 mode: root through `wsl.exe -d <distro> -u root` (no password), Windows paths accepted,
  work dir must be on the distro's ext4 disk. Files: `internal/host/linuxnative/wsl.go`, `internal/host/env.go`,
  `app_wsl.go`, `platform_linux.go`, `platform_other.go`.
- Preflight: `PF-ROOT`, `PF-THEME-TOOLS`, `PF-ENGINE-TOOLS`, `PF-WSL`, `PF-WSLG`, `PF-WSL-INTEROP`, `PF-WSLCONFIG`;
  `PF-WORKDIR` checks the file system; KVM is probed as root.
- Wizard: WSL2 banner, Windows-path conversion, default folders, Windows path and Explorer button on the result page.
- Packaging: `.deb` installs the icons; desktop entry has `StartupWMClass`; `scripts/wsl/setup.sh`, `install.sh`,
  `Setup-WslApp.ps1`.
- Docs: `docs/linux-wsl2-app.md` (gaps G1–G17, results, troubleshooting), D-026, HOST-10 … HOST-13.
- Checked in the owner's Ubuntu 26.04 distro: the new Linux test binaries pass, `wsl.exe -u root` works from inside
  the distro without a password, `setup.sh` installed the 8 packages, `install.sh` built and installed the app and
  CLI (cgo link against GTK 3 and WebKitGTK 4.1 works), `isobuilder-cli preflight` passes 17 of 17, the app window
  opened under WSLg and showed the WSL2 banner from the real backend, and `deb.sh` produced a valid `.deb`.

**Errors met on the way**
- Go cannot lock files on a `\\wsl.localhost` share; builds and tests ran on a mirror of the tree on a Windows drive.
- A `"﻿"` in a Go string literal was written as a raw BOM and the compiler refused it; replaced with
  `string(rune(0xFEFF))`.
- My first `checkEngineTools` skipped the PyYAML probe when every tool was present; rewritten and tested.
- `wsl.exe` output eaten when `printf` was passed through Git Bash; used script files for the probes.
- The first real build failed: the unzipped tree holds 400 `:Zone.Identifier` marker files and Go refuses to embed
  `frontend/app` with one inside. `install.sh` now builds from a clean copy in `~/.cache` (gap G18); the tree itself
  was not changed.
- Scripts lost their execute bit in the zip (`deb.sh` gave "Permission denied"); run them with `bash <script>`.

**Incompatible / corrected**
- `PF-THEME-TOOLS` was in the docs and the fake backend but not in `preflight.go`; added.
- A `.deb` did not install the icon named by its own desktop entry; added.
- `CreateProject` used `filepath.Abs` on Windows paths typed into a Linux app; now converted first.

**What needs to be done**
- **Not run**: a full ISO build started from the Linux app; clicks on Browse and "Show in Windows Explorer" in the real
  window; the Windows Start menu entry (WSLg lists it after the distro restarts).
- Run `frontend/test/wizard-e2e.mjs` (Playwright) in CI or locally; only `node --check` and a manual browser pass ran.
- HOST-08 cleanup and VHDX guidance, a graphical sudo prompt for plain Linux, AppImage FUSE note (G14–G16).


## Phase 14 (D-027): Ubuntu 24.04 to 26.10, LTS and interim (2026-12-15)

**What was built**
- `internal/release`: one table of six releases (suite, GNOME Shell, LTS or interim, tier, end-of-life month, User Themes
  package). `isoinfo`, `recipe`, `compat`, `theme` and the wizard read it; `TestEngineListMatches` keeps
  `engine/00-analyze.sh` in step.
- Compat findings `CMP-RELEASE-EXPERIMENTAL` (24.10, 25.04, 25.10, 26.10) and `CMP-RELEASE-EOL` (past the nine-month end).
- Engine: `20-chroot-up.sh` switches the chroot's apt to `old-releases.ubuntu.com` when the archive no longer serves the
  suite; `59-chroot-down.sh` restores the files.
- Wine: suites for oracular, plucky, questing and stonking; default `winehq-stable` outside 24.04; i386 only on noble,
  oracular and plucky.
- GNOME Shell 51: WhiteSur Shell theme on with a warning, a Logo Menu pin for 51, login-screen theme refused above Shell 50.
- Docs: D-027, U15, ISO-13, ISO-14, THM-32, WIN-07, README, user guide, `docs/errors.md` regenerated (new SRC-ISO text).
- Checked: gofmt, `go vet`, the full `go test`, hygiene, host-scope, `node --check`, `bash -n` and shellcheck on the changed
  engine scripts; the apt rewrite was run on a sample `ubuntu.sources` in the Ubuntu 26.04 distro.

**Errors met on the way**
- Existing tests assumed Shell 51 had no WhiteSur Shell theme and that WhiteSur had no 47 gap; updated to Shell 52 and 47.
- Git Bash rewrote `/mnt/c/...` paths for `wsl.exe`; the WSL probes ran from PowerShell instead.
- The per-release ISO file-list check was blocked by the session's permission classifier once and ran on a repeat: all six
  releases list `minimal`, `minimal.standard` and `minimal.standard.live` squashfs files, `install-sources.yaml` and manifests.
  The `.disk/info` probe was unreliable on the older lists, so that file's content is unchecked.

**Incompatible**
- Rounded Window Corners, Search Light and Dash2Dock Lite have no pinned release for Shell 51: unavailable, with the reason.
- yabridge works only on 24.04 (SC6); the other five releases refuse it.
- The GNOME OS nightly ISO is not Ubuntu and is still refused.

**What needs to be done**
- Boot one build from each of 24.10, 25.04, 25.10 and 26.10 (needs the ISOs: about 6 GiB each, owner's go-ahead for each
  download) and check the `.disk/info` line, the `install-sources` form, the old-releases fallback and the theme on Shell 47 to 51.
- A vendored Rounded Window Corners build for Shell 51, and pins for Search Light and Dash2Dock Lite once they list 51.
- The GDM 51 sign-in screen needs its own login theme before the login-screen option can return on Shell 51.


## Fix: "Verify ISO and create project" did nothing useful (2026-12-15)

**Errors found**
- `engine/run-sandboxed.sh` (D-023) runs as root and created every new project's work folder as `root`, so the next
  step, copying the engine into it as the ordinary user, failed with "Permission denied". Every new project was
  affected, on both hosts.
- A desktop started by a system service (xrdp, TigerVNC) has no `WSL_DISTRO_NAME`. The Linux app then fell back to
  `sudo`, which waited for a password that cannot be typed into a window.
- A `SHA256SUMS` with Windows line endings was reported as "not listed".

**What was fixed**
- The keeper hands the work folder, and parents it creates or finds owned by root, to the user; `scripts/ci/sandbox-test.sh`
  case 6 covers it.
- The distro name comes from `wslpath -w /` when the variable is missing; `sudo` gets `-n` when there is no terminal.
- `05-verify.sh` accepts CR LF.
- Page 1 shows "Verifying the ISO…", disables the button meanwhile and scrolls an error into view.
- Checked with a real `ubuntu-26.04.1-desktop-amd64.iso` (SHA-256 equal to the published one): create succeeds from the
  Windows CLI and from the Linux app's CLI in the xfce session's environment under `systemd-run`.

**Incompatible / not the fix**
- Adding the user to the `root` group does not help: the folders are mode 755, so the group cannot write. Done on the
  owner's request; undo with `sudo gpasswd -d <user> root`.

**What needs to be done**
- Done later the same day: with the official `SHA256SUMS` and `.gpg` from releases.ubuntu.com/26.04/ the signature verifies
  (CD image key `843938DF228D22F7B3742BC0D94AA3F0EFE21092`) and create reports "signature passed".
- Without `SHA256SUMS.gpg` the result says "signature failed" although it was not run: word it "not checked".
- The click in the real window under VNC was not repeated; the same code ran from the command line.


## Fix: theme stage failed with "Can't install in the source directory" (2026-12-15)

**Errors found**
- `engine/30-theme.sh` runs the WhiteSur installers as `nobody` but built them under the work folder, inside the user's
  home. Ubuntu home folders are mode 750, so `nobody` could not enter: the installer resolved its own folder as `.` and
  refused every destination containing a dot.
- The Result page showed the path of an ISO that was never written.

**What was fixed**
- The theme stage builds in its own `mktemp` folder under `/var/tmp`, removed on exit.
- The Result page says that the last build did not finish when there is no ISO.
- Reproduced with the pinned sources: the old place gives the same error; from `/var/tmp`, in a private mount and PID
  namespace as in a build, the GTK and Shell theme, libadwaita and icon installers all exit 0.

**Incompatible**
- Run outside the build sandbox on a machine with a running XFCE session, WhiteSur calls `xfce4-panel -r` and fails.
  Inside the sandbox it cannot see that session.

## Fix: wine stage failed, "WineHQ does not offer wine-stable-amd64" (2026-12-15)

**Errors found**
- `internal/wine` asked every suite for `wine-<branch>-amd64`. WineHQ's questing, resolute and stonking suites are
  WoW64 only and have no per-architecture packages (the project brief already said so for resolute), so every build with
  Wine on 25.10, 26.04 or 26.10 stopped here.

**What was fixed**
- The per-architecture packages are requested only for suites with i386 (noble, oracular, plucky).
  `TestPackageNamesPerSuite` covers every suite; the 26.04 golden recipe lost the two lines. The names were checked
  against each suite's published `Packages` index.

**What needs to be done**
- A project confirmed before this fix has a changed recipe on those releases and must be confirmed again.

## Build page progress bar, and Ubuntu's wine next to WineHQ's (2026-12-15)

**Errors found**
- `winehq-stable` and `winehq-staging` declare `Conflicts: wine, wine-amd64, wine-i386`. A project with the Wine feature
  and Ubuntu's `wine` among its apps failed at the apps stage with apt's "unsatisfiable dependencies".
- The APT-UNMET hint said to remove the first package listed, which is just the first app of the whole selection.
- The Build page's log jumped to its first line on every event, so the newest output was never visible.

**What was built**
- Progress bar under the log on page 10 (stage n of N, sticky at the bottom of the window, red when the build stops).
  Stage events carry `step` and `total`. It counts stages, not time.
- The log follows its newest line unless it was scrolled up.
- Compatibility error `CMP-WINE-UBUNTU` with the one-click fix `remove-app:<name>`; clearer APT-UNMET hint.
- Checked: a simulated install of a real 59-app selection resolves once `wine` is left out (916 packages, no removals).

**What needs to be done**
- `frontend/test/wizard-e2e.mjs` has new progress bar steps; it was not run here (Playwright is not installed), the
  states were checked by hand in a browser against the test backend. CI runs it after a push.

## Wine version dropdown, and Wine 9.4 for iLok (2026-12-15)

**What was built**
- Page 6: the Wine version is a dropdown per branch, from `internal/wine` for the ISO's release: every stable,
  staging and devel version in each suite's Packages index on 2026-12-15. An unavailable saved version stays visible
  and marked. Staging validation is now membership in that list, not a range; new WineHQ releases need the table
  updated.
- iLok: Wine 9.4 compiled from the `wine-9.4` tag (commit 1719aef8…) in a throw-away overlay over the image and
  installed to `/opt/wine-9.4`; the first-login script uses it with its own prefix `~/.wine-ilok`.
- iLok is offered on 24.04 to 25.04 only (owner's rule): notice on page 5, error `CMP-ILOK-RELEASE` with a fix above.

**Facts checked**
- Ubuntu universe `wine`: 9.0~repack-4build3 on 24.04, 24.10 (entry now "Obsolete") and 25.04; 10.0~repack from
  25.10 on (Launchpad).

**Not verified**
- The Wine 9.4 compile has not been run: it needs a build from a 24.04 or 25.04 ISO.
- That iLok License Manager works under Wine 9.4 is not known (SC7 still applies).

## Background select and icon pack (2026-12-16)

**What was built**
- Page 6, Theme: "Background select" (builder's wallpaper, two Ubuntu-DAW backgrounds, own JPG or PNG, Ubuntu's own)
  and "Change icon pack" (default pack zagnut531/macOS-27-Icons, WhiteSur, Yaru), each with Browse where needed (D-028).
- `engine/lib/iconpack.py` makes an icon theme of 27 applications over WhiteSur from the pack's PNG files.
- README wizard pictures retaken (24). Playwright is not installed here, so the installed Edge was driven over the
  DevTools protocol through the same steps as `frontend/test/screenshots.mjs`.

**Errors found and fixed**
- Check `one-dock` failed on every image with dock magnification: Dash2Dock Lite was not counted as a dock.

**Not compatible / limits**
- Snap applications (Firefox, App Center) name their icon by path, so no icon pack changes them.
- The default icons have no licence: an ISO that holds them is not for publishing or selling.
- The two Ubuntu-DAW backgrounds use one picture for light and dark. A folder you name for the icons is not
  compared with the pinned commit.

**What needs to be done**
- The new pinned download of the icon pack (about 250 MB) has not been run; the build tested a local folder.
- The wizard browser test has a new step for the two dropdowns; CI runs it after the push.
