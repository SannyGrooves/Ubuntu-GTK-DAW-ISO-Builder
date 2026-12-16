# Vendored files

Files the engine ships itself, because they cannot be fetched and built on the build host.
`internal/build` copies this folder with the engine scripts.

| File | What | Licence | Rebuild |
|---|---|---|---|
| `ext-rounded-corners-46.zip` | Rounded Window Corners Reborn, compiled from flexagoon/rounded-window-corners commit f484422fc4d263d46a3e78bd8ed495b3d933528f (GNOME Shell 46 to 49) | GPL-3.0-or-later | `scripts/vendor/build-rounded-corners.sh` |
| `ext-rounded-corners.zip` | The same, from commit 0543f167cda02f2a013ae7d614a990d241e2352c (GNOME Shell 49 and 50) | GPL-3.0-or-later | `scripts/vendor/build-rounded-corners.sh` |
| `wallpaper-light.jpg`, `wallpaper-dark.jpg` | The builder's own wallpaper, 3840x2160 (original artwork) | Same as this project | `node scripts/vendor/render-wallpapers.mjs` |
| `background-daw-gtk.jpg`, `background-daw-name.jpg` | The "Ubuntu-DAW (GTK Edition)" and "Ubuntu-GTK-DAW-ISO-Builder" backgrounds of page 6, 3840x2160 (original artwork) | Same as this project | rendered once from SVG drawings |
| `grub-background.jpg` | The same drawing, dark, 1920x1080, for the boot menu | Same as this project | `node scripts/vendor/render-wallpapers.mjs` |

The zips are pinned by sha256 in `internal/theme/pins.json` (kind `vendored`) and checked by
`15-fetch.sh`. The rebuild script gives the same bytes from the same commits.

sha256:

    3d185f80edd7bedb218b013f7ec6c716fdeb4e9bebef55c9f6752f41d52304e5  ext-rounded-corners-46.zip
    aefce6a6f2ecb129acb17ccdb62b6fc7b0135efab14cd9a2fd27a3e36e51d9e2  ext-rounded-corners.zip
    3e9938a18a0284a21c1bb88440832a9a61d0fc11905e385601d7c7334e50f3ad  grub-background.jpg
    595b300daa0f29c15a5b13f74f72058e6839644b0b9f31bdadc743b123be5ded  wallpaper-dark.jpg
    517f17be94442ca09480bef911d703a2a9643ce4db03053318385ab6b685f2ef  wallpaper-light.jpg
    0a5c3669ed1ed68dab157501ca4b921f7ee59831bddd97411319f2cb026670df  background-daw-gtk.jpg
    1ada01b7d3ad1bd9886dbcc5726d480dd772cbfc4df69c8dd267972ad8854ea1  background-daw-name.jpg
