#!/usr/bin/env bash
# Build ISO Builder from this source tree and install it for the current user. No root needed.
#
#   scripts/wsl/install.sh [--uninstall]
#
# Installs, under $PREFIX (default ~/.local):
#   bin/isobuilder       the desktop app (GTK + WebKitGTK; under WSL2 it opens through WSLg)
#   bin/isobuilder-cli   the command line
#   share/applications/isobuilder.desktop, share/icons/hicolor/...  the menu entry and icons
# Inside WSL2 the entry appears in the Windows Start menu through WSLg.
#
# Run scripts/wsl/setup.sh first if the build tools or the GTK and WebKitGTK development files
# are missing; this script checks for them and says so.
set -euo pipefail

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
prefix=${PREFIX:-${HOME}/.local}
bin="${prefix}/bin"
apps="${prefix}/share/applications"
icons="${prefix}/share/icons/hicolor"

if [ "${1:-}" = "--uninstall" ]; then
  rm -f "${bin}/isobuilder" "${bin}/isobuilder-cli" "${apps}/isobuilder.desktop" \
    "${icons}/scalable/apps/isobuilder.svg" "${icons}/256x256/apps/isobuilder.png"
  command -v update-desktop-database >/dev/null && update-desktop-database "${apps}" 2>/dev/null || true
  echo "Removed ISO Builder from ${prefix}."
  exit 0
fi

die() { echo "error: $*" >&2; exit 1; }

case "${repo}" in
  /mnt/[a-z]/*) echo "warning: ${repo} is on a Windows drive. Builds there are slow and the file modes are wrong; clone into your Linux home instead." >&2 ;;
esac
[ "$(id -u)" -ne 0 ] || die "run this as your normal user, not root (the app is installed in your home)"

missing=()
command -v go >/dev/null || missing+=("go (apt: golang-go)")
command -v gcc >/dev/null || missing+=("gcc (apt: build-essential)")
command -v pkg-config >/dev/null || missing+=("pkg-config")
if command -v pkg-config >/dev/null; then
  pkg-config --exists gtk+-3.0 || missing+=("GTK 3 development files (apt: libgtk-3-dev)")
  pkg-config --exists webkit2gtk-4.1 || missing+=("WebKitGTK 4.1 development files (apt: libwebkit2gtk-4.1-dev)")
fi
if [ "${#missing[@]}" -gt 0 ]; then
  printf 'missing: %s\n' "${missing[@]}" >&2
  die "run scripts/wsl/setup.sh first (sudo, or scripts\\wsl\\Setup-WslApp.ps1 from Windows)"
fi

cd "${repo}"
ver=$(git describe --tags --always --dirty 2>/dev/null || echo "dev")
commit=$(git rev-parse --short=12 HEAD 2>/dev/null || echo "unknown")
ld="-X isobuilder/internal/version.Version=${ver#v} -X isobuilder/internal/version.Commit=${commit}"

# A zip unpacked from Windows leaves a "<name>:Zone.Identifier" marker file next to every file. Go refuses
# to embed a folder that holds one ("invalid name"), and the app embeds frontend/app. The markers are
# Windows metadata and are not ours to delete, so build from a clean copy in the cache instead.
src="${repo}"
if [ -n "$(find . -name '*:Zone.Identifier' -print -quit)" ]; then
  src="${XDG_CACHE_HOME:-${HOME}/.cache}/isobuilder-build/src"
  echo "Found Windows Zone.Identifier files in the tree; building from a clean copy in ${src}."
  rm -rf "${src}"
  mkdir -p "${src}"
  tar --exclude='*:Zone.Identifier' --exclude='./.git' --exclude='./old-build' --exclude='./marketing' \
    --exclude='*.whl' -cf - . | tar -C "${src}" -xf -
fi
cd "${src}"

mkdir -p "${bin}" "${apps}" "${icons}/scalable/apps" "${icons}/256x256/apps"
echo "Building the app (the first build downloads the Go toolchain that go.mod asks for)..."
go build -trimpath -tags desktop,production,webkit2_41 -ldflags "${ld}" -o "${bin}/isobuilder" .
echo "Building the command line..."
go build -trimpath -ldflags "${ld}" -o "${bin}/isobuilder-cli" ./cmd/isobuilder-cli

install -m 0644 scripts/package/isobuilder.svg "${icons}/scalable/apps/isobuilder.svg"
install -m 0644 scripts/package/isobuilder-256.png "${icons}/256x256/apps/isobuilder.png"
# The menu entry points at the absolute binary and icon: ~/.local/bin is often not on the PATH
# that a Start menu launch sees.
sed -e "s|^Exec=.*|Exec=${bin}/isobuilder|" -e "s|^Icon=.*|Icon=${icons}/256x256/apps/isobuilder.png|" \
  scripts/package/isobuilder.desktop > "${apps}/isobuilder.desktop"
chmod 0644 "${apps}/isobuilder.desktop"
command -v update-desktop-database >/dev/null && update-desktop-database "${apps}" 2>/dev/null || true

echo
echo "Installed ISO Builder ${ver} in ${prefix}."
case ":${PATH}:" in *":${bin}:"*) ;; *) echo "Add ${bin} to your PATH to run 'isobuilder' and 'isobuilder-cli' from a terminal." ;; esac
echo "Check the machine:  ${bin}/isobuilder-cli preflight"
echo "Open the app:       ${bin}/isobuilder   (or the ISO Builder entry in the Start menu under WSL2)"
