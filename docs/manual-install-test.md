# Manual install test (U14)

The installer and the installed-system boot are not automated. They are reported as **not run** until someone does this checklist and records the result in `docs/test-report.md`.

1. Create a VM (UEFI, 4 vCPU, 8 GiB, 40 GiB disk) or use a spare machine. Boot the ISO.
2. In the live session open a terminal: `gnome-extensions list --enabled`, `groups`, `ulimit -r -l`, `cat /proc/cmdline`, `rtcqs`.
3. Install with the default options (erase disk), create a user, reboot into the installed system.
4. On the installed system repeat step 2, and check:
   - theme: Settings → Appearance shows the WhiteSur look; the dock is at the chosen position;
   - `id` lists `audio`; `ulimit -r` is 95;
   - `cat /etc/default/grub.d/95-*-audio.cfg` and `/proc/cmdline` have the audio parameters;
   - `ls ~/Desktop` has the GitHub zips (if any were selected);
   - Wine builds: `wine --version`, run a small `.exe`, `yabridgectl status` (24.04).
5. Repeat with BIOS (legacy) boot.
6. Record each item as passed, failed or not run with the reason.
