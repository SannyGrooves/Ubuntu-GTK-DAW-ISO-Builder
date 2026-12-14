# isoprobe: ubuntu-24.04.5.1-desktop-amd64.iso

Volume ID: `Ubuntu 24.04.5 LTS amd64`

## casper/ (top level)

| File | Size |
|---|---:|
| `filesystem.manifest` | 64285 |
| `filesystem.size` | 12 |
| `initrd` | 90956673 |
| `install-sources.yaml` | 679 |
| `minimal.manifest` | 53244 |
| `minimal.size` | 11 |
| `minimal.squashfs` | 2238521344 |
| `minimal.de.manifest` | 1788 |
| `minimal.de.size` | 9 |
| `minimal.de.squashfs` | 16834560 |
| `minimal.en.manifest` | 1822 |
| `minimal.en.size` | 9 |
| `minimal.en.squashfs` | 16838656 |
| `minimal.es.manifest` | 1788 |
| `minimal.es.size` | 9 |
| `minimal.es.squashfs` | 16834560 |
| `minimal.fr.manifest` | 1788 |
| `minimal.fr.size` | 9 |
| `minimal.fr.squashfs` | 16834560 |
| `minimal.it.manifest` | 1788 |
| `minimal.it.size` | 9 |
| `minimal.it.squashfs` | 16834560 |
| `minimal.no-languages.manifest` | 1994 |
| `minimal.no-languages.size` | 9 |
| `minimal.no-languages.squashfs` | 16838656 |
| `minimal.pt.manifest` | 1788 |
| `minimal.pt.size` | 9 |
| `minimal.pt.squashfs` | 16834560 |
| `minimal.ru.manifest` | 1788 |
| `minimal.ru.size` | 9 |
| `minimal.ru.squashfs` | 16834560 |
| `minimal.standard.manifest` | 8732 |
| `minimal.standard.size` | 11 |
| `minimal.standard.squashfs` | 561098752 |
| `minimal.standard.de.manifest` | 4186 |
| `minimal.standard.de.size` | 9 |
| `minimal.standard.de.squashfs` | 2822144 |
| `minimal.standard.en.manifest` | 3990 |
| `minimal.standard.en.size` | 9 |
| `minimal.standard.en.squashfs` | 2826240 |
| `minimal.standard.es.manifest` | 4240 |
| `minimal.standard.es.size` | 9 |
| `minimal.standard.es.squashfs` | 2822144 |
| `minimal.standard.fr.manifest` | 4331 |
| `minimal.standard.fr.size` | 9 |
| `minimal.standard.fr.squashfs` | 2822144 |
| `minimal.standard.it.manifest` | 4330 |
| `minimal.standard.it.size` | 9 |
| `minimal.standard.it.squashfs` | 2822144 |
| `minimal.standard.live.manifest` | 4668 |
| `minimal.standard.live.size` | 11 |
| `minimal.standard.live.squashfs` | 1220841472 |
| `minimal.standard.no-languages.manifest` | 4754 |
| `minimal.standard.no-languages.size` | 9 |
| `minimal.standard.no-languages.squashfs` | 2822144 |
| `minimal.standard.pt.manifest` | 4047 |
| `minimal.standard.pt.size` | 9 |
| `minimal.standard.pt.squashfs` | 2818048 |
| `minimal.standard.ru.manifest` | 4338 |
| `minimal.standard.ru.size` | 9 |
| `minimal.standard.ru.squashfs` | 2822144 |
| `minimal.standard.zh.manifest` | 3933 |
| `minimal.standard.zh.size` | 9 |
| `minimal.standard.zh.squashfs` | 2662400 |
| `minimal.zh.manifest` | 1507 |
| `minimal.zh.size` | 9 |
| `minimal.zh.squashfs` | 16560128 |
| `SHA256SUMS` | 1921 |
| `SHA256SUMS.gpg` | 833 |
| `vmlinuz` | 16992648 |

## El Torito boot catalog (LBA 1434)

- validation entry, platform x86 BIOS
- boot entry: bootable=true media=0 load-seg=0x0 sectors(512B)=4 image LBA=1435 (boot/grub/i386-pc/eltorito.img)
- section header: platform UEFI, entries 1, last=true
- boot entry: bootable=true media=0 load-seg=0x0 sectors(512B)=10160 image LBA=3049214 (not a file in the ISO tree (embedded image))

## MBR (signature 55aa)

- boot code present (first 440 bytes not empty)
- partition 1: status 0x00 type 0xee start 1 (512B) sectors 12207679 (5960 MiB)

## GPT (entries at LBA 2, 248 x 128 bytes)

- 1: type EBD0A0A2-B9E5-4433-87C0-68B6B72699C7, LBA 64-12196855 (5955 MiB), name "ISO9660"
- 2: type C12A7328-F81F-11D2-BA4B-00A0C93EC93B, LBA 12196856-12207015 (4 MiB), name "Appended2"
- 3: type EBD0A0A2-B9E5-4433-87C0-68B6B72699C7, LBA 12207016-12207615 (0 MiB), name "Gap1"

## initrd

2695 entries read, 42 casper files copied

## Squashfs layers

| Layer | Entries | Files | Whiteouts (char dev) | Bytes in files |
|---|---:|---:|---:|---:|
| `minimal` | 123753 | 84579 | 8 | 6150138712 |
| `minimal.de` | 7775 | 4225 | 3374 | 43639647 |
| `minimal.en` | 8216 | 4225 | 3812 | 43639513 |
| `minimal.es` | 7773 | 4225 | 3373 | 43639713 |
| `minimal.fr` | 7775 | 4225 | 3374 | 43639627 |
| `minimal.it` | 7776 | 4225 | 3375 | 43639648 |
| `minimal.no-languages` | 8208 | 4225 | 3808 | 43638379 |
| `minimal.pt` | 7328 | 4225 | 2930 | 43639683 |
| `minimal.ru` | 7775 | 4225 | 3374 | 43639645 |
| `minimal.standard` | 53612 | 47210 | 5 | 1829941422 |
| `minimal.standard.de` | 4809 | 38 | 4574 | 20611132 |
| `minimal.standard.en` | 5227 | 37 | 4991 | 20614382 |
| `minimal.standard.es` | 4734 | 38 | 4500 | 20605997 |
| `minimal.standard.fr` | 4814 | 38 | 4580 | 20604090 |
| `minimal.standard.it` | 4859 | 38 | 4624 | 20604866 |
| `minimal.standard.live` | 56270 | 45026 | 2 | 1942970540 |
| `minimal.standard.no-languages` | 5255 | 38 | 5024 | 20595618 |
| `minimal.standard.pt` | 4302 | 38 | 4070 | 20613429 |
| `minimal.standard.ru` | 4873 | 38 | 4638 | 20606334 |
| `minimal.standard.zh` | 4479 | 33 | 4293 | 20025926 |
| `minimal.zh` | 7562 | 4190 | 3266 | 42416360 |

## Live layer shadows (U6)

64 non-directory entries of `minimal.standard.live` also exist in a lower layer (full list: `live-duplicates.txt`).
Those in theme/audio-relevant places:

- `usr/share/glib-2.0/schemas/gschemas.compiled (also in minimal.standard)`
- `var/lib/dpkg/status (also in minimal.standard)`

Entries of the live layer under `etc/skel`, `etc/dconf` and the schemas folder: 5

- `d usr/share/glib-2.0/schemas`
- `f usr/share/glib-2.0/schemas/gschemas.compiled`
- `f usr/share/glib-2.0/schemas/livecd-rootfs.gschema.override`
- `f usr/share/glib-2.0/schemas/org.freedesktop.ibus.engine.hangul.gschema.xml`
- `f usr/share/glib-2.0/schemas/org.freedesktop.ibus.engine.unikey.gschema.xml`

## Package versions (from casper/*.manifest)

- **filesystem.manifest**: `casper 1.498`, `gdm3 46.2-1ubuntu1~24.04.9`, `gnome-shell 46.0-0ubuntu6~24.04.14`, `gnome-shell-extension-appindicator 58-1ubuntu24.04.1`, `gnome-shell-extension-desktop-icons-ng 46+really47.0.9-1ubuntu5`, `gnome-shell-extension-ubuntu-dock 90ubuntu3`, `gnome-shell-extension-ubuntu-tiling-assistant 46-1ubuntu1.1`, `grub-efi-amd64-signed 1.202.5+2.12-1ubuntu7.3`, `linux-generic-hwe-24.04 7.0.0-31.31~24.04.1`, `linux-image-7.0.0-31-generic 7.0.0-31.31~24.04.1`, `linux-image-generic-hwe-24.04 7.0.0-31.31~24.04.1`, `python3 3.12.3-0ubuntu2.1`, `shim-signed 1.58+15.8-0ubuntu1`, `snapd 2.76.3+ubuntu24.04`, `squashfs-tools 1:4.6.1-1build1`, `ubuntu-session 46.0-1ubuntu4`, `wireplumber 0.4.17-1ubuntu4.1`, `yaru-theme-gtk 24.04.2-0ubuntu1`, `zstd 1.5.5+dfsg2-2build1.1`

Probe time: 53s
