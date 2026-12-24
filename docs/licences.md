# Licences

What we use, its licence, how we use it, and what that obliges us to do. Read 2026-12-13 unless noted.
Rows marked **retired** belonged to the Vib-based pipeline and are kept only so older docs still resolve.

## Tools the app runs (separate processes, not linked)

| Component | Licence | How we use it | Obligation |
|---|---|---|---|
| squashfs-tools (S28) | GPL-2.0 | `unsquashfs`, `mksquashfs`, run as processes in the build environment | None for our code. |
| xorriso (S27) | GPL-3.0 | Read the source ISO (`-osirrox`, reports) and write the new ISO | None for our code. |
| QEMU (S29), OVMF (S56), SeaBIOS | GPL-2.0; OVMF BSD-2-Clause-Patent; SeaBIOS LGPL-3.0 | Headless boot test | None for our code. |
| git (S21) | GPL-2.0 | Fetch pinned theme sources | None for our code. |
| gpgv, ubuntu-keyring | GPL-3.0; keyring GPL-2.0 | Check `SHA256SUMS.gpg` and archive `InRelease` | None for our code. |
| xz | 0BSD / public domain parts | Decompress `Packages.xz` | None. |
| Vib v1.1.0 (S3) | GPL-3.0 | **Retired** (Vib pipeline dropped) | — |
| Podman / Docker Engine / Docker Desktop | Apache-2.0 / proprietary | **Retired** (container runner dropped); S23 stays optional for a rootless sandbox (U3) | — |

## Libraries linked into the app

| Component | Licence | Obligation |
|---|---|---|
| Go standard library (Go 1.27.5) | BSD-3-Clause | Keep the notice in third-party notices. |
| Wails v2.17.2 (S25) | MIT | Keep the notice. |
| gopkg.in/yaml.v3 | MIT and Apache-2.0 | Keep the notices. |
| github.com/ulikunitz/xz | BSD-3-Clause | Keep the notice. |
| golang.org/x/crypto | BSD-3-Clause | Keep the notice. |
| zalando/go-keyring (S26) | MIT | Keep the notice. |

The final list is generated from `go.mod` at release time (PKG feature), so this table is the plan, not the release record.

## Components put into every generated image

| Component | Licence | How it gets in | Obligation |
|---|---|---|---|
| Ubuntu Desktop 24.04 to 26.10 (S38, S41) | Each package's own licence (mostly GPL family); Ubuntu trademarks under the IP policy | The stock ISO we remaster | Keep every `/usr/share/doc/*/copyright` file (never strip). Show the Ubuntu IP-policy notice before a build meant for redistribution (rule 10, U13 open). The rebuilt ISO is no longer Canonical-signed (SC10). |
| WhiteSur GTK theme (S16) | MIT | Built in the chroot from git at a pinned commit | Ship `COPYING` in `/usr/share/doc/whitesur-gtk-theme/` (done in the spike). |
| WhiteSur icon theme (S43) | **GPL-3.0** | Installed from git at a pinned commit | Ship `COPYING`; GPL-3.0 needs the corresponding source available to recipients: the pinned public commit plus a written offer in the image manifest, or ship the source tree in `/usr/share/doc`. Decide in Phase 4. |
| WhiteSur cursors (S44) | **GPL-3.0** | Installed from git at a pinned commit | As for the icon theme. |
| User Themes extension (S18) | GPL-2.0-or-later | Ubuntu package (`gnome-shell-extensions` on 24.04, `gnome-shell-extension-user-theme` on 26.04, SC4) | The package ships its copyright file; the manifest records the version. |
| Blur my Shell (S17) | GPL-3.0-or-later | Upstream release zip at a pinned tag and sha256 (not packaged by Ubuntu, SC4) | Ship its licence and make the source available (the release zip is its JavaScript source; record the tag and sha256 in the manifest). |
| Liquid Glass (glass effect, opt-in, D-045) | MIT; bundled clock fonts OFL-1.1 | Installed from git at a pinned commit | Ship `LICENSE` in `/usr/share/doc/<os-id>-ext-liquid-glass/`; the font licences ship beside the fonts in the extension folder. |
| rtcqs (S49, now on Codeberg) | MIT | PyPI sdist 0.6.7, pinned by sha256 (P0-06) | Ship `LICENSE`. |
| WineHQ Wine packages (S52) | LGPL-2.1-or-later | WineHQ apt repository, version held (SC5) | The packages carry their copyright files. |
| Ubuntu `wine` (fallback) | LGPL-2.1-or-later | Ubuntu archive | As above. |
| yabridge 5.1.1 (S54) | GPL-3.0 | Release tarball, sha256 `d11f0307…` (U11) | Ship the licence; source at the pinned tag. 24.04 only (SC6). |
| Wine 9.4, for iLok only | LGPL-2.1-or-later | Built from the `wine-9.4` tag of gitlab.winehq.org/wine/wine, commit `1719aef8…` | Ship the licence; the image's `/usr/share/doc/<os>-wine-9.4/README` names the source commit. 24.04 to 25.04 only. |
| Impossible SDK's function list (`abi/tiers.json`, commit `3ab4f3cf`) | MIT | `engine/win32/api-tiers.json`, reduced to DLL and function names | Ship the licence: `/usr/share/doc/win32-subsystem/copyright` (D-043). |
| WineASIO (commit `b5e66810`, D-047) | LGPL-2.1-or-later | Compiled during the build from its pinned source | Ships `COPYING.LIB` as `/usr/share/doc/wineasio/copyright`; the manifest names the source commit. |
| DAW mode, Latency Checker, plug-in installer (`engine/tuning`, `engine/windows`) | This project's owner | Taken from Nix-DAW-OS and adapted | None: same owner. |
| DAW-OS and DAW-OS Glass icon packs | This project's owner | Zips from the Nix-DAW-OS repository, pinned by commit and SHA-256 | None: same owner. |
| 26 terminal colour schemes (tinted-theming/schemes) | MIT | `internal/theme/schemes.json`; the image gets the 16 colours of the chosen one | Keep the notice in the source. |
| Fonts and pointers of page 6 | Each package's own (OFL-1.1, GPL, Apache-2.0 and others) | Ubuntu packages | The packages carry their copyright files. |
| The user's own Windows installers, icon zip, pictures and logo | Whatever their makers say | Copied from the user's disk | Do not share an ISO with them unless the makers allow it (`CMP-WINDOWS-REDIST`). |
| Windows parts (Visual C++, Microsoft fonts and others) | Microsoft's and others' | Not on the ISO: downloaded by winetricks at the first sign-in | None for the ISO. |
| iLok License Manager (S55) | Proprietary (PACE) | Not bundled; fetched or supplied at first login with consent (section 10) | Do not redistribute the installer unless its licence allows it. **Open** (Phase 6). |
| Penguins' Eggs (S31) | MIT or GPL-2.0, recipient's choice (`LICENSE`, read 2026-12-13) | Opt-in, pinned release (SC8) | Ship the licence. No longer a blocker. |
| Wallpaper and the two Ubuntu-DAW backgrounds | Original artwork of this project | `engine/vendor` | "Ubuntu" in a background name: read Ubuntu's IP policy before redistributing (U13). |
| Activities icon | Part of the WhiteSur theme (`simple` or `gnome` only) | WhiteSur pin | As WhiteSur. |
| Default icon pack, zagnut531/macOS-27-Icons | **None stated**; the artwork is another vendor's | Pinned commit or the user's own folder; not stored here | Do not publish or sell an image that holds it (D-028). Pick WhiteSur or Yaru for an image to share. |
| Vanilla OS base image | GPL-3.0 | **Retired** | — |

## Reference only (no code copied)

| Project | Licence | Use |
|---|---|---|
| Cubic (S33, S37) | GPL-3.0 | Behaviour and UX reference for the wizard and the remaster steps. No code or screenshots copied (rule 9). |
| Impossible OS | GPL-3.0-only | Architecture reference for the Win32 subsystem (D-043). No code copied. |
| Penguins' Eggs (S31) | MIT or GPL-2.0 | Behaviour reference. |
| Subiquity, casper (S40) | AGPL-3.0 / GPL | Read to understand the installer and the live boot (U1, U4, U6, U7). No code copied. |
| Dash to Dock (S45) | GPL-2.0-or-later | Settings-key reference only; not installed (SC2). |

## The project's own licence

Not chosen yet. Nothing GPL is linked or copied into the app, so any licence the owner picks is possible.

## Unresolved items

- GPL-3.0 source availability for the WhiteSur icon and cursor themes and Blur my Shell: decide the mechanism in Phase 4 (not a blocker: the sources are public at pinned commits).
- iLok installer redistribution: Phase 6.
- Ubuntu IP-policy notice text (U13): Phase 10.
