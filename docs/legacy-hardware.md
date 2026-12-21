# Legacy hardware (section 9)

Measured floor (`internal/legacy.MeasuredFloor`): x86-64-v2 CPU, 4096 MiB RAM for the live session, effects reduced below 4096 MiB. The boot test CPU is `qemu64,+ssse3,+sse4.1,+sse4.2,+popcnt,+cx16` (x86-64-v2 level) with 6144 MiB and 4 vCPU; the floor boots (`boot-bios-floor`, `boot-uefi-floor`, D-020) use the recipe's floor RAM (4096 MiB) and 2 vCPU.

| Item | Default | How |
|---|---|---|
| BIOS and UEFI boot | both | the source ISO's El Torito setup is replayed; both are boot-tested. |
| Adaptive effects | on | first-login script, once per user: below the RAM threshold or with no `/dev/dri/renderD*`, animations off and Blur my Shell disabled. |
| zram | on | `systemd-zram-generator`, `host-memory-limit = 4096` MiB, zstd; swappiness 100 with zram. |
| Compression | zstd, 128K blocks | `mksquashfs -comp zstd -b 128K`; xz, lz4, gzip offered. |
| Lean build | off | keeps only Ubuntu's `minimal` layer (the installer's default selection) and leaves out the extended `minimal.standard` additions (D-019); removals with a reverse-dependency check; installer, kernel and boot packages are protected. |
| 32-bit UEFI | not offered | not tested (LEG-07). |

Build 3 (no GPU, 6 GiB): adaptive effects reduced ("no GPU render node"), animations off, zram not started (RAM above the limit), as designed.

Build 4 (lean, floor boots at 4096 MiB / 2 vCPU, BIOS and UEFI): live desktop reached; zram active, swappiness 100, adaptive effects reduced. ISO 5.7 GB against 6.2 GB without lean. See `docs/test-report.md`.

## rtcqs and swappiness with zram (U5)
At the floor, rtcqs reports `vm.swappiness is set to 100 which is too high`. rtcqs warns above 10 because its rule is meant for swap on a disk, where swapping stalls audio. With zram the swap device is compressed RAM, and the zram unit sets swappiness 100 on purpose (D-010) so the kernel prefers it to dropping file cache. The warning is expected there; the result page says so next to the rtcqs check. Without zram (more than 4096 MiB of RAM) swappiness stays 10 and rtcqs does not warn.
