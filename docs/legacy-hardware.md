# Legacy hardware (section 9)

Measured floor (`internal/legacy.MeasuredFloor`): x86-64-v2 CPU, 4096 MiB RAM for the live session, effects reduced below 4096 MiB. The boot test CPU is `qemu64,+ssse3,+sse4.1,+sse4.2,+popcnt,+cx16` (x86-64-v2 level) with 6144 MiB.

| Item | Default | How |
|---|---|---|
| BIOS and UEFI boot | both | the source ISO's El Torito setup is replayed; both are boot-tested. |
| Adaptive effects | on | first-login script, once per user: below the RAM threshold or with no `/dev/dri/renderD*`, animations off and Blur my Shell disabled. |
| zram | on | `systemd-zram-generator`, `host-memory-limit = 4096` MiB, zstd; swappiness 100 with zram. |
| Compression | zstd, 128K blocks | `mksquashfs -comp zstd -b 128K`; xz, lz4, gzip offered. |
| Lean build | off | removals with a reverse-dependency check; installer, kernel and boot packages are protected. |
| 32-bit UEFI | not offered | not tested (LEG-07). |

Build 3 (no GPU, 6 GiB): adaptive effects reduced ("no GPU render node"), animations off, zram not started (RAM above the limit), as designed.
