#!/usr/bin/env bash
# Spike step 00: install the build tools on an Ubuntu 24.04 build environment
# (native Linux or a WSL2 distro). This list becomes the preflight package list (section 4).
set -euo pipefail
pkgs=(xorriso squashfs-tools rsync mtools zstd gpg ubuntu-keyring
      qemu-system-x86 ovmf seabios shellcheck python3 initramfs-tools-core git curl)
if [ "$(id -u)" -ne 0 ]; then SUDO=sudo; else SUDO=; fi
${SUDO} apt-get update
DEBIAN_FRONTEND=noninteractive ${SUDO} apt-get install -y "${pkgs[@]}"
echo "setup|passed|${pkgs[*]}"
