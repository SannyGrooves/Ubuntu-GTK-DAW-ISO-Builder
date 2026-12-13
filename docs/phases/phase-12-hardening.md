# Phase 12: Errors, fault injection, diagnostics

## Goal
Every error in section 12 is detected, explained, retried or worked around, and logged.

## Scope
`internal/errcat` (catalogue + classifier), `docs/errors.md` (generated), `internal/diag`, CLI `diag`.

## What's done
- [x] Catalogue of 36 entries: code, plain message, fix steps, retry policy, exit code. Failed stages are classified from the stage name and log tail; the CLI exit code follows the entry.
- [x] Diagnostics bundle: allow-listed project files, 2 MB tail per file, token/bearer/e-mail/user/home masking.
- [x] Dry run end to end (`dry-run`, page 8 step list).

## Test evidence
- `TestFaultScenarios`: network loss, DNS, 5xx, rate limit, bad hash, bad signature, wrong and partial source ISO, full disk, killed chroot step, leftover mounts, theme fetch failure, pinned ref missing, Wine version unavailable, Wine key, held package, theme installer, no root — each maps to its entry and exit code.
- Behaviour tests elsewhere: retries and budget (`netretry`), 5xx/429/403 (`github`), stale fallback and bad signature (`archive`), failure and cancel run chroot-down (`build`, `workflow`).
- `TestRedaction` seeds a fake token, a fine-grained token, a bearer header, an e-mail and home paths into every bundled file.

## Open items
- Full-disk and killed-step scenarios are tested through classification and the fake engine, not by filling a real disk.

## Exit criteria
Met; exit codes match `docs/exit-codes.md` (test).
