# Rebuild task (optimized from the owner's request of 2026-12-13)

Original request: "add to repo as old-build in folder and then re-build using these old-build files by running the
optimized-prompt on it."

## Task

1. **Archive the earlier build.** Put the contents of `build-old.zip` (the Vib-based `iso-builder` project) in
   `old-build/` in this repository, unchanged. Leave out version history (`.git`), built binaries (`*.exe`,
   `build/bin/`) and generated probe output (`work/`), as the old project's own `.gitignore` already does.
   `old-build/` is reference material: never edited, never built, never shipped, skipped by the CI checks.
2. **Rebuild at the repository root** by applying `optimized-prompt.md` (the main development spec) to the
   files in `old-build/`, exactly as its "Starting state" table says for `iso-builder/`:
   - **Reuse** the Go module `isobuilder`, `internal/logging`, `internal/exitcode`, `.gitattributes`, `.gitignore`,
     and the Phase 1 foundations that still fit (host adapters, preflight, validation, CLI, CI checks, Wails shell).
   - **Retire** what belonged to the Vib pipeline (Vib, Podman/Docker runner, Vanilla OS, the Vib recipe and its
     spikes): leave it in `old-build/`, do not carry it to the root.
   - **Keep** decision entries and mark the superseded ones; never delete an entry.
   - **Adapt** the boot-test and theme-check spikes to the Ubuntu remaster pipeline.
3. **Execute Phase 0** of `optimized-prompt.md` (research and feasibility), including the spike on a real
   Ubuntu 24.04 ISO, and **stop at Checkpoint 1**: report findings, decisions, blockers and options, and wait for
   the owner's reply before Phase 1.
4. **Deliver** the work on a branch with a pull request, and as a `.zip` of all source files for development on
   Windows.

## Rules that apply on top of the spec

- Honest results: a check that could not run is `not run`, never `passed` (spec rule 6).
- No secrets, no binaries, no ISOs in the repository.
- LF line endings everywhere (the zip is built from the repository, so Windows checkouts stay LF through
  `.gitattributes`).
