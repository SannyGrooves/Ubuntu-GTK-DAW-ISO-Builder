# Phase 3: Project, recipe and confirmation gate

## Goal
A versioned project file, a typed `build-recipe.yml`, a deterministic generator, a validator, and a writer that refuses without confirmation.

## Scope
`internal/project`, `internal/recipe`, `internal/overlay`, CLI `new`, `generate`, `dry-run`.

## What's done
- [x] Project file with atomic save and `.bak`, resume page.
- [x] Recipe schema `isobuilder/recipe/v1`, stable step ids, locked official lines verbatim, pins with tag + commit or sha256.
- [x] Validator: id, version `YYYY.MM.DD(.N)`, label ≤ 32 with no trailing dot or space, release, hashes, locked lines, theme step ids.
- [x] Confirmation token = SHA-256 of the shown bytes; `recipe.Write` refuses otherwise (rule 3); CLI `--confirm`.
- [x] Golden recipes for 24.04 (minimal, defaults, full) and 26.04 (defaults).

## Errors encountered
None beyond Phase 2's JSON tags.

## Open items
- Custom signed sources are collected on page 2 but not yet written into the image (the recipe validator accepts only the locked lines for now).

## Test evidence
`go test ./internal/recipe ./internal/project` (goldens, invalid inputs, writer refuses without token, theme step ids always present, backup kept).

## Exit criteria
Recipe generation is deterministic and the gate cannot be skipped: met.
