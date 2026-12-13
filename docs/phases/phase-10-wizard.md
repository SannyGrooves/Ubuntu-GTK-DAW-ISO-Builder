# Phase 10: Wizard UI

## Goal
The ten pages of section 5, wired to the engine.

## Scope
`frontend/app/{index.html,main.js,style.css}`, `app.go` (Wails bindings), `internal/workflow` (shared with the CLI, D-016), `frontend/test/`.

## What's done
- [x] Start page (environment check, open or create), pages 1–10 with Back/Next, saving on every page and resuming at the saved page.
- [x] Shared **Selected apps** box with locked items; GitHub picks pinned to a commit when selected.
- [x] Page 5 locked items checked and disabled; unsupported options disabled with the reason; live compatibility status.
- [x] Page 6 theme preview (variant, accent, dock position), audio warning for `mitigations=off`.
- [x] Page 7 findings with one-click fixes and the apt simulation; Next blocked on errors.
- [x] Page 8 gate: recipe, every overlay file, pins, dry-run steps, tick required, write through the token.
- [x] Page 9 streamed stages and log, cancel, resume; page 10 result with every not-run reason.
- [x] Copy diagnostics bundle; labelled controls, focus outlines, keyboard reachable.

## Errors encountered
| Symptom | Cause | Fix |
|---|---|---|
| "nullnull" at the top of each page | `replaceChildren(null, …)` renders `null` as text | filter empty parts. |
| Cancel error never shown | the result refresh cleared the error | refresh without clearing. |
| Rejected promises in the console | click handlers did not catch | handler wrapper; errors are shown by `call()`. |
| Page 6 sections closed after each change | re-render reset `<details>` | sections remember their open state. |

## Test evidence
`node frontend/test/wizard-e2e.mjs`: 15 steps pass against the fake engine (whole flow, bad id rejected, locked items, one-click fix, resume after reload, gate refuses without the tick, build, cancel, result, keyboard, diagnostics, no page errors). `go test ./internal/workflow` drives the same operations through `hosttest.Engine`. Screenshot: `docs/evidence/wizard-result-page.png`.

## Open items
- The desktop app was not opened on a real Windows or Linux desktop in this session (the UI ran in Chromium against the fake engine).

## Exit criteria
Met against the fake engine on Linux; Windows CI runs the same test.
