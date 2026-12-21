# iLok Wine 9.4 build and yabridge for iLok plugins (follow-up to v2 U4)

## Goal
The owner chose to build the iLok option before U5, and asked for yabridge "by default ... to support ilok plugins". After this change, a 24.04 image with iLok and yabridge runs plugins installed in the iLok prefix under Wine 9.4 (the Wine iLok License Manager runs under), and every other plugin under the system Wine. The compiled Wine 9.4 is kept in the verified cache. Decision record: D-034.

## Scope
- `internal/recipe`: `ilokFiles` gains `wine-ilok`, and with yabridge the `wine-select` loader, its `environment.d` and `profile.d` lines, and plugin-folder registration in the first-login script;
- `engine/55-yabridge-ilok.sh`: the Wine 9.4 build in the cache (`wine-ilok-build-<id>.tar` with its sha256);
- `engine/lib/boot-check.sh`, `internal/verify`: booted checks for the loader, the Wine it picks and the registered folders;
- `frontend/app/main.js`: iLok turns yabridge on (24.04);
- `docs/decisions.md` (D-034).

## Results
See the evidence table in the PR and `docs/evidence/v2/ilok-yabridge/`.

## Not run
- iLok License Manager and an iLok-protected plugin: PACE's installer and the plugins are not redistributable (SC7).
- A DAW loading a plugin through yabridge: no Windows plugin is bundled; the selector and the folders are checked, not a plugin load.
- 26.04: neither iLok nor yabridge is offered there (SC6, SC7).

## Test evidence
Project `studio-wine` (24.04.5.1, Wine Staging 9.21, yabridge, iLok on), TCG, 4 vCPU, 6144 MiB, floor boots off. Files in `docs/evidence/v2/ilok-yabridge/`.

| Test | Result |
|---|---|
| Wine 9.4 compiled from tag wine-9.4 in the build overlay | 18 minutes on 4 cores (11:38 to 11:56); `/opt/wine-9.4/bin/wine --version` = `wine-9.4` inside the image |
| Rebuild with the cached Wine 9.4 | "from the cache (wine-ilok-build-d1d23cf095443676.tar)", 1 second instead of 18 minutes |
| `wine-9.4` in the booted ISO | passed, BIOS and UEFI |
| `WINELOADER` in the live session | `/usr/libexec/studio-wine/wine-select`, BIOS and UEFI |
| Wine picked by the selector | iLok prefix `wine-9.4`; default prefix `wine-9.21 (Staging)`, BIOS and UEFI |
| iLok plugin folders in `yabridgectl status` | VST2, VST3 and CLAP folders of `~/.wine-ilok` listed, exit 0, BIOS and UEFI (the first build registered them only after the first-login question, which nobody answers in a test boot; fixed by registering them first) |
| Whole verification | **79 passed, 0 failed, 9 not run** (the 7 of U4, plus iLok License Manager on each firmware) |
| A tampered Wine 9.4 build in the cache | **not run** (the check is the same sha256 comparison as D-031's files) |
