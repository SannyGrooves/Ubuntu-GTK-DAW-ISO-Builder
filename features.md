# Features

Every feature has an ID (prefixes from `optimized-prompt.md` section 3), a priority (P0 must ship, P1 should ship,
P2 nice to have), the phase that builds it (section 14) and a status:
`planned`, `in progress`, `spike` (proven by the Phase 0 spike, no product code yet), `done` (code + tests),
`done, unverified` (code + unit tests, no booted-ISO or WSL2 evidence yet), `retired`, `blocked`.

The earlier Vib-based list is in `old-build/features.md`. Its FND and HOST rows carry over; REC, VIB and DEB are retired
(replaced by PLN, ISO and APT). Last updated: 2026-12-13, end of Phase 0 (Checkpoint 1).

## Foundations (FND)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| FND-01 | Repository layout, Go module `isobuilder`, LF everywhere (`.gitattributes`) | P0 | 1 | done (carried over) |
| FND-02 | Structured JSON logging with secret redaction (`internal/logging`) | P0 | 1 | done (carried over) |
| FND-03 | `isobuilder-cli` with stable exit codes (`docs/exit-codes.md`) | P0 | 1 | done: `version`, `exit-codes`, `preflight` |
| FND-04 | CI on `windows-latest` and `ubuntu-latest` only | P0 | 1 | done, not run (workflow present, no CI run yet) |
| FND-05 | Host-scope check (`scripts/ci/hostscope`) | P0 | 1 | done (skips `old-build/`, `upstream/`, `isos/`, `work/`) |
| FND-06 | Line-ending, BOM and file-name check (`scripts/ci/hygiene`) | P0 | 1 | done |
| FND-07 | `Build-Iso.ps1` thin Windows wrapper over the CLI | P1 | 1 | planned |
| FND-08 | Engine harness: start an engine script with one JSON input, parse `STAGE\|STATUS\|message`, chroot-down on exit (`internal/build`) | P0 | 1 | spike (format used by `spikes/`) |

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

## Build plan, recipe and project (PLN)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| PLN-01 | Versioned project file and resume (`internal/project`) | P0 | 3 | planned |
| PLN-02 | Typed `build-recipe.yml` model (own schema) | P0 | 3 | planned |
| PLN-03 | Deterministic generator (stable step ids, LF, locked sources verbatim) | P0 | 3 | planned |
| PLN-04 | Validator (id charset, version, label length, hostile names, locked sources) | P0 | 3 | planned |
| PLN-05 | Atomic writer behind the confirmation token (temp, rename, `.bak`; CLI `--confirm`) | P0 | 3 | planned |
| PLN-06 | Overlay-file preview for the gate page | P0 | 3 | planned |
| PLN-07 | Golden recipes (`testdata/golden/`) | P0 | 3 | planned |

## Remaster engine (ISO)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| ISO-01 | Source ISO check: size, SHA-256 vs `SHA256SUMS`, `gpgv` signature (`internal/isoinfo`) | P0 | 2 | spike (`05-verify-iso.sh`, P0-01) |
| ISO-02 | `00-analyze.sh`: xorriso reports, release, suite, layers, Shell version → `analysis.json` | P0 | 2 | spike (`10-analyze-extract.sh`, `analyze.py`) |
| ISO-03 | `10-extract.sh`: extract without loop mounts; merge layers with whiteout handling | P0 | 2 | spike (`merge_layer.py`, P0-03) |
| ISO-04 | `20-chroot-up.sh` / `59-chroot-down.sh`: plain chroot, binds, `policy-rc.d`, cleanup on every exit | P0 | 2 | spike (`20-customize.sh`) |
| ISO-05 | `60-manifest.sh`: manifests, `.size` files, component manifest | P0 | 2 | spike (partial) |
| ISO-06 | `65-live-layer.sh`: rebuild shadowed `gschemas.compiled` and dpkg status in the live layer (U6) | P0 | 2/4 | spike (`live_layer.py`) |
| ISO-07 | `80-squash.sh`: zstd, standard → merged symlink, drop language layers (U1) | P0 | 2 | spike |
| ISO-08 | `install-sources.yaml` rewrite: list (24.04) and version-2 dict (26.04), one source (SC10) | P0 | 2 | spike for the list form; dict form planned |
| ISO-09 | `90-iso.sh`: replay the source boot setup, `md5sum.txt`, `casper/SHA256SUMS`, drop `.gpg` | P0 | 2 | spike (U2 confirmed) |
| ISO-10 | `70-boot.sh`: kernel parameters in `grub.cfg` and `loopback.cfg`, fallback entries | P0 | 2/5 | spike (test console only) |
| ISO-11 | `95-verify.sh`: structure checks that need Linux tools | P0 | 2 | planned |
| ISO-12 | Cancel and kill leave no mounts behind; leftover mounts detected on start | P0 | 2 | planned |

## Theme stack (THM)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| THM-01 | Pins data file (component, repo, tag/SHA, sha256, licence, Shell versions) | P0 | 4 | spike (`spikes/pins.env`) |
| THM-02 | Pinned fetch (git init + fetch SHA; zips by sha256), cache keyed by SHA | P0 | 4 | spike (`15-fetch-pinned.sh`) |
| THM-03 | WhiteSur GTK + Shell theme, system-wide, non-interactive, neutral Activities icon | P0 | 4 | spike (U10) |
| THM-04 | WhiteSur icons | P0 | 4 | spike |
| THM-05 | WhiteSur cursors | P0 | 4 | spike |
| THM-06 | User Themes from the Ubuntu package (SC4) | P0 | 4 | spike |
| THM-07 | Blur my Shell from the pinned upstream release; disabled on 26.04 until verified | P0 | 4 | spike (24.04) |
| THM-08 | Ubuntu Dock tuning through `[…dash-to-dock:ubuntu]` (SC2) | P0 | 4 | spike |
| THM-09 | Vendor override with computed `enabled-extensions` (from `modes/ubuntu.json`) | P0 | 4 | spike |
| THM-10 | GTK4/libadwaita via `/etc/skel` (installer run as an unprivileged user) | P0 | 4 | spike |
| THM-11 | Build deps out of the image (purge, or build outside, P0-08) | P0 | 4 | spike (purge) |
| THM-12 | Licences and manifest entries in the image | P0 | 4 | spike (licence files) |
| THM-13 | Version matching (Shell major vs `metadata.json` and WhiteSur Shell dirs, SC3) | P0 | 4 | planned |
| THM-14 | Login-screen theming (opt-in, off until verified) | P2 | 4 | planned |
| THM-15 | Flatpak theme access (opt-in) | P2 | 4 | planned |
| THM-16 | Theme preview assets for page 6 | P1 | 4 | planned |
| THM-17 | Licensed wallpaper and Activities icon without other vendors' marks | P0 | 4 | planned |

## Audio workstation (AUD)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| AUD-01 | Real-time limits for `@audio` | P0 | 5 | planned |
| AUD-02 | Live and first installed user in `audio` (U7: debconf default + first-boot unit) | P0 | 5 | planned |
| AUD-03 | `threadirqs`, `preempt=full` in the boot menu and `/etc/default/grub.d/` | P0 | 5 | planned (grub.d confirmed, U4) |
| AUD-04 | CPU governor `performance` | P1 | 5 | planned |
| AUD-05 | sysctl (`vm.swappiness`, inotify) with the zram interplay rule | P1 | 5 | planned |
| AUD-06 | rtirq (`rtirq-init`) | P1 | 5 | planned |
| AUD-07 | PipeWire JACK + low-latency quantum drop-in (per release) | P0 | 5 | planned |
| AUD-08 | `mitigations=off` (separate, off, warned) | P2 | 5 | planned |
| AUD-09 | Dropout sources (power saving items) | P1 | 5 | planned |
| AUD-10 | rtcqs 0.6.7 from PyPI, pinned, with a launcher | P1 | 5 | planned |
| AUD-11 | Lowlatency kernel option (SC9 as corrected, after a booted-ISO check) | P2 | 5 | planned |

## Legacy hardware (LEG)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| LEG-01 | BIOS and UEFI boot parity | P0 | 2/5 | spike (structure confirmed; boot results in the test report) |
| LEG-02 | Fallback boot entries kept, each tested | P0 | 5 | planned |
| LEG-03 | Adaptive effects at first login | P0 | 5 | planned |
| LEG-04 | zram swap | P1 | 5 | planned |
| LEG-05 | Compression and block-size benchmark | P1 | 5 | planned |
| LEG-06 | Lean build (with reverse-dependency check) | P1 | 5 | planned |
| LEG-07 | 32-bit UEFI (only if feasible and tested) | P2 | 5 | planned |
| LEG-08 | Measured hardware floor and warnings | P1 | 5 | planned |

## Wine, yabridge, iLok (WIN)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| WIN-01 | Wine check and Checkpoint 2 | P0 | 6 | planned (evidence partly re-checked, U11) |
| WIN-02 | WineHQ apt repo, key fingerprint pinned, version held (`wine.version`) | P0 | 6 | planned |
| WIN-03 | winetricks, `.exe`/`.msi` associations, i386 multiarch on 24.04 | P1 | 6 | planned |
| WIN-04 | yabridge 5.1.1 (24.04 only) | P1 | 6 | planned |
| WIN-05 | iLok first-login flow (opt-in, experimental) | P2 | 6 | planned |
| WIN-06 | Source-build option for a requested version | P2 | 6 | planned |

## Ubuntu package data (APT)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| APT-01 | `InRelease` fetch and signature check (pinned keyring) | P0 | 7 | planned |
| APT-02 | `Packages.xz` fetch, hash check, deb822 parser | P0 | 7 | planned |
| APT-03 | dpkg version comparison | P0 | 7 | planned |
| APT-04 | Cache with conditional GET, refresh, stale marking | P0 | 7 | planned |
| APT-05 | Search index (prefix, fuzzy; optional trigram) | P0 | 7 | planned |
| APT-06 | Result model `stable official`, flags for `restricted`/`multiverse`, already-in-ISO mark | P0 | 7 | planned |

## GitHub apps (GH)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| GH-01 | Repository search with required headers and API-version fallback | P1 | 8 | planned |
| GH-02 | Rate-limit handling (`Retry-After`, `x-ratelimit-reset`) | P1 | 8 | planned |
| GH-03 | Token in Credential Manager / Secret Service only | P0 | 8 | planned |
| GH-04 | Pin selection to a commit SHA; zip at that SHA with sha256 | P0 | 8 | planned |
| GH-05 | `/etc/skel/Desktop/` placement, manifest, localized-desktop fallback | P0 | 8 | planned |
| GH-06 | Warnings: archived, no licence, over 200 MB | P1 | 8 | planned |

## Compatibility checker (CMP)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| CMP-01 … CMP-13 | Checks 1–13 of section 11, each with severity, message, fix, one-click fix where possible | P0 | 9 | planned |

## Wizard UI (UI)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| UI-01 | App shell (Wails v2) with the build-environment page | P0 | 10 | done, carried over (pages 1–10 planned) |
| UI-02 … UI-11 | Pages 1–10 of section 5 | P0 | 10 | planned |
| UI-12 | Keyboard navigation and labelled controls | P0 | 10 | planned |
| UI-13 | Copy diagnostics bundle | P1 | 10 | planned |

## Build (BLD) and verification (VER)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| BLD-01 | Stage graph with checkpoints and input hashes | P0 | 11 | planned |
| BLD-02 | Resume, cancel (chroot-down first), live logs | P0 | 11 | planned |
| VER-01 | ISO SHA-256 and structure | P0 | 11 | planned |
| VER-02 | Headless QEMU boot under SeaBIOS and OVMF, accelerator recorded | P0 | 11 | spike (`30-boot-test.sh`) |
| VER-03 | Installer and installed-system boot (U14; manual checklist if not automatable) | P0 | 11 | planned |
| VER-04 | Theme, audio, legacy and Wine checks with passed / failed / not run | P0 | 11 | spike for theme (`40-theme-check.sh`) |

## Errors (ERR) and packaging (PKG)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| ERR-01 | Error catalogue (code, message, fix, retry policy) | P0 | 12 | planned |
| ERR-02 | Retries with backoff, jitter, cap; stale-cache fallback | P0 | 12 | planned |
| ERR-03 | Dry-run mode end to end | P0 | 12 | planned |
| ERR-04 | Diagnostics bundle with redaction | P0 | 12 | planned |
| ERR-05 | Fault-injection harness | P1 | 12 | planned |
| PKG-01 | Windows portable exe (zip) and installer | P0 | 13 | planned |
| PKG-02 | Linux AppImage and `.deb` | P0 | 13 | planned |
| PKG-03 | Checksums for every artifact; release workflow | P0 | 13 | planned |
| PKG-04 | Third-party notices from `go.mod` | P0 | 13 | planned |
| PKG-05 | README and user guide | P0 | 13 | planned |
