#!/usr/bin/env bash
# Phase 0 spike: install the build tools inside the build environment (WSL2 distro or Linux host).
# Sources: S2 (Vib install), S23 (rootless Podman), S27/S28 (xorriso, squashfs-tools), S29 (QEMU).
set -euo pipefail
REPORT="${REPORT:-$PWD/spike-report.txt}"
VIB_VER="${VIB_VER:-v1.1.0}"

sudo apt-get update
sudo apt-get install -y podman uidmap slirp4netns fuse-overlayfs \
  squashfs-tools xorriso mtools dosfstools qemu-system-x86 ovmf \
  git curl python3 time rsync

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
curl -fsSL -o "$tmp/vib-amd64" "https://github.com/Vanilla-OS/Vib/releases/download/${VIB_VER}/vib-amd64"
curl -fsSL -o "$tmp/plugins-amd64.tar.gz" "https://github.com/Vanilla-OS/Vib/releases/download/${VIB_VER}/plugins-amd64.tar.gz"
{
  echo "== vib ${VIB_VER} checksums (record these as pins) =="
  (cd "$tmp" && sha256sum vib-amd64 plugins-amd64.tar.gz)
} | tee -a "$REPORT"

mkdir -p "$HOME/.local/bin"
install -m755 "$tmp/vib-amd64" "$HOME/.local/bin/vib"
sudo mkdir -p /usr/share/vib/plugins
sudo tar -xf "$tmp/plugins-amd64.tar.gz" -C /usr/share/vib/plugins --strip-components=2

{
  echo "== tool versions =="
  "$HOME/.local/bin/vib" --version 2>&1 || "$HOME/.local/bin/vib" version 2>&1 || true
  podman --version
  echo "rootless: $(podman info --format '{{.Host.Security.Rootless}}')"
  mksquashfs -version | head -n1
  xorriso -version 2>&1 | head -n1
  qemu-system-x86_64 --version | head -n1
  echo "kvm: $( [ -w /dev/kvm ] && echo writable || echo 'not available' )"
} | tee -a "$REPORT"
