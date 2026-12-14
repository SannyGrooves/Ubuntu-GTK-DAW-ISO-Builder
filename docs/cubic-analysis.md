# Cubic analysis

**Not yet copied into this repository.** The source-level analysis of Cubic 2026.09.110 lives in
`daw-iso/docs/cubic-analysis.md` on the owner's machine and was not part of `build-old.zip`. The brief's starting
state says to copy it here unchanged; do that before Phase 2.

Until then, the Phase 0 spike re-checked the behaviour this repository depends on directly on the 24.04.5.1 ISO
(`docs/decisions.md` U1, U2, U4, U6, P0-02, P0-03) and the end-to-end pipeline is described in
`development.md` → "How the remaster pipeline works end to end".

Open checks from that document's section 8 that Phase 0 closed for 24.04: file lists, `install-sources.yaml` format,
live-layer duplicates, GNOME Shell version, `xorriso` reports and boot entries. The same checks for 26.04 come from
the earlier `isoprobe` run (Appendix B of the brief); the 26.04 rebuild was not run.
