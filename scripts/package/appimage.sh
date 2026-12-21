#!/usr/bin/env bash
# Build isobuilder-<version>-x86_64.AppImage (Phase 13, S34). appimagetool is a pinned input:
# set APPIMAGETOOL_URL to a tagged release asset and APPIMAGETOOL_SHA256 to its checksum
# (repository variables in CI). Without both, the step fails instead of using a moving build.
# Usage: appimage.sh <version> <bin-dir> <out-dir>
set -euo pipefail
ver="$1" bin="$2" out="$3"
: "${APPIMAGETOOL_URL:?set APPIMAGETOOL_URL to a tagged appimagetool release asset (pinned input rule)}"
: "${APPIMAGETOOL_SHA256:?set APPIMAGETOOL_SHA256 for the pinned appimagetool}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
curl -fsSL --retry 4 -o "$work/appimagetool" "$APPIMAGETOOL_URL"
echo "${APPIMAGETOOL_SHA256}  $work/appimagetool" | sha256sum -c -
chmod +x "$work/appimagetool"
app="$work/isobuilder.AppDir"
install -Dm755 "$bin/isobuilder" "$app/usr/bin/isobuilder"
install -Dm755 "$bin/isobuilder-cli" "$app/usr/bin/isobuilder-cli"
install -Dm644 "$(dirname "$0")/isobuilder.desktop" "$app/isobuilder.desktop"
install -Dm644 "$(dirname "$0")/isobuilder.svg" "$app/isobuilder.svg"
if [ -f "$bin/THIRD_PARTY_NOTICES.txt" ]; then
  install -Dm644 "$bin/THIRD_PARTY_NOTICES.txt" "$app/usr/share/doc/isobuilder/THIRD_PARTY_NOTICES.txt"
fi
# shellcheck disable=SC2016 # the AppRun script expands these at run time
printf '#!/bin/sh\nexec "$(dirname "$(readlink -f "$0")")/usr/bin/isobuilder" "$@"\n' > "$app/AppRun"
chmod +x "$app/AppRun"
mkdir -p "$out"
ARCH=x86_64 "$work/appimagetool" "$app" "$out/isobuilder-${ver}-x86_64.AppImage"
