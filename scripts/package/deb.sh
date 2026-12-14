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
mkdir -p "$root/DEBIAN"
cat > "$root/DEBIAN/control" <<CTL
Package: isobuilder
Version: ${ver}
Architecture: amd64
Maintainer: ISO Builder contributors <noreply@invalid>
Depends: libgtk-3-0t64 | libgtk-3-0, libwebkit2gtk-4.1-0, xorriso, squashfs-tools, python3, python3-yaml, gpgv, curl, git, qemu-system-x86, ovmf, sassc, libglib2.0-dev-bin, libxml2-utils, util-linux
Section: utils
Priority: optional
Description: Remaster a stock Ubuntu Desktop ISO into a themed audio workstation ISO
 Desktop wizard and CLI. Builds run locally with root (sudo) for the chroot.
CTL
mkdir -p "$out"
dpkg-deb --root-owner-group --build "$root" "$out/isobuilder_${ver}_amd64.deb"
