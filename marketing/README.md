# Marketing site

A static one-page site for ISO Builder, styled after the WhiteSur GTK theme. Open `index.html` in a browser or
serve the folder from any static host (GitHub Pages works as is); it has no build step and no external requests.

| Path | What |
|---|---|
| `index.html`, `style.css` | The page: hero, wizard tour, what goes into the ISO, install steps, the README, the schematic tree |
| `screenshots/` | One screenshot per wizard step, light and dark, 2360x1600. Also shipped in the Windows package |
| `screenshots/desktop-*.jpg` | Drawings of the default desktop with the WhiteSur add-ons (2880x1800), rendered from `scenes/desktop.html`. Original artwork only, no other vendor's marks |
| `assets/schematic-tree.svg` | The program schematic tree without the engineering annotations |
| `assets/schematic-*.pdf` | The full engineering schematics (copied from `docs/schematics/`) |

## Regenerate

```bash
# Wizard screenshots (Playwright with Chromium; runs the real frontend against the fake engine)
node frontend/test/screenshots.mjs            # writes marketing/screenshots/

# Desktop drawings (Playwright with Chromium, Inter installed: sudo apt install fonts-inter)
node marketing/render-desktop.mjs             # writes marketing/screenshots/desktop-*.jpg

# Schematic tree (needs Graphviz: sudo apt install graphviz)
python3 marketing/render-schematic.py         # writes marketing/assets/schematic-tree.svg
```

The download buttons point at the GitHub releases page; the Windows zip is built by
`packaging/windows/build-package.sh` and the `windows-package` workflow.
