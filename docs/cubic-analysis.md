# Phase 1: Cubic analysis

Status: **source analysis done**. Checking the layout on real ISOs is still open (section 8), because WSL can't start yet.

Each claim is tagged with its source:

- **[Src]**: read in Cubic's source, version `2026.09.110` (PPA source package for Ubuntu 26.04, SHA256 `30d80f67…903ee`, matches its `.dsc`). File paths below are relative to `upstream/cubic-src/src/recipe/usr/share/cubic/`.
- **[Wiki]**: stated in the Cubic wiki or visible in a Cubic screenshot.
- **[Std]**: standard Ubuntu ISO practice, not confirmed in Cubic's code or on a real ISO yet.

References cloned into `upstream\` (shallow clones):

| Repo | Commit | Date |
|---|---|---|
| Cubic (GitHub: README and screenshots only) | 7ed2cb7 | 2026-07-21 |
| Cubic.wiki | d8b3e72 | 2026-09-07 |
| Cubic source (Launchpad PPA, `upstream/cubic-src/`) | 2026.09.110 | 2026-09-12 |
| WhiteSur-gtk-theme | d578265 | 2026-09-11 |
| blur-my-shell | 9973dcf | 2026-12-12 |
| dash-to-dock | f8545c8 | 2026-12-10 |
| gnome-shell-extensions | d3ca60d | 2026-10-11 |
| yabridge | 7529c2d | 2026-11-08 |

## 1. Source and license

- The GitHub repo holds **no code**: README, screenshots, issue templates and a 2 KB placeholder `qemu-system-x86_0.0_all.deb`. The code ships as the Launchpad PPA source package `cubic` **[Src]**.
- **License:** GPL-3, with one Apache-2.0 component (`debian/copyright`) **[Src]**.
- **Structure:** about 31,700 lines of Python 3 + GTK. One module per wizard page (`cubic/pages/*_page.py`), helpers in `cubic/utilities/`, and 17 small bash scripts in `commands/` that do the root work through `pkexec` **[Src]**.
- **Our use:** we reimplement the workflow in our own scripts. No Cubic code or screenshots are copied into this project.

## 2. Wizard pages

| # | Page | What it does | Source |
|---|---|---|---|
| 1 | Start | Pick a project directory. It must be on a filesystem that supports Linux file names (no NTFS, FAT or remote mounts). | [Wiki] |
| 2 | Alert / Migrate | Projects from older Cubic versions. | [Wiki] |
| 3 | Project (+ Test) | Original ISO fields are read from the disk. Custom fields: Version, Filename, Directory, **Volume ID (max 32 characters)**, Release, Disk Name, Release URL, "Update the release description". | [Wiki] |
| 4 | Delete | Delete the project, optionally keeping the ISO and `.md5`. | [Wiki] |
| 5 | Extract | Analyze the ISO → copy boot files → extract (and merge) the squashfs layers. | [Src] `pages/extract_page.py` |
| 6 | Snaps | Remove snaps only; snaps can't be installed. | [Wiki] |
| 7 | Terminal (+ Copy) | Interactive root shell in `systemd-nspawn` on **`custom-root` only**. | [Src] `commands/start-console` |
| 8 | Prepare | Find boot kernels (`lsinitramfs` for initrd versions), list packages (`dpkg-query`), write manifests. | [Src] `pages/prepare_page.py` |
| 9 | Packages | Ubiquity-era ISOs only; not shown for 24.04 or 26.04. | [Wiki] |
| 10–12 | Options | Kernel (which kernel boots the live ISO), Preseed (`preseed/`), Boot (`boot/grub/grub.cfg`, `loopback.cfg`). | [Wiki] |
| 13 | Compression | lz4, lzo, gzip (default), zstd, xz. | [Wiki] |
| 14 | Generate | Copy kernel → compress → sizes → disk info and `install-sources.yaml` → `md5sum.txt` → size check → xorriso → ISO checksum. | [Src] `pages/generate_page.py` |
| 15 | Finish (+ Test) | QEMU test without a disk, so installs can't be tested there. | [Wiki] |

Project folder **[Src]** (`constants.py`):

| Item | Contents |
|---|---|
| `cubic.conf` | project settings |
| `source-disk/` | mount point of the original ISO |
| `custom-disk/` | the new ISO tree |
| `custom-root/` | the merged root that gets installed |
| `custom-live/` | the live-only layer |
| `custom-temp/` | used while merging layers |
| `backup-root/`, `backup-live/` | snap backups |
| `*.img` | boot partition images cut out of the original ISO |

## 3. Pipeline: Cubic's exact commands

### 3.1 Analyze (`utilities/iso_utilities.py`, `pages/extract_page.py`)

1. Mount the ISO (`commands/mount-iso`):

   ```bash
   mount --options loop,uid=$UID,gid=$GID "$ISO" "$MOUNT_POINT"
   ```

2. Read the boot setup:

   ```bash
   xorriso -indev "$ISO" -report_el_torito as_mkisofs
   ```

   Everything from `-V` on becomes a **template**:
   - `-V …` is replaced with the custom volume ID.
   - `--modification-date` is removed.
   - Every `--interval:local_fs:<blocks>:…:'<iso>'` (the EFI system partition and other embedded images) is cut out of the original ISO with `dd` into a `*.img` file in the project folder, and the template points at that file.
   - `--interval:appended_partition_N…` entries are kept as they are.
3. `analyze_iso_layout()` finds the casper directory, `vmlinuz` and `initrd`, and either a single `filesystem.squashfs` or the layer set `minimal.squashfs`, `minimal.standard.squashfs`, `minimal.standard.live.squashfs` (plus `.manifest` and `.size` for each) and `install-sources.yaml`.

### 3.2 Copy the boot files (`copy_original_iso_files()`)

```bash
rsync --info=progress2 "$MOUNT_POINT/" "custom-disk/" --delete --recursive --links \
      --chmod=u+rwX,g=rX,o=rX  <includes>  <excludes>
```

- **Copied:** `casper/initrd`, `casper/vmlinuz`, `install-sources.yaml`, `minimal.standard.live.manifest`, legacy `*-remove` files, `casper/extras`, `casper/maas`.
- **Not copied:** every other file in `casper/` and the squashfs directory, which means **all** `minimal.*` layers, every language layer (`minimal.<lang>.*`, `minimal.standard.<lang>.*`), the `enhanced-secureboot` layers and all `*.gpg` signatures. Also skipped: `md5sum.txt`, `MD5SUMS`, `.disk/release_notes_url`.

### 3.3 Extract (`commands/extract-root`, `commands/merge-directory`)

- **Single layer** (up to 23.04):

  ```bash
  unsquashfs -force -dest custom-root casper/filesystem.squashfs
  ```

- **Layered** (23.10 and later, including 24.04 and 26.04):
  1. `unsquashfs -force -dest custom-root casper/minimal.squashfs`
  2. `unsquashfs -force -dest custom-temp casper/minimal.standard.squashfs`
  3. **Merge** `custom-temp` into `custom-root`:
     1. Find every overlayfs whiteout in `custom-temp`: a character device with major/minor `0 0` (`stat -c "%t %T"`). Delete it and the matching path in `custom-root`.
     2. `rsync --archive --inplace --remove-source-files custom-temp/ custom-root`
     3. `find custom-temp -type d -empty -delete`, then `sync`.
     4. Fail if any `0 0` character device is left in `custom-root`, or if `custom-temp` isn't empty.
  4. `unsquashfs -force -dest custom-live casper/minimal.standard.live.squashfs`. This stays a **separate layer** and is never merged.

### 3.4 Customize (`commands/start-console`)

```bash
systemd-nspawn --quiet --notify-ready=yes --register=yes \
               --bind-ro=/etc/resolv.conf --machine="$NAME" --directory=custom-root
```

- The `--bind-ro` is only added when `/etc/resolv.conf` exists.
- It runs only on **`custom-root`**. `custom-live` is **never** opened for customization.
- No services run inside it, as the wiki also says.

### 3.5 Prepare (`pages/prepare_page.py`, `utilities/constructor.py`)

- `lsinitramfs "$INITRD"`: find the kernel version an initrd belongs to.
- `dpkg-query --admindir=custom-root/var/lib/dpkg --show` (or `--root=custom-root`): package list for the manifests.

### 3.6 Generate (`pages/generate_page.py`)

1. **Copy the boot kernel**: the chosen `vmlinuz-*` and `initrd.img-*` → `casper/vmlinuz*` and `casper/initrd*`. Old `vmlinuz*` files are deleted first; a `vmlinuz.efi` link is created when the layout has one.
2. **Compress** (`commands/compress-root`):

   ```bash
   mksquashfs "$SRC" "$TARGET" -noappend -comp "$ALGO" -wildcards \
     -e "proc/*" -e "proc/.*" -e "run/*" -e "run/.*" -e "tmp/*" -e "tmp/.*" \
     -e "var/crash/*" -e "var/crash/.*" -e "swapfile" \
     -e "root/.bash_history" -e "root/.cache" -e "root/.wget-hsts" \
     -e "home/*/.bash_history" -e "home/*/.cache" -e "home/*/.wget-hsts"
   ```

   For a layered ISO:
   - `custom-root` → **`minimal.squashfs`** (now the full merged system).
   - `custom-live` → **`minimal.standard.live.squashfs`**.
   - **`minimal.standard.squashfs` becomes a symlink to `minimal.squashfs`**, so casper's name-based layer stacking still finds every name.
3. **Sizes**: `du --block-size=1 --summarize custom-root` (and `custom-live`) → the `.size` files.
4. **Disk name and installer info**: write `.disk/info`. **`install-sources.yaml`** is first backed up to `install-sources.yaml.original`, then rewritten as **one source** built from the `minimal.squashfs` entry:
   - `default: true`
   - `id`, `path`, `type`, `variant` copied from the original entry
   - `name: {en: <volume ID>}`
   - `description: {en: <release name>}`
   - `locale_support: none`
   - `size: <customized filesystem size>`

   The code comment says the standard layer is not used "because it does not work for the installer".
5. **`md5sum.txt`**: computed in Python over every file in `custom-disk`, except `md5sum.txt`, the El Torito boot image, the boot catalog and the `.original` backup.
6. **Size check**, then **build the ISO** from inside `custom-disk`:

   ```bash
   xorriso -as mkisofs -r -J -joliet-long -l -iso-level 3 \
           -m "casper/install-sources.yaml.original" <template> -o "$OUT.iso" .
   ```

7. **ISO checksum**: `$OUT.md5`.

## 4. What Cubic's layered approach means in practice

- **The installer is left with one option.** Default and Extended selection become the same: the merged minimal + standard system.
- **Language layers are dropped**, and `locale_support: none` stops the installer from adding language packs. The installed system is English-only unless language packs are installed in the chroot.
- **The live layer is never customized.** Its files sit on top of `custom-root` in the live session. Any file that both `custom-root` and the live layer contain is shown from the live layer. That is the confirmed cause of the wiki's warning that changes "may not be visible in the Live Environment". For our theme it matters most for `gschemas.compiled`, the dconf databases and `/etc/skel` (to check on the real ISO).
- **25.04+ `install-sources.yaml` is a dict** (`kernel:`, `sources:`, `version: 2`). Cubic writes back only a list, so the top-level `kernel: default: …` entry (which kernel the installer installs) is lost. Whether the installer still behaves correctly without it is untested. Our engine will keep the dict and change only `sources`.
- **`systemd-nspawn` needs systemd as PID 1.** In WSL that means `[boot] systemd=true` in `/etc/wsl.conf`. Our scripts don't need an interactive shell, so they use plain `chroot` with explicit bind mounts (`/dev`, `/dev/pts`, `/proc`, `/sys`, a temporary `resolv.conf`, and a `policy-rc.d` that blocks service starts). That works with or without systemd.
- **Offline installs:** the wiki notes that on 26.04 the installer crashes without internet unless `linux-generic` and `linux-headers-generic` are reinstalled in the chroot **[Wiki]**. We do that by default.

## 5. How our engine maps to Cubic

| Cubic step | Our script (planned, `engine/`) | Difference from Cubic |
|---|---|---|
| Analyze | `00-analyze.sh` | Same xorriso report and template. Output `analysis.json` (volume ID, release, layers, GNOME Shell version) for the wizard. |
| Copy | `10-extract.sh` | Same include/exclude rules. `xorriso -osirrox on -indev ISO -extract` instead of a loop mount (no `mount` needed). |
| Extract / merge | `10-extract.sh` | Same: unsquashfs minimal → root, standard → temp, merge with the whiteout handling, live → separate folder. |
| Terminal | `20-chroot-up.sh`, then `30-theme-whitesur.sh`, `40-audio.sh`, `50-wine.sh`, `55-yabridge-ilok.sh`, then `29-chroot-down.sh` | Each checkbox runs its scripts. Plain chroot instead of nspawn. |
| *(not in Cubic)* | `65-live-layer.sh` | **New:** after customizing, mount an overlay of `custom-live` over `custom-root`, run `glib-compile-schemas` and `dconf update` in it, and save the results into `custom-live`, so the theme also shows in the live session. |
| Prepare | `60-manifest.sh` | `dpkg-query` manifests, `.size` files. |
| Kernel / Boot | `70-boot.sh` | Copy the kernel and initrd only if the audio option changed them. Add the audio kernel parameters to `grub.cfg` and `loopback.cfg`. |
| Generate | `80-squash.sh`, `90-iso.sh` | Same `mksquashfs` excludes, symlink, `install-sources.yaml` rewrite (dict format kept), `md5sum.txt`, xorriso call. Default compression **zstd** instead of gzip. |
| Finish / Test | wizard and `.ps1` | Copy the ISO back to Windows. Testing is Phase 7 (Hyper-V or QEMU with a virtual disk). |

## 6. Wizard ideas taken from Cubic

- Pre-fill the output fields from the original ISO, with a date-based version, and enforce the 32-character Volume ID limit.
- Show a step list with a status and progress bar for each step, as Cubic's Extract and Generate pages do. This matches our Build page.
- Detect "not enough space" errors (`No space left` and similar) and show a clear message.

## 7. Environment

- **Git:** 2.56.
- **.NET SDKs:** 9.0.321 and 11.0.100 (no 10 SDK; SDK 11 can build `net10.0`).
- **WSL2:** default distro `Ubuntu-26.04`, 219 GB free on C:.
- **WSL currently won't start:** `Wsl/Service/CreateInstance/MountDisk/HCS/ERROR_SHARING_VIOLATION`. Its `ext4.vhdx` is held by another process while both distros show "Stopped" and `vmmemWSL` is still running.

## 8. Checked on the real ISOs (closed 2026-12-13)

Copied from `daw-iso/docs/cubic-analysis.md` on 2026-12-13; this section replaces the open list there.

Both ISOs were verified first: sizes 6,250,332,160 and 6,482,409,472 bytes, and `sha256sum` matches the `SHA256SUMS`
file beside them (`4da4a0c9…85a7` and `601e30fb…da1f`). The GPG signature on the checksums is **not verified** yet.

The checks ran with `spikes/isoprobe`, our own read-only ISO 9660 / El Torito / GPT / squashfs / initrd reader, on Windows,
because WSL could not start (decisions E-001). Output: `work/isoprobe/<release>/` (gitignored).

1. **`casper/` and `install-sources.yaml`.** Layers `minimal`, `minimal.standard`, `minimal.standard.live` and language
   layers on both; 26.04.1 adds `enhanced-secureboot` layers. The file is a list on 24.04.5.1 and a version-2 dict with
   `kernel`, `sources` and `variations` on 26.04.1 (decisions U1). 24.04.5.1 has `casper/SHA256SUMS` and `.gpg`.
2. **Live-layer duplicates.** 64 files on 24.04, 121 on 26.04, including `usr/share/glib-2.0/schemas/gschemas.compiled`
   and `var/lib/dpkg/status`. `/etc/dconf` and `/etc/skel` are not duplicated. So the live layer must get its schemas
   recompiled after the theme step, or the live session ignores our overrides (decisions U6, `65-live-layer.sh`).
3. **GNOME Shell.** 46.0 (24.04, Wayland and Xorg) and 50.1 (26.04, Wayland only). Ubuntu enables its extensions in the
   `ubuntu.json` session mode file, not in `enabled-extensions` (decisions U5).
4. **Boot.** BIOS El Torito `boot/grub/i386-pc/eltorito.img`; UEFI as an embedded image matching the GPT "Appended2" EFI
   partition (FAT `ESP` with `BOOTX64.EFI`, `GRUBX64.EFI`, `MMX64.EFI`); protective MBR. Kernel command lines are in
   `boot/grub/grub.cfg` and `boot/grub/loopback.cfg` ("Try or Install Ubuntu" with `--- quiet splash`, "Ubuntu (safe
   graphics)" with `nomodeset`; 24.04 also has a BIOS memtest entry). The `xorriso -report_el_torito as_mkisofs` output
   itself is **not run** (needs Linux, E-001); the boot report from our reader is what the template step must reproduce.

What this changes in our pipeline compared with Cubic: we write `install-sources.yaml` back in the form we read (Cubic
flattens the 26.04 dict to a list), drop the `enhanced-secureboot` variations, and add a live-layer step (decisions P-001, SC10).
