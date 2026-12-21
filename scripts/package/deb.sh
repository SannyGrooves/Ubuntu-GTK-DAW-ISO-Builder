#!/usr/bin/env bash
# Build isobuilder_<version>_amd64.deb from the built binaries (Phase 13, S35).
# Usage: deb.sh <version> <bin-dir> <out-dir>
set -euo pipefail
ver="$1" bin="$2" out="$3"
root="$(mktemp -d)"
trap 'rm -rf "$root"' EXIT
chmod 755 "$root"
install -Dm755 "$bin/isobuilder" "$root/usr/bin/isobuilder"
install -Dm755 "$bin/isobuilder-cli" "$root/usr/bin/isobuilder-cli"
install -Dm644 "$(dirname "$0")/isobuilder.desktop" "$root/usr/share/applications/isobuilder.desktop"
# The icon names in the .desktop file. Without them WSLg shows a blank icon in the Windows Start menu.
install -Dm644 "$(dirname "$0")/isobuilder.svg" "$root/usr/share/icons/hicolor/scalable/apps/isobuilder.svg"
install -Dm644 "$(dirname "$0")/isobuilder-256.png" "$root/usr/share/icons/hicolor/256x256/apps/isobuilder.png"
# Third-party notices (PKG-04), written by scripts/package/notices before packaging.
if [ -f "$bin/THIRD_PARTY_NOTICES.txt" ]; then
  install -Dm644 "$bin/THIRD_PARTY_NOTICES.txt" "$root/usr/share/doc/isobuilder/THIRD_PARTY_NOTICES.txt"
fi
mkdir -p "$root/DEBIAN"
cat > "$root/DEBIAN/control" <<CTL
Package: isobuilder
Version: ${ver}
Architecture: amd64
Maintainer: ISO Builder contributors <noreply@invalid>
Depends: libgtk-3-0t64 | libgtk-3-0, libwebkit2gtk-4.1-0, xorriso, squashfs-tools, python3, python3-yaml, gpgv, curl, git, qemu-system-x86, ovmf, sassc, libglib2.0-dev-bin, libxml2-utils, util-linux
Recommends: sudo, xdg-utils
Section: utils
Priority: optional
Description: Remaster a stock Ubuntu Desktop ISO into a themed audio workstation ISO
 Desktop wizard and CLI. Builds run locally with root for the chroot: through sudo
 on Linux, through wsl.exe -u root (no password) when the app runs inside WSL2.
CTL
mkdir -p "$out"
dpkg-deb --root-owner-group --build "$root" "$out/isobuilder_${ver}_amd64.deb"
