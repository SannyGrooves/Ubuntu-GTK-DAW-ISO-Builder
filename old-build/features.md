# Features

Every feature has an ID, a priority (P0 must ship, P1 should ship, P2 nice to have), the phase that builds it, and a status:
`planned`, `in progress`, `done` (code + tests), `done, unverified` (code + unit tests, but the Linux/WSL2 run has not happened), `blocked`.

Last updated: 2026-12-13, end of Phase 1.

## Foundations (FND)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| FND-01 | Repository layout, Go module `isobuilder`, LF everywhere (`.gitattributes`) | P0 | 1 | done |
| FND-02 | Structured JSON logging with secret redaction (`internal/logging`) | P0 | 1 | done |
| FND-03 | `isobuilder-cli` with stable exit codes (`docs/exit-codes.md`) | P0 | 1 | done (version, exit-codes, preflight) |
| FND-04 | CI on the two supported hosts only (windows-latest, ubuntu-latest) | P0 | 1 | done, not run (no remote yet) |
| FND-05 | Host-scope check (`scripts/ci/hostscope`) | P0 | 1 | done |
| FND-06 | Line-ending, BOM and file-name check (`scripts/ci/hygiene`) | P0 | 1 | done |

## Host adapters (HOST)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| HOST-01 | `HostAdapter` interface | P0 | 1 | done |
| HOST-02 | WindowsWSL2 adapter (wsl.exe, distro list, UTF-16 output, work dir on ext4) | P0 | 1 | done, unverified (WSL blocked, E-001) |
| HOST-03 | LinuxNative adapter | P0 | 1 | done, unverified on Linux |
| HOST-04 | Path conversion Windows ↔ WSL | P0 | 1 | done |
| HOST-05 | Preflight (reachability, engine, Vib, tools, disk, RAM, CPU, KVM, DNS) | P0 | 1 | done |
| HOST-06 | Runner: streamed, redacted step logs; Podman preferred, Docker fallback | P0 | 1 | done |
| HOST-07 | Windows-hostile names, case collisions, long paths (`internal/validate`) | P0 | 1 | done |
| HOST-08 | Guidance when WSL2 is missing or a distro is WSL1 (never installs silently) | P0 | 1 | done |

## Recipe engine (REC)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| REC-01 | Project model (`project.json`, schema version, migration) | P0 | 2 | planned |
| REC-02 | Vib 1.1 recipe model mirrored from the docs (no GPL linking) | P0 | 2 | planned |
| REC-03 | Deterministic generator (stable key order, golden tests) | P0 | 2 | planned |
| REC-04 | Recipe validator (unique module names, pinned sources, `vib test`) | P0 | 2 | planned |
| REC-05 | Atomic writer behind the confirmation gate (temp, rename, `.bak`) | P0 | 2 | planned |
| REC-06 | Image naming like custom-image (`image-info`, abroot.json) | P0 | 2 | planned |
| REC-07 | Locked Debian stable sources + APT pin priority 100 | P0 | 2 | planned |

## Vib integration (VIB)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| VIB-01 | Vib binary install/verify (pinned release, sha256) | P0 | 2 | planned |
| VIB-02 | `vib test` and `vib build` wrappers | P0 | 2 | planned |
| VIB-03 | Vib error parsing into user-facing messages | P1 | 2 | planned |

## Theme stack (THM)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| THM-01 | Pins file (WhiteSur tag + commit) | P0 | 3 | planned |
| THM-02 | WhiteSur option model (allowed values only) | P0 | 3 | planned |
| THM-03 | WhiteSur module (pinned git source, build deps purged) | P0 | 3 | planned (spike draft in `spikes/recipe`) |
| THM-04 | User Themes extension (Debian package) | P0 | 3 | planned |
| THM-05 | Blur my Shell extension (Debian package) | P0 | 3 | planned |
| THM-06 | GSettings vendor override (`theme-defaults.py`) | P0 | 3 | in progress (helper written, unit-run) |
| THM-07 | GTK4 files in `/etc/skel` | P0 | 3 | planned |
| THM-08 | Theme licences + manifest in the image | P0 | 3 | planned |
| THM-09 | Login-screen theme (opt-in) | P2 | 3 | planned |
| THM-10 | Flatpak theme (opt-in) | P2 | 3 | planned |
| THM-11 | Theme previews in the wizard | P1 | 3 | planned |

## Debian data (DEB)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| DEB-01 | Signed InRelease download and verification | P0 | 4 | planned |
| DEB-02 | Packages index parsing (xz/gz) | P0 | 4 | planned |
| DEB-03 | Local cache with expiry and offline use | P0 | 4 | planned |
| DEB-04 | Package search | P0 | 4 | planned |
| DEB-05 | Dependency preview | P1 | 4 | planned |
| DEB-06 | Base-image package list (sid snapshot) | P0 | 4 | planned |
| DEB-07 | Suite labels (`stable official`) | P0 | 4 | planned |
| DEB-08 | Architecture filter (amd64, optional i386 for Wine) | P1 | 4 | planned |

## GitHub apps (GH)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| GH-01 | Repository search | P1 | 5 | planned |
| GH-02 | Release/commit picker; pin to SHA | P0 | 5 | planned |
| GH-03 | Zip download, sha256 recorded | P0 | 5 | planned |
| GH-04 | Token in Credential Manager / Secret Service only | P0 | 5 | planned |
| GH-05 | Rate-limit handling | P1 | 5 | planned |
| GH-06 | `/etc/skel/Desktop/` placement + manifest | P0 | 5 | planned |
| GH-07 | Fallback autostart copy from `/usr/share/<os-id>/desktop-bundles/` | P1 | 5 | planned |
| GH-08 | 200 MB size cap | P0 | 5 | planned |

## Compatibility checker (CMP)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| CMP-01 | Package exists in the chosen suites | P0 | 6 | planned |
| CMP-02 | Conflicts and breaks | P0 | 6 | planned |
| CMP-03 | sid base vs trixie sources warning (always on) | P0 | 6 | planned |
| CMP-04 | GNOME Shell version vs extension `shell-version` | P0 | 6 | planned |
| CMP-05 | Theme stack present (WhiteSur cannot be removed) | P0 | 6 | planned |
| CMP-06 | Image size estimate | P1 | 6 | planned |
| CMP-07 | Kernel choice (stock only) | P1 | 6 | planned |
| CMP-08 | Report with error/warn/info and fix hints | P0 | 6 | planned |

## Wizard UI (UI)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| UI-01 | App shell + step list (Wails v2) | P0 | 1/7 | in progress (shell + environment page) |
| UI-02 … UI-09 | Pages 1–8 of the wizard (identity, base, packages, theme, apps, GitHub, review, confirm) | P0 | 7 | planned |
| UI-10 | Keyboard navigation and screen-reader labels | P0 | 7 | planned |
| UI-11 | Settings (distro choice, cache, token) | P1 | 7 | planned |

## Build pipeline (BLD) and ISO (ISO)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| BLD-01 | Stage graph with checkpoints | P0 | 8 | planned |
| BLD-02 | Resume from checkpoint | P1 | 8 | planned |
| BLD-03 | Cancel (stops the container, cleans temp) | P0 | 8 | planned |
| BLD-04 | Live log view | P0 | 8 | planned |
| BLD-05 | Penguins' Eggs option | P2 | 8 | planned (licence open) |
| BLD-06 | Wine option | P2 | 8 | planned |
| ISO-01 | `live` stage (dracut dmsquash-live, UKI) | P0 | 8 | planned (spike draft) |
| ISO-02 | Rootfs export | P0 | 8 | planned (spike draft) |
| ISO-03 | squashfs via `sqfstar` | P0 | 8 | planned (spike draft) |
| ISO-04 | EFI system image (mtools) | P0 | 8 | planned (spike draft) |
| ISO-05 | xorriso UEFI hybrid ISO | P0 | 8 | planned (spike draft) |

## Verification (VER), errors (ERR), packaging (PKG)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| VER-01 | sha256 + manifest of the ISO | P0 | 8 | planned |
| VER-02 | Headless QEMU boot test | P0 | 8 | planned (spike draft) |
| VER-03 | Theme check inside the image | P0 | 8 | planned (spike draft) |
| VER-04 | Honest result states (pass/fail/skipped) | P0 | 8 | planned |
| ERR-01 … ERR-06 | Error catalogue, diagnostics bundle (token-free), retries, disk-full handling, WSL restarts, crash log | P0/P1 | 9 | planned |
| PKG-01 … PKG-06 | Windows installer, Linux packages, signing, update check, user guide, release notes | P0/P1 | 10 | planned |
