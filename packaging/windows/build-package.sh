#!/usr/bin/env bash
# Builds the Windows app package: WhiteSur-ISO-builder.exe (desktop wizard), isobuilder-cli.exe,
# Build-Iso.ps1, README.md, FEATURES.md, the wizard screenshots and SHA-256 checksums, zipped.
#
#   packaging/windows/build-package.sh [version]
#
# Runs on Linux (cross-compile, no cgo needed: Wails uses WebView2 through pure Go on Windows)
# or in Git Bash on Windows. Needs Go (version from go.mod) and zip.

set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$root"

version="${1:-$(git describe --tags --always --dirty 2>/dev/null || echo 0.1.0-dev)}"
version="${version#v}"
commit="$(git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)"
app="WhiteSur-ISO-builder.exe"
name="WhiteSur-ISO-builder-${version}-windows-x64"
out="dist/${name}"
winres_version="v0.3.3"

rm -rf "$out" "dist/${name}.zip"
mkdir -p "$out/screenshots"

# Icon, version info and the GUI manifest (DPI awareness, common controls v6) for the app.
# The .syso is picked up by go build for windows/amd64 only and removed again afterwards.
syso="$root/rsrc_windows_amd64.syso"
trap 'rm -f "$syso"' EXIT
numeric="$(printf '%s' "$version" | grep -oE '^[0-9]+(\.[0-9]+){0,3}' || true)"
numeric="${numeric:-0.0.0}"
go run "github.com/tc-hib/go-winres@${winres_version}" simply \
  --arch amd64 --out "$root/rsrc" --manifest gui \
  --icon packaging/windows/isobuilder-256.png \
  --product-name "WhiteSur ISO Builder" --file-description "WhiteSur ISO Builder" \
  --original-filename "$app" \
  --product-version "$numeric" --file-version "$numeric"

ld="-s -w -X isobuilder/internal/version.Version=${version} -X isobuilder/internal/version.Commit=${commit}"
export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
go build -trimpath -tags desktop,production -ldflags "-H windowsgui ${ld}" -o "$out/$app" .
rm -f "$syso"
go build -trimpath -ldflags "${ld}" -o "$out/isobuilder-cli.exe" ./cmd/isobuilder-cli
unset GOOS GOARCH CGO_ENABLED

cp Build-Iso.ps1 "$out/"
cp packaging/windows/README.md "$out/README.md"
cp packaging/windows/FEATURES.md "$out/FEATURES.md"
cp docs/licences.md "$out/LICENCES.md"
go run ./scripts/package/notices -goos windows -o "$out/THIRD_PARTY_NOTICES.txt"
cp marketing/screenshots/*.png "$out/screenshots/"

(cd "$out" && sha256sum "$app" isobuilder-cli.exe Build-Iso.ps1 > SHA256SUMS.txt)
(cd dist && zip -qr "${name}.zip" "${name}")
(cd dist && sha256sum "${name}.zip" > "${name}.zip.sha256")

echo "package: dist/${name}.zip"
cat "$out/SHA256SUMS.txt"
