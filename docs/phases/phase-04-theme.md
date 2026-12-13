# Phase 4: Theme stack

## Goal
WhiteSur GTK/Shell/icons/cursors, User Themes, Blur my Shell and dock tuning as defaults in the image, from pinned sources, without vendor marks.

## Scope
`internal/theme` (pins, options, resolve, override), `engine/15-fetch.sh`, `engine/30-theme.sh`.

## What's done
- [x] Pins (`internal/theme/pins.json`): tag + commit for WhiteSur theme/icons/cursors, release zip + sha256 for Blur my Shell v78.
- [x] Theme built **outside** the image (C1-2): the installer runs as `nobody` in a staging HOME; `gnome-theme-switcher` never reaches the image (D-011).
- [x] GSettings override with a `:ubuntu` section for each key and a computed `enabled-extensions`.
- [x] Version matching (Shell major vs WhiteSur dirs and extension metadata), findings THM-SHELL-NATIVE, THM-BLUR-SHELL, THM-LOGIN.
- [x] Vendor-named options are never offered (rule 10; hostscope allow list only for the tests that prove rejection).

## Errors encountered
| Symptom | Cause | Fix |
|---|---|---|
| Theme stage failed at once | `--silent-mode` needs root | Dropped the flag; run as `nobody` (D-011). |
| Installer exited 1 with no output | errors go to `/tmp/WhiteSur.lock/error_log.txt`; `setterm` fails without `TERM` | `TERM=xterm`, stdin `/dev/null`, timeout 1200 s. |

## Open items
- Login-screen theming stays off (THM-14).
- Blur my Shell on 26.04 stays disabled until checked on a booted 26.04 ISO.

## Test evidence
Build 3 serial check: gtk/icon/cursor/user themes `WhiteSur-*`, dock BOTTOM/48, all six extensions in `enabled-extensions`, 0 extension errors. Blur is turned off at first login by the adaptive-effects script because the VM has no GPU render node (expected, LEG-03).

## Exit criteria
Theme defaults visible in a booted live session: met on 24.04 (BIOS); UEFI in the test report.
