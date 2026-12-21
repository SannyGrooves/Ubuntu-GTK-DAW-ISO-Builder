# Error catalogue

Generated from `internal/errcat` (do not edit by hand; run `UPDATE_DOCS=1 go test ./internal/errcat`).
Retry policies: `backoff` retries automatically with jitter and a hard cap; `stale-cache` falls back to the cached copy marked stale; `resume` means fix and build again (finished stages are skipped); `show-options` stops and shows choices; `none` needs the user.

| Code | Area | Message | What to do | Retry | Exit |
|---|---|---|---|---|---|
| NET-DNS | network | The build environment cannot resolve host names. | Check the internet connection. In WSL2, check /etc/resolv.conf or set networkingMode=mirrored in .wslconfig. | stale-cache | 15 |
| NET-TIMEOUT | network | A download timed out or the connection was lost. | Check the connection and build again; finished stages are skipped. | backoff | 15 |
| NET-5XX | network | A server answered with an error (5xx). | Wait a few minutes and try again. | backoff | 15 |
| NET-RATE | network | GitHub's rate limit was reached. | Wait until the time shown, or add a personal access token in Settings (stored in the OS keyring). | backoff | 15 |
| SRC-SIG | integrity | A signature did not verify, so the data was not used. | Do not use this download. Fetch it again from the official mirror. If it keeps failing, your network may be altering downloads. | none | 14 |
| SRC-HASH | integrity | A file did not match its expected SHA-256, so it was not used. | Download the file again. For a pinned component, the upstream tag may have moved: pick the pin again on page 4/6. | none | 14 |
| SRC-ISO | integrity | The source ISO is not listed in the signed SHA256SUMS, or is incomplete. | Download the ISO again from releases.ubuntu.com and check its size. Only stock Ubuntu Desktop ISOs from 24.04 to 26.10 are supported (LTS and interim; the interim ones are experimental). | none | 14 |
| SRC-LAYOUT | integrity | The ISO's layer layout or install-sources.yaml matches no known release profile, so the build stopped instead of guessing. | Use an unmodified Ubuntu Desktop ISO from 24.04 to 26.10; remastered ISOs cannot be used as a source. The message names what did not match; a new Ubuntu layout needs a new profile in engine/lib/analyze.py. | none | 17 |
| SRC-INDEX-STALE | integrity | The package index could not be refreshed; the cached copy is used and marked stale. | Search still works offline. Refresh when you are online. | stale-cache | 0 |
| APT-UNMET | resolver | apt cannot install the selection. | Read the apt lines above the failure: the last ones name the packages that conflict. Remove those from the Ubuntu apps. Run check --simulate to see the exact packages. | none | 12 |
| APT-HELD | resolver | The selection would change a package the image depends on (kernel, GNOME Shell, installer). | Remove the app that pulls in the change. | none | 20 |
| ENV-WSL | environment | WSL2 is not installed or no Linux distro is set up. | Run in PowerShell as administrator: wsl --install -d Ubuntu-24.04 Restart Windows, open Ubuntu once to create a user, then run the pre-flight again. | none | 10 |
| ENV-DISTRO | environment | The WSL2 distro does not start (E-001). | Run: wsl --shutdown, then open the distro again. If it still fails: wsl --update, then restart Windows. | none | 10 |
| ENV-PKGS | environment | Build tools are missing in the build environment. | Install them with the command the pre-flight shows (sudo apt-get install ...). | none | 10 |
| ENV-KVM | environment | No hardware virtualisation (/dev/kvm); the boot test uses slow software emulation. | Enable virtualisation in the firmware, or accept a slower boot test. | none | 0 |
| ENV-DISK | environment | Not enough free disk space in the work directory. | Free the space the disk plan names (the build page, or isobuilder-cli preflight --project <folder>), or pick another work directory in Settings. Then build again; finished stages are skipped. | resume | 20 |
| ENV-RAM | environment | Too little memory for the build or the boot test. | Close other programs. On Windows, raise memory= in .wslconfig to at least 8GB. | none | 10 |
| ENV-PERM | environment | The build needs root in the build environment and did not get it. | On Linux, enter your password when asked, or allow sudo for your user. On Windows, the app uses wsl.exe -u root; check the distro is not locked down. | none | 20 |
| BLD-STAGE | build | A build stage failed. | Read the stage log tail below. Fix the cause, then build again; finished stages are skipped. | resume | 20 |
| BLD-MOUNTS | build | Bind mounts were left under the work directory by an earlier build. | The app unmounts them before it removes anything. If that fails, restart the build environment (wsl --shutdown, or reboot on Linux). | resume | 20 |
| BLD-CANCEL | build | The build was cancelled; binds were released before cleanup. | Build again to resume. | resume | 30 |
| THM-FETCH | theme | A theme component could not be fetched. | Check the connection and build again. The pinned commit is kept; nothing newer is fetched silently. | backoff | 15 |
| THM-REF | theme | A pinned theme commit no longer exists upstream. | Choose the theme pin again on page 6; the new commit and hash are shown before the build. | show-options | 14 |
| THM-INSTALL | theme | The WhiteSur installer failed. | Install sassc, libglib2.0-dev-bin and libxml2-utils in the build environment. See report/theme-install.log in the work directory. | resume | 20 |
| THM-EXT | theme | An extension does not support this GNOME Shell version. | Use the one-click fix: leave the extension out. | show-options | 12 |
| THM-DEFAULT | theme | The theme default was not applied in the booted image. | See the theme check in verify.json; report it with the diagnostics bundle. | none | 21 |
| WIN-VERSION | wine | The requested Wine version is not available for this Ubuntu release. | Pick one of the versions shown, or switch Wine off. | show-options | 12 |
| WIN-KEY | wine | The WineHQ key does not have the expected fingerprint. | Do not continue. Try again later; if it persists, report it. | none | 14 |
| WIN-I386 | wine | A 32-bit (i386) Wine package is missing. | Pick another Wine version, or use the 64-bit-only build on 26.04. | show-options | 20 |
| WIN-INSTALLER | wine | An installer did not match its expected hash. | Download the installer again from the vendor. | none | 14 |
| ISO-SQUASH | iso | mksquashfs failed. | Check free disk space, then build again. | resume | 20 |
| ISO-XORRISO | iso | xorriso could not write the ISO. | Check free disk space and the volume label, then build again. | resume | 20 |
| ISO-SIZE | iso | The image is larger than the size limit. | Remove apps or switch on the lean profile. | none | 20 |
| ISO-STRUCTURE | iso | The ISO's boot structure is not as expected. | Report it with the diagnostics bundle. | none | 21 |
| ISO-BOOT | iso | The ISO did not reach the desktop in the boot test. | Open the screenshot in the report; report it with the diagnostics bundle. | none | 21 |
| INP-INVALID | input | A name, version or label is not valid. | Fix the field marked on the page. | none | 11 |
