# WhiteSur add-ons: gap report

Read 2026-12-14 against `main` at `8bf31da`. Research only: nothing here is implemented. Every item still has to pass
the project's rules before it ships: pinned source (rule 4), no other vendor's marks (rule 10), and a booted-ISO check
before it is on by default (section 7).

Targets: Ubuntu 24.04 (GNOME Shell 46) and 26.04 (GNOME Shell 50).

Effort: **S** = a pin plus override keys, about half a day including a booted check. **M** = new engine step or
first-login hook, one to two days. **L** = touches system resources or the boot chain, several days and its own test plan.

## 1. Optimized prompt used

> Analyse `main` of the ISO builder and find what is missing, beyond the WhiteSur GTK, icon and cursor themes it
> already ships, to give the built OS the most complete WhiteSur-style look and feel.
>
> 1. First search online for add-ons that work with WhiteSur: wallpapers, Firefox theme, login (GDM) theme, GRUB and
>    Plymouth boot themes, GNOME Shell extensions (dock, blur, top-bar menu, Spotlight-style search, window
>    animations, rounded corners, global menu), fonts and font rendering, libadwaita/accent colour, Flatpak/Snap
>    theming, sound theme and utilities such as a space-bar file preview.
> 2. For each, record the source, licence, and whether a current release supports GNOME Shell 46 (Ubuntu 24.04) and
>    50 (Ubuntu 26.04).
> 3. Compare with what the builder installs and configures today (`internal/theme`, `engine/30-theme.sh`, `features.md`).
> 4. Report each missing item with: what it adds, compatibility, conflicts with project rules (pinned sources, no other
>    vendor's artwork or names, Ubuntu Dock kept, adaptive effects on weak GPUs), a recommendation (add / opt-in / skip) and an
>    effort estimate. Do not implement anything and do not change builder code.

## 1b. Implementation status (2026-12-14, D-024)

Second prompt, as optimized and carried out:

> Implement the report's recommended add-ons in the builder (items 1–10; item 8, rounded corners, only if it can be
> pinned without a build step), each a page 6 option that is on by default and pinned per rule 4. Add a page 5
> checkbox "Disable automatic Ubuntu updates", on by default, with the note "recommended for WhiteSur & Audio
> Workstations", that stops unattended apt upgrades, the update notifier and automatic snap refreshes without blocking
> manual updates. Update tests, golden recipes, `features.md` and `docs/decisions.md`.

| # | Item | Status |
|---|---|---|
| 1 | Shell theme on 26.04 | done: pinned `install.sh` builds Shell 50; 49 and 50 added (THM-18) |
| 2 | Blur my Shell on 26.04 | done: release gate removed (THM-07) |
| 3–4 | Inter + font rendering | done, option "Inter interface font and smooth text" (THM-19) |
| 5 | accent-color | done, automatic on Shell 47+ (THM-20) |
| 6 | GNOME Sushi | done, option "Space bar file preview" (THM-21) |
| 7 | Magic lamp | done, pinned commit, option (THM-22) |
| 8 | Rounded corners | done: vendored build of pinned commits, on by default (THM-25, D-025) |
| 9 | Logo Menu | done, pinned v24.6 for Shell 46–50, option (THM-23) |
| 10 | Search launcher | done with Search Light (GPL-3.0), per-Shell commits, Ctrl+Space, option (THM-24) |
| — | Automatic updates off | done, page 5 switch (UPD-01) |
| 11 | Login screen | done, opt-in on the Theme addon page (THM-14, D-025) |
| 12 | Wallpaper | the builder's own original wallpaper, on by default; WhiteSur's are not offered (THM-29) |
| 13 | Firefox theme | done, opt-in (THM-30) |
| 14 | Flatpak apps | done, opt-in (THM-15) |
| 15 | GRUB theme | done, opt-in, installed system only (THM-31) |
| 16 | Boot splash | not offered: no freely licensed theme |
| 17 | Dock magnification | done, opt-in, replaces Ubuntu Dock (THM-27) |
| 18 | Global menu bar | done, opt-in, Shell 48+ only (THM-28) |
| 19 | Sound theme | not offered: none found |

Third prompt, as optimized and carried out (D-025):

> Add a wizard page named "Theme addon" with one checkbox for every add-on in this report, including those left out
> so far (rounded corners, login screen, wallpaper, Firefox, GRUB, Flatpak, dock magnification, global menu). Grey out
> any add-on the ISO's GNOME Shell cannot take and say why, and list the items that cannot be done safely (another
> vendor's wallpapers, boot splash, sound theme) as "Not offered" with the reason. Pin every source per rule 4.

None of this has been booted yet; every row is "done, unverified" in `features.md` until a booted 24.04 and 26.04 check.

## 2. What the builder ships today (before the add-ons)

| Area | State on `main` | Feature |
|---|---|---|
| GTK 3 theme + GNOME Shell theme | WhiteSur, both colours, accent/opacity/scheme/Nautilus style options | THM-03 |
| GTK 4 / libadwaita | WhiteSur `-l` files in `/etc/skel/.config/gtk-4.0` | THM-10 |
| Icons, cursors | WhiteSur icons and cursors | THM-04, THM-05 |
| Shell theme loader | User Themes from the Ubuntu archive | THM-06 |
| Blur | Blur my Shell v78; on for 24.04, **installed but off on 26.04** | THM-07 |
| Dock | Ubuntu Dock at the bottom, 48 px, intellihide, dynamic transparency | THM-08 |
| Window buttons | `close,minimize,maximize:` (left side) | override |
| Weak-GPU fallback | Effects off at first login without a render node | LEG-03 |
| Login screen | planned, off | THM-14 |
| Flatpak theming | planned | THM-15 |
| Wallpaper | none of WhiteSur's (rule 10); Shell background `blank`; Ubuntu's wallpaper stays | THM-17 |

## 3. Gaps, ranked

### Tier 1: high impact, low effort (recommend next)

| # | Item | What it adds | 24.04 / 46 | 26.04 / 50 | Recommendation | Effort |
|---|---|---|---|---|---|---|
| 1 | **WhiteSur Shell theme on 26.04** | Top bar, overview, menus and notifications in WhiteSur style. On 26.04 these are Yaru today because `pins.json` lists native Shell majors only up to 48. | already on | The pinned tag `2026-09-10` sits after WhiteSur's `2026-08-08` release, whose notes include "Gnome50 compat" (#1420). | Run `install.sh --shell` against the 26.04 shim, check it writes `gnome-shell/gnome-shell.css`, boot it, then add `"50"` to `native_shell_majors`. Biggest visible gain on 26.04. | S |
| 2 | **Blur my Shell on 26.04** | Translucent top bar, overview and dock. | on | v78 lists 50; off only for lack of a booted check. | Do the booted 26.04 check, then lift the release gate in `Resolve`. | S |
| 3 | **UI font: Inter** | Neutral grotesque closest in feel to the system font of the desktop WhiteSur imitates. That vendor's own fonts are licensed for its platforms only, so they are out. | `fonts-inter` (4.0, universe) | `fonts-inter` / `fonts-inter-variable` (universe) | apt-install, set `org.gnome.desktop.interface font-name`, `document-font-name` in the override. Optional monospace pick. | S |
| 4 | **Font rendering** | Smoother text that matches the theme: greyscale antialiasing, slight hinting. | keys exist | keys exist | Add `font-antialiasing='grayscale'`, `font-hinting='slight'` to the override. Pair with #3. | S |
| 5 | **libadwaita accent colour** | GNOME 47+ apps take their accent from `org.gnome.desktop.interface accent-color`; without it they keep the default blue whatever WhiteSur accent was picked. | key absent on 46 (skip) | GNOME 50 has it | On 26.04 map the WhiteSur accent to the nearest GNOME accent and write it in the override. Read the enum from the installed schema first. | S |
| 6 | **File preview (GNOME Sushi)** | Space bar previews in Files. | `gnome-sushi` in main | Broken at 26.04 release with Nautilus 50; a rebuild went through `-proposed` in May 2026. | Add as a default app once the snapshot's version is checked on a booted 26.04 ISO. | S |

### Tier 2: clear WhiteSur-style cues, moderate effort (opt-in first)

These are GNOME Shell extensions from extensions.gnome.org (e.g.o). Blur my Shell already shows the pattern: pinned zip
+ sha256 + `shell_versions` in `pins.json`, unpacked in `30-theme.sh`, schemas compiled. **Generalising that block
into a list of pinned extensions is M once; after that each extension below is S.** Every one of them costs GPU
time, so they belong in the LEG-03 adaptive-effects list too.

| # | Item | What it adds | Shell support (e.g.o, read 2026-12-14) | Rule notes | Recommendation | Effort |
|---|---|---|---|---|---|---|
| 7 | **Compiz alike magic lamp effect** (hermes83) | The "genie" minimise animation into the dock. | v25: 45–51 | No artwork | Opt-in, on by default when a GPU is present. | S after generalising |
| 8 | **Rounded Window Corners Reborn** (flexagoon) | Rounded corners on every window, including GTK 3, Qt and **Wine plugin windows**, which matters for a DAW image. | v25: 50; v26: 51; older versions cover 46–49 | No artwork | Opt-in. Pin per release (different e.g.o versions for 46 and 50). Watch for conflicts with blur on 26.04. | S–M |
| 9 | **Logo Menu** (Aryan20) | Top-left system menu, as on the desktop WhiteSur imitates: About, Settings, Force Quit, Restart, Shut Down. | v25.x lists 49–51; an older version is needed for 46 | Shows the **distro** logo by default; offer only the Linux/neutral icons (rule 10). | Opt-in. | S–M |
| 10 | **Spotlight-style launcher** | Centred search bar on a shortcut (apps, files, calculator, web). | "Spotlight" (itsnin): 45–51, licence not stated on e.g.o. "Search Light" (icedman): GPL-3.0, 42+, newer ports marked "ready for testing". | The name "Spotlight" is another vendor's; label it neutrally in the UI. | Pick one only after its licence is confirmed. GNOME's own overview search is the fallback. | M |

### Tier 3: visible but costly or risky (defer)

| # | Item | Notes | Recommendation | Effort |
|---|---|---|---|---|
| 11 | **Login screen (GDM) theme** (THM-14) | `tweaks.sh -g` rewrites the GNOME Shell theme gresource as root. A `gnome-shell` package update overwrites it, so the look reverts after updates unless a dpkg trigger re-applies it. | Keep opt-in and off. If built, add an apt hook and a booted check for each release. | L |
| 12 | **Wallpaper** (THM-17) | WhiteSur-wallpapers is MIT-licensed, but its sets are named and modelled after another vendor's OS releases, so they fail rule 10. The builder ships no matching wallpaper today, which hurts the overall look more than most items here. | Commission or generate **original** abstract light/dark wallpapers, ship them with a `gnome-background-properties` XML, set `picture-uri` and `picture-uri-dark`. The wiring is S; the artwork is the cost. | M |
| 13 | **Firefox theme** | `tweaks.sh -f` writes `userChrome.css`. Ubuntu's Firefox is a snap, so the profile is under `~/snap/firefox/common/.mozilla`, created on first launch: this needs a first-login hook plus the `toolkit.legacyUserProfileCustomizations.stylesheets` pref. Its variant named after another vendor's OS release must not be offered (rule 10). | Opt-in, after a first-login hook mechanism exists. | M |
| 14 | **Snap and Flatpak apps** (THM-15) | Snaps (Firefox, App Center) do not pick up WhiteSur, and WhiteSur does not support Snap. Flatpak works via `tweaks.sh -F` / `flatpak override`, but Ubuntu ships no Flatpak by default. | Document the snap limitation. Do Flatpak only if Flatpak itself becomes an option. | M |
| 15 | **GRUB theme** | vinceliuice/grub2-themes has a `whitesur` theme (GPL-3.0) and `-g` generates into a directory. The live ISO menu and the installed system both need it, and Ubuntu hides the installed GRUB menu by default, so few users see it. Use the `white` or `color` icon variant; check the `whitesur` icon set for vendor logos first. | Low priority. | M |
| 16 | **Boot splash (Plymouth)** | The splash WhiteSur's look implies is a centred logo and thin progress bar. Third-party themes have unclear licences. Ubuntu's own `bgrt`/`spinner` is already close. Changing it means regenerating the initrd in the chroot without breaking casper. | Skip, or a custom theme with the distro's own logo later. | L |
| 17 | **Dock magnification and bounce** | Ubuntu Dock has no magnification. Dash2Dock Lite/Animated (icedman, GPL-3.0, GNOME 42–50) adds animation but **replaces** the dock, against decision SC2. | Skip while SC2 stands. | M |
| 18 | **Global menu bar** | Orbit Global Menu (GNOME 49–50) is not on e.g.o yet, installs by hand, and fakes menus for apps without D-Bus menus by sending keyboard shortcuts. | Skip until it is on e.g.o and stable. | M |
| 19 | **Sound theme** | No freely licensed sound theme in this style was found. | Skip. | — |

### Watch list

- **MacTahoe** (vinceliuice, MIT) is a newer theme "based on WhiteSur" that follows the reference desktop's newest look, with the same
  tweaks options. It is a possible future replacement for WhiteSur, not an add-on. Its name refers to another
  vendor's OS release, so it would need a neutral label in the UI.

## 4. Suggested order

1. Items 1–2: finish 26.04 parity (one booted 26.04 run covers both).
2. Items 3–6: one override-and-apt change, no new code paths.
3. Generalise the pinned-extension block, then items 7–9 as opt-ins tied to adaptive effects.
4. Item 12: original wallpaper art (needs an artwork decision from the owner).
5. Everything else only on request.

## 5. Sources

- WhiteSur GTK theme README and tweaks options: https://github.com/vinceliuice/WhiteSur-gtk-theme
- WhiteSur releases (2026-07-07, 2026-08-08 "Gnome50 compat", 2026-09-10): https://github.com/vinceliuice/WhiteSur-gtk-theme/releases
- WhiteSur wallpapers: https://github.com/vinceliuice/WhiteSur-wallpapers
- MacTahoe GTK theme: https://github.com/vinceliuice/MacTahoe-gtk-theme
- GRUB themes: https://github.com/vinceliuice/grub2-themes
- Compiz alike magic lamp effect: https://extensions.gnome.org/extension/3740/compiz-alike-magic-lamp-effect
- Rounded Window Corners Reborn: https://extensions.gnome.org/extension/7048/rounded-window-corners-reborn
- Logo Menu review (v25.2, shell 49–51): https://extensions.gnome.org/review/75631 and https://github.com/aryan20/Logomenu
- Spotlight (itsnin): https://extensions.gnome.org/extension/10666/spotlight/
- Search Light: https://github.com/icedman/search-light
- Dash2Dock Lite: https://github.com/icedman/dash2dock-lite
- Orbit Global Menu on 26.04: https://ubuntuhandbook.org/index.php/2026/10/this-extension-adds-global-menu-to-ubuntu-26-04-top-bar/
- GNOME Sushi on 26.04: https://omgubuntu.co.uk/2026/05/gnome-sushi-not-working-ubuntu-26-04
- Inter in Ubuntu: https://packages.ubuntu.com/resolute/fonts-inter-variable and https://launchpad.net/ubuntu/+source/fonts-inter
- New extensions in 26.04: https://discourse.ubuntu.com/t/there-are-new-extensions-in-26-04/77586
- WhiteSur Firefox add-ons (third-party): https://addons.mozilla.org/firefox/addon/whitesur-gtk-inspired-theme
