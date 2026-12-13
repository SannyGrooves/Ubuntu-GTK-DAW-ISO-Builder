# Phase 6: Wine, yabridge and iLok (Checkpoint 2)

## Goal
Windows `.exe` support with a pinned, held Wine version; yabridge where it is tier 1; iLok as an opt-in experiment.

## Scope
`internal/wine`, `engine/50-wine.sh`, `engine/55-yabridge-ilok.sh`, compatibility check 7.

## What's done
- [x] Checkpoint 2 default (C1-8, SC5): 24.04 → WineHQ Staging 9.21, held, with yabridge 5.1.1; 26.04 → WineHQ Stable 11.0, no yabridge. Wine 5.8 only as an explicit source-build option (rule 7).
- [x] WineHQ key checked by fingerprint `D43F640145369C51D786DDEA76F1A20FF987672F`; exact version checked with `apt-cache madison` before install; `apt-mark hold`.
- [x] i386 multiarch only on noble; winetricks.
- [x] iLok: first-login script asks for consent and the user's own installer; nothing is downloaded or bundled.

## Errors encountered
None in unit tests.

## Incompatibilities found and the fallback chosen
- yabridge is not offered on 26.04 (needs Wine 9.21, which 26.04 does not have), shown disabled with the reason on page 5.

## Open items
- **Not booted in this session** (D-014): `dl.winehq.org` is blocked here. `wine --version`, a sample `.exe`, `yabridgectl status` and iLok are **not run**.

## Test evidence
`go test ./internal/wine` (resolve table, i386 only on noble, version comparison).

## Exit criteria
Met for generation and checks; the booted-ISO Wine checks remain open.
