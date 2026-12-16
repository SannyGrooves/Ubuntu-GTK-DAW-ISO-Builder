#!/usr/bin/env bash
# Install what the ISO Builder Linux app needs, in a WSL2 distro or on any Ubuntu 24.04 / 26.04.
#
#   sudo scripts/wsl/setup.sh [--dry-run] [--runtime-only]
#
# Default: the run-time packages (the ISO and theme tools the engine calls, QEMU and OVMF for the
# boot test, GTK and WebKitGTK for the window) plus what building the app from source needs
# (a Go toolchain, a C compiler, the GTK and WebKitGTK development files).
# --runtime-only: only the run-time packages, for a machine that installs the .deb or AppImage.
# --dry-run: print what would be installed and change nothing. It needs no root.
#
# From Windows you do not need a sudo password: scripts/wsl/Setup-WslApp.ps1 runs this script as
# root through wsl.exe.
set -euo pipefail

dry=0
runtime_only=0
for arg in "$@"; do
  case "${arg}" in
    --dry-run) dry=1 ;;
    --runtime-only) runtime_only=1 ;;
    -h | --help) sed -n '2,15p' "$0"; exit 0 ;;
    *) echo "unknown option: ${arg}" >&2; exit 2 ;;
  esac
done

command -v apt-get >/dev/null || { echo "this script needs apt (Ubuntu or Debian)" >&2; exit 1; }

# pick NAME...: the first package name that exists in the archive (names differ per release).
pick() {
  for p in "$@"; do
    if apt-cache show "${p}" >/dev/null 2>&1; then echo "${p}"; return 0; fi
  done
  return 1
}

installed() { dpkg-query -W -f '${Status}' "$1" 2>/dev/null | grep -q '^install ok installed'; }

runtime=(xorriso squashfs-tools python3 python3-yaml gpgv ubuntu-keyring curl git sassc
  libglib2.0-dev-bin libxml2-utils util-linux qemu-system-x86 ovmf sudo xdg-utils)
unresolved=()
gtk=$(pick libgtk-3-0t64 libgtk-3-0) || { gtk=""; unresolved+=("libgtk-3-0t64 | libgtk-3-0"); }
webkit=$(pick libwebkit2gtk-4.1-0) || { webkit=""; unresolved+=("libwebkit2gtk-4.1-0"); }
[ -n "${gtk}" ] && runtime+=("${gtk}")
[ -n "${webkit}" ] && runtime+=("${webkit}")

want=("${runtime[@]}")
if [ "${runtime_only}" -eq 0 ]; then
  want+=(golang-go build-essential pkg-config)
  for p in libgtk-3-dev libwebkit2gtk-4.1-dev; do
    if apt-cache show "${p}" >/dev/null 2>&1; then want+=("${p}"); else unresolved+=("${p}"); fi
  done
fi

missing=()
for p in "${want[@]}"; do installed "${p}" || missing+=("${p}"); done

echo "Distribution: $(. /etc/os-release && echo "${PRETTY_NAME}")"
if [ "${#unresolved[@]}" -gt 0 ]; then
  echo "Not in this release's archive (check 'apt-cache policy' and your sources): ${unresolved[*]}" >&2
fi
if [ "${#missing[@]}" -eq 0 ]; then
  echo "Nothing to install: every package is already present."
else
  echo "To install (${#missing[@]}): ${missing[*]}"
fi
if [ "${runtime_only}" -eq 0 ]; then
  echo "Go: the distribution's golang-go starts the build; go.mod asks for $(awk '/^go /{print $2}' "$(dirname "$0")/../../go.mod" 2>/dev/null || echo 'a newer Go'), which Go fetches itself on the first build (GOTOOLCHAIN=auto, verified by the Go checksum database)."
fi
[ "${dry}" -eq 1 ] && { echo "Dry run: nothing changed."; exit 0; }
[ "${#missing[@]}" -eq 0 ] && exit 0

if [ "$(id -u)" -ne 0 ]; then
  echo "Run this script as root: sudo $0 $*" >&2
  echo "On WSL2 from Windows: scripts\\wsl\\Setup-WslApp.ps1 -Yes (no password needed)." >&2
  exit 1
fi
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y --no-install-recommends "${missing[@]}"
echo "Done. Next: scripts/wsl/install.sh (builds the app and installs it for your user)."
