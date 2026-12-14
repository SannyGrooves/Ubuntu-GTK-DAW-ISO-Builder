# Licences

What we use, its licence, how we use it, and what that obliges us to do. Read 2026-12-13 unless noted.

## Tools the app runs (separate processes, not linked)

| Component | Licence | How we use it | Obligation |
|---|---|---|---|
| Vib v1.1.0 (S3) | GPL-3.0 | Run the `vib` binary inside the build environment | None for our code, because we do not link or copy it (D-002). If we ever redistribute the binary, ship its source offer and licence. |
| Podman / Docker Engine | Apache-2.0 | Container engine, run as a process | None. |
| Docker Desktop | Proprietary subscription terms | Windows fallback only | Show the licence note before using it (prompt section 2). |
| squashfs-tools (S28) | GPL-2.0 | `mksquashfs`, run as a process | None for our code. |
| xorriso (S27) | GPL-3.0 | Run as a process | None for our code. |
| QEMU (S29) | GPL-2.0 | Headless boot test, run as a process | None for our code. |
| git | GPL-2.0 | Fetch sources, run as a process | None for our code. |

## Libraries linked into the app

| Component | Licence | Obligation |
|---|---|---|
| Go standard library | BSD-3-Clause | Keep the notice in third-party notices. |
| Wails v2.17.2 (S25) | MIT | Keep the notice. |
| gopkg.in/yaml.v3 | MIT and Apache-2.0 | Keep the notices. |
| github.com/ulikunitz/xz | BSD-3-Clause | Keep the notice. |
| golang.org/x/crypto (OpenPGP is not used; see DEB-02) | BSD-3-Clause | Keep the notice. |
| zalando/go-keyring (S26) | MIT | Keep the notice. |

The final list is generated from `go.mod` at release time (PKG-04), so this table is the plan, not the release record.

## Components put into every generated image

| Component | Licence | How it gets in | Obligation |
|---|---|---|---|
| WhiteSur GTK theme (S16) | MIT | Built from git at a pinned commit | Ship its `COPYING`/licence file in `/usr/share/doc/whitesur-gtk-theme/` (THM-08). |
| User Themes extension (S18) | GPL-2.0-or-later | Debian package from the base repo | The Debian package already ships its copyright file; the image manifest records the source. |
| Blur my Shell (S17) | GPL-3.0-or-later | Debian package from the base repo | As above. |
| Penguins' Eggs / penguins-gui (S31) | `LICENSE` file present; GitHub shows no SPDX id | `.deb` from upstream releases at a pinned version | **Open:** read the licence text before Phase 8 ships it. Until then the Eggs toggle defaults on but the build marks the licence check "not run". |
| Wine (S32) | LGPL-2.1-or-later | Debian package (default) or source build (advanced) | Debian package carries its copyright file. |
| Vanilla OS base image (S6) | GPL-3.0 (image repos) plus each Debian package's own licence | Base image | Redistributing an ISO means redistributing Debian packages: keep the base image's `/usr/share/doc/*/copyright` files (never strip them). |

## Reference only (no code copied)

| Project | Licence | Use |
|---|---|---|
| Cubic (S33) | GPL | UX reference for the wizard flow. No code copied (rule 8). |
| Penguins' Eggs (S31) | see above | Behaviour reference for remastering. No code copied (rule 8). |

## The project's own licence

Not chosen yet (D-002). Because nothing GPL is linked or copied, any licence the owner picks is possible.

## Unresolved blockers

- Penguins' Eggs licence text (above). Not a blocker for Phases 1–7; it is checked again in Phase 8.
