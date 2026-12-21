# Features

Every feature has an ID (prefixes from `optimized-prompt.md` section 3), a priority (P0 must ship, P1 should ship,
P2 nice to have), the phase that builds it (section 14) and a status:
`planned`, `in progress`, `spike` (proven by the Phase 0 spike, no product code yet), `done` (code + tests),
`done, unverified` (code + unit tests, no booted-ISO or WSL2 evidence yet), `retired`, `blocked`.

The earlier Vib-based list is in `old-build/features.md`. Its FND and HOST rows carry over; REC, VIB and DEB are retired
(replaced by PLN, ISO and APT). Last updated: 2026-12-14, WhiteSur add-ons and updates switch (D-024).

## Foundations (FND)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| FND-01 | Repository layout, Go module `isobuilder`, LF everywhere (`.gitattributes`) | P0 | 1 | done (carried over) |
| FND-02 | Structured JSON logging with secret redaction (`internal/logging`) | P0 | 1 | done (carried over) |
| FND-03 | `isobuilder-cli` with stable exit codes (`docs/exit-codes.md`) | P0 | 1 | done: version, exit-codes, preflight, new, generate, check, dry-run, build, verify, diag |
| FND-04 | CI on `windows-latest` and `ubuntu-latest` only | P0 | 1 | done, not run (workflow present, no CI run yet) |
| FND-05 | Host-scope check (`scripts/ci/hostscope`) | P0 | 1 | done (skips `old-build/`, `upstream/`, `isos/`, `work/`) |
| FND-06 | Line-ending, BOM and file-name check (`scripts/ci/hygiene`) | P0 | 1 | done |
| FND-07 | `Build-Iso.ps1` thin Windows wrapper over the CLI | P1 | 1 | done, not run on Windows |
| FND-08 | Engine harness: start an engine script with one JSON input, parse `STAGE\|STATUS\|message`, chroot-down on exit (`internal/build`) | P0 | 1 | done (`internal/build`) |

## Hosts (HOST)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| HOST-01 | `HostAdapter` interface | P0 | 1 | done (carried over) |
| HOST-02 | WindowsWSL2 adapter | P0 | 1 | done, unverified (E-001) |
| HOST-03 | LinuxNative adapter | P0 | 1 | done, unverified |
| HOST-04 | Path conversion Windows ↔ WSL | P0 | 1 | done |
| HOST-05 | Preflight: reachability, work dir on ext4, ISO tools, git, QEMU/OVMF, disk, RAM, CPU, KVM, DNS | P0 | 1 | done; Vib and engine checks retired (P0-11); sudo/sandbox check planned |
| HOST-06 | Windows-hostile names, case collisions, long paths, 32-char volume label (`internal/validate`) | P0 | 1 | done (label limit planned) |
| HOST-07 | Guidance when WSL2 is missing or a distro will not start (never installs silently) | P0 | 1 | done |
| HOST-08 | Antivirus and VHDX-growth warnings, cleanup guidance (S22) | P1 | 1 | planned |
| HOST-09 | Container runner (Podman/Docker) | — | — | retired |
| HOST-10 | Linux app inside WSL2 (`linuxnative` WSL2 mode, D-026): root through `wsl.exe -u root`, no password | P1 | — | done; built and opened under WSLg; full build from the app not run |
| HOST-11 | Preflight for root, theme tools, engine tools, file system of the work dir, WSL1/WSLg/interop/`.wslconfig` | P1 | — | done |
| HOST-12 | Windows paths accepted on Linux, default folders, ISO shown in Windows Explorer | P1 | — | done |
| HOST-13 | `scripts/wsl/` setup and install scripts, `.deb` icons and desktop entry | P1 | — | done; `setup.sh`, `install.sh` and a `.deb` build run in the owner's distro |

## Build plan, recipe and project (PLN)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| PLN-01 | Versioned project file and resume (`internal/project`) | P0 | 3 | done |
| PLN-02 | Typed `build-recipe.yml` model (own schema) | P0 | 3 | done |
| PLN-03 | Deterministic generator (stable step ids, LF, locked sources verbatim) | P0 | 3 | done |
| PLN-04 | Validator (id charset, version, label length, hostile names, locked sources) | P0 | 3 | done |
| PLN-05 | Atomic writer behind the confirmation token (temp, rename, `.bak`; CLI `--confirm`) | P0 | 3 | done |
| PLN-06 | Overlay-file preview for the gate page | P0 | 3 | done |
| PLN-07 | Golden recipes (`testdata/golden/`) | P0 | 3 | done |

## Remaster engine (ISO)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| ISO-01 | Source ISO check: size, SHA-256 vs `SHA256SUMS`, `gpgv` signature (`internal/isoinfo`) | P0 | 2 | done, booted (build 3, 24.04) |
| ISO-02 | `00-analyze.sh`: xorriso reports, release, suite, layers, Shell version → `analysis.json` | P0 | 2 | done, booted (build 3, 24.04) |
| ISO-03 | `10-extract.sh`: extract without loop mounts; merge layers with whiteout handling | P0 | 2 | done, booted (build 3, 24.04) |
| ISO-04 | `20-chroot-up.sh` / `59-chroot-down.sh`: plain chroot, binds, `policy-rc.d`, cleanup on every exit | P0 | 2 | done, booted (build 3, 24.04) |
| ISO-05 | `60-manifest.sh`: manifests, `.size` files, component manifest | P0 | 2 | done, booted (build 3, 24.04) |
| ISO-06 | `65-live-layer.sh`: rebuild shadowed `gschemas.compiled` and dpkg status in the live layer (U6) | P0 | 2/4 | done, booted (build 3, 24.04) |
| ISO-07 | `80-squash.sh`: zstd, standard → merged symlink, drop language layers (U1) | P0 | 2 | done, booted (build 3, 24.04) |
| ISO-08 | `install-sources.yaml` rewrite: list (24.04) and version-2 dict (26.04), one source (SC10) | P0 | 2 | done; list form booted (24.04), dict form booted (build 5, 26.04.1) |
| ISO-09 | `90-iso.sh`: replay the source boot setup, `md5sum.txt`, `casper/SHA256SUMS`, drop `.gpg` | P0 | 2 | done, booted (build 3, 24.04) |
| ISO-10 | `70-boot.sh`: kernel parameters in `grub.cfg` and `loopback.cfg`, fallback entries | P0 | 2/5 | done, booted (build 3, 24.04) |
| ISO-11 | `95-verify.sh`: structure checks that need Linux tools | P0 | 2 | done (12 structure checks passed, build 3) |
| ISO-12 | Cancel and kill leave no mounts behind; leftover mounts detected on start | P0 | 2 | done (chroot-down on failure and cancel, mount check; fake-engine tests) |
| ISO-13 | Every stock Ubuntu Desktop release from 24.04 to 26.10, LTS and interim (D-027, `internal/release`); 24.04 tier 1, 26.04 tier 2, the other four tier 3 experimental | P1 | — | done; no new release built or booted |
| ISO-14 | End-of-life releases build from `old-releases.ubuntu.com` when the archive no longer serves the suite; sources restored in chroot-down | P1 | — | done; tested on a sample sources file only |

## Theme stack (THM)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| THM-01 | Pins data file (component, repo, tag/SHA, sha256, licence, Shell versions) | P0 | 4 | done |
| THM-02 | Pinned fetch (git init + fetch SHA; zips by sha256), cache keyed by SHA | P0 | 4 | done |
| THM-03 | WhiteSur GTK + Shell theme, system-wide, non-interactive, neutral Activities icon | P0 | 4 | done, booted (build 3, 24.04) |
| THM-04 | WhiteSur icons | P0 | 4 | done, booted (build 3, 24.04) |
| THM-05 | WhiteSur cursors | P0 | 4 | done, booted (build 3, 24.04) |
| THM-06 | User Themes from the Ubuntu package (SC4) | P0 | 4 | done, booted (build 3, 24.04) |
| THM-07 | Blur my Shell from the pinned upstream release | P0 | 4 | done, booted on 24.04 (disabled at first login without a GPU, LEG-03); on for 26.04 since D-024, not booted there |
| THM-08 | Ubuntu Dock tuning through `[…dash-to-dock:ubuntu]` (SC2) | P0 | 4 | done, booted (build 3, 24.04) |
| THM-09 | Vendor override with computed `enabled-extensions` (from `modes/ubuntu.json`) | P0 | 4 | done, booted (build 3, 24.04) |
| THM-10 | GTK4/libadwaita via `/etc/skel` (installer run as an unprivileged user) | P0 | 4 | done, booted (build 3, 24.04) |
| THM-11 | Build deps out of the image (purge, or build outside, P0-08) | P0 | 4 | done (built outside the image, C1-2) |
| THM-12 | Licences and manifest entries in the image | P0 | 4 | done |
| THM-13 | Version matching (Shell major vs `metadata.json` and WhiteSur Shell dirs, SC3) | P0 | 4 | done |
| THM-14 | Login-screen theming (opt-in on page 7): WhiteSur gresource registered as the `gdm-theme.gresource` alternative at priority 100 | P2 | theme addon | done, unverified (D-025) |
| THM-15 | Flatpak theme access (opt-in on page 7): installs Flatpak, first-login `flatpak override` with the WhiteSur theme | P2 | theme addon | done, unverified (D-025) |
| THM-16 | Theme preview assets for page 6 | P1 | 4 | done (CSS preview on page 6) |
| THM-17 | Licensed wallpaper and Activities icon without other vendors' marks | P0 | 4 | done (no vendor wallpaper; neutral Activities icon) |
| THM-18 | WhiteSur Shell theme on Shell 49/50 (26.04) | P1 | add-ons | done, unverified (pinned install.sh builds Shell 50; not booted, D-024) |
| THM-19 | Inter interface font, greyscale antialiasing, slight hinting (`fonts-inter`) | P1 | add-ons | done, unverified (override compiled strict against 46 and 50 schemas) |
| THM-20 | libadwaita `accent-color` matched to the WhiteSur accent (Shell 47+) | P1 | add-ons | done, unverified |
| THM-21 | Space-bar file preview (`gnome-sushi`) | P1 | add-ons | done, unverified |
| THM-22 | Magic lamp minimise effect (pinned extension; off at first login on weak machines) | P2 | add-ons | done, unverified |
| THM-23 | Logo Menu system menu in the top bar (pinned extension, neutral icon) | P2 | add-ons | done, unverified |
| THM-24 | Search Light launcher on Ctrl+Space (pinned extension, per-Shell commit) | P2 | add-ons | done, unverified |
| THM-25 | Rounded window corners (vendored build of pinned commits, on by default, off at first login on weak machines) | P2 | theme addon | done, unverified (D-025) |
| THM-26 | "Theme addon" wizard page 7: one checkbox per add-on, unavailable ones greyed with the reason, "Not offered" group | P1 | theme addon | done (wizard test) |
| THM-27 | Dock magnification (Dash2Dock Lite, opt-in; Ubuntu Dock listed in `disabled-extensions`) | P2 | theme addon | done, unverified (D-025) |
| THM-28 | Global menu bar (Orbit Global Menu, opt-in, Shell 48+) | P2 | theme addon | done, unverified (D-025) |
| THM-29 | The builder's own wallpaper, light and dark (original artwork, on by default) | P2 | theme addon | done, unverified (D-025) |
| THM-30 | WhiteSur Firefox theme, copied into each profile at login (opt-in) | P2 | theme addon | done, unverified (D-025) |
| THM-31 | Boot menu theme on the installed system (grub2-themes layout, own background, opt-in) | P2 | theme addon | done, unverified (D-025) |
| THM-32 | GNOME Shell 47 to 51 (Ubuntu 24.10 to 26.10): WhiteSur Shell theme on 51 with a warning, Logo Menu 51 pin, login-screen theme refused above Shell 50, three add-ons left out on 51 with the reason (D-027) | P2 | — | done, unverified (not booted) |

## System updates (UPD)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| UPD-01 | Automatic updates off by default (apt periodic, update notifier, snap refresh hold), wizard switch on page 5 "recommended for WhiteSur & Audio Workstations" | P1 | add-ons | done, unverified (unit tests and wizard test; not booted) |

## Audio workstation (AUD)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| AUD-01 | Real-time limits for `@audio` | P0 | 5 | done, booted (build 3, 24.04) |
| AUD-02 | Live and first installed user in `audio` (U7: debconf default + first-boot unit) | P0 | 5 | done, live session checked; installed system not run (U14) |
| AUD-03 | `threadirqs`, `preempt=full` in the boot menu and `/etc/default/grub.d/` | P0 | 5 | done, booted (build 3, 24.04) |
| AUD-04 | CPU governor `performance` | P1 | 5 | done; not run in a VM (no cpufreq) |
| AUD-05 | sysctl (`vm.swappiness`, inotify) with the zram interplay rule | P1 | 5 | done (swappiness; inotify not set, D-009) |
| AUD-06 | rtirq (`rtirq-init`) | P1 | 5 | done, unverified |
| AUD-07 | PipeWire JACK + low-latency quantum drop-in (per release) | P0 | 5 | done; quantum not observable in a VM (D-013) |
| AUD-08 | `mitigations=off` (separate, off, warned) | P2 | 5 | done (off by default, warned) |
| AUD-09 | Dropout sources (power saving items) | P1 | 5 | done (USB autosuspend off) |
| AUD-10 | rtcqs 0.6.7 from PyPI, pinned, with a launcher | P1 | 5 | done, booted (build 3, 24.04) |
| AUD-12 | `@audio - nice -19` in the real-time limits (S58) | P1 | audio tuning | done, unverified (unit tests; not booted) |
| AUD-13 | C-state limit `processor.max_cstate=1 intel_idle.max_cstate=1` (off by default, warned) (S58) | P2 | audio tuning | done, unverified (unit tests; not booted) |
| AUD-14 | `rt-tests` with a cyclictest latency-test launcher (S58) | P1 | audio tuning | done, unverified (unit tests; not booted) |
| AUD-15 | Kernel adjustments wizard page (page 8) with the kernel command line preview | P1 | audio tuning | done, wizard test |
| AUD-16 | `rcu_nocbs=all` with `preempt=full` (Ubuntu's lowlatency configuration, S42) | P1 | audio tuning | done, unverified (unit tests; not booted) |
| AUD-17 | `/dev/cpu_dma_latency` for the audio group (udev rule) | P1 | audio tuning | done, unverified (unit tests; not booted) |
| AUD-18 | HD-audio power saving off (`snd_hda_intel power_save=0`) | P1 | audio tuning | done, unverified (unit tests; not booted) |
| AUD-19 | `nosmt` (off by default, warned) | P2 | audio tuning | done, unverified (unit tests; not booted) |
| AUD-11 | Lowlatency kernel option (SC9 as corrected, after a booted-ISO check) | P2 | 5 | not offered on 24.04 (C1-3) |

## Legacy hardware (LEG)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| LEG-01 | BIOS and UEFI boot parity | P0 | 2/5 | done, booted (build 3, 24.04) |
| LEG-02 | Fallback boot entries kept, each tested | P0 | 5 | planned |
| LEG-03 | Adaptive effects at first login | P0 | 5 | done, booted (build 3, 24.04) |
| LEG-04 | zram swap | P1 | 5 | done; not started in a 6 GiB VM by design |
| LEG-05 | Compression and block-size benchmark | P1 | 5 | done (options); benchmark planned |
| LEG-06 | Lean build (with reverse-dependency check) | P1 | 5 | done, booted (build 4: minimal layer only, D-019) |
| LEG-07 | 32-bit UEFI (only if feasible and tested) | P2 | 5 | planned |
| LEG-08 | Measured hardware floor and warnings | P1 | 5 | done (floor recorded) |

## Wine, yabridge, iLok (WIN)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| WIN-01 | Wine check and Checkpoint 2 | P0 | 6 | done (C1-8, SC5 default) |
| WIN-02 | WineHQ apt repo, key fingerprint pinned, version held (`wine.version`) | P0 | 6 | done, not booted (D-014) |
| WIN-03 | winetricks, `.exe`/`.msi` associations, i386 multiarch on 24.04 | P1 | 6 | done, not booted |
| WIN-04 | yabridge 5.1.1 (24.04 only) | P1 | 6 | done, not booted |
| WIN-05 | iLok first-login flow (opt-in, experimental) | P2 | 6 | done, not booted (experimental) |
| WIN-06 | Source-build option for a requested version | P2 | 6 | planned (option only) |
| WIN-07 | WineHQ suites for oracular, plucky, questing and stonking; default is winehq-stable (10.0.0.0 on 24.10, 11.0.0.0 elsewhere); i386 on noble, oracular and plucky only (D-027) | P2 | — | done, not booted |
| WIN-08 | Windows apps by default: `.exe`/`.msi`/`.lnk` open with Wine, `./program.exe` through binfmt_misc, `.msix`/`.appx` install with `msix-install` (D-032) | P1 | — | done, unit-tested, not booted |

## Ubuntu package data (APT)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| APT-01 | `InRelease` fetch and signature check (pinned keyring) | P0 | 7 | done |
| APT-02 | `Packages.xz` fetch, hash check, deb822 parser | P0 | 7 | done |
| APT-03 | dpkg version comparison | P0 | 7 | done |
| APT-04 | Cache with conditional GET, refresh, stale marking | P0 | 7 | done |
| APT-05 | Search index (prefix, fuzzy; optional trigram) | P0 | 7 | done |
| APT-06 | Result model `stable official`, flags for `restricted`/`multiverse`, already-in-ISO mark | P0 | 7 | done (already-in-ISO mark planned) |

## GitHub apps (GH)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| GH-01 | Repository search with required headers and API-version fallback | P1 | 8 | done (fakes; live run open) |
| GH-02 | Rate-limit handling (`Retry-After`, `x-ratelimit-reset`) | P1 | 8 | done |
| GH-03 | Token in Credential Manager / Secret Service only | P0 | 8 | done |
| GH-04 | Pin selection to a commit SHA; zip at that SHA with sha256 | P0 | 8 | done |
| GH-05 | `/etc/skel/Desktop/` placement, manifest, localized-desktop fallback | P0 | 8 | done |
| GH-06 | Warnings: archived, no licence, over 200 MB | P1 | 8 | done |

## Compatibility checker (CMP)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| CMP-01 … CMP-13 | Checks 1–13 of section 11, each with severity, message, fix, one-click fix where possible | P0 | 9 | done (check 2 via `check --simulate`) |

## Wizard UI (UI)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| UI-01 | App shell (Wails v2) with the build-environment page | P0 | 10 | done |
| UI-02 … UI-11 | Pages 1–10 of section 5 | P0 | 10 | done (browser test against the fake engine) |
| UI-12 | Keyboard navigation and labelled controls | P0 | 10 | done |
| UI-13 | Copy diagnostics bundle | P1 | 10 | done |

## Build (BLD) and verification (VER)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| BLD-01 | Stage graph with checkpoints and input hashes | P0 | 11 | done |
| BLD-02 | Resume, cancel (chroot-down first), live logs | P0 | 11 | done |
| VER-01 | ISO SHA-256 and structure | P0 | 11 | done, booted (build 3, 24.04) |
| VER-02 | Headless QEMU boot under SeaBIOS and OVMF, accelerator recorded | P0 | 11 | done, booted (builds 3 to 5, incl. floor boots at 4096 MiB in build 4, TCG) |
| VER-03 | Installer and installed-system boot (U14; manual checklist if not automatable) | P0 | 11 | not run (manual checklist, U14) |
| VER-04 | Theme, audio, legacy and Wine checks with passed / failed / not run | P0 | 11 | done (theme, audio, legacy booted; Wine not run) |

## Errors (ERR) and packaging (PKG)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| ERR-01 | Error catalogue (code, message, fix, retry policy) | P0 | 12 | done |
| ERR-02 | Retries with backoff, jitter, cap; stale-cache fallback | P0 | 12 | done |
| ERR-03 | Dry-run mode end to end | P0 | 12 | done |
| ERR-04 | Diagnostics bundle with redaction | P0 | 12 | done |
| ERR-05 | Fault-injection harness | P1 | 12 | done (classification + fake engine) |
| PKG-01 | Windows portable exe (zip) and installer | P0 | 13 | done, not run (release workflow) |
| PKG-02 | Linux AppImage and `.deb` | P0 | 13 | done; .deb smoke-built, AppImage needs pinned tool (D-018) |
| PKG-03 | Checksums for every artifact; release workflow | P0 | 13 | done, not run |
| PKG-04 | Third-party notices from `go.mod` | P0 | 13 | planned |
| PKG-05 | README and user guide | P0 | 13 | done |
