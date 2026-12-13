#!/usr/bin/env bash
# Spike step 20 (engine 20-chroot-up.sh, 30-theme.sh, 59-chroot-down.sh): in a plain chroot with
# explicit binds and a policy-rc.d (no systemd-nspawn, works in WSL2 without systemd), install
# the theme stack (section 7) and one apt package, then purge the theme build dependencies.
set -euo pipefail
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
here=$(cd "$(dirname "$0")" && pwd)
STAGE=chroot-up
: "${SPIKE_OS_ID:=isobuilder}"
: "${SPIKE_APT_PACKAGE:=pipewire-jack}"

[ "$(id -u)" -eq 0 ] || die "the chroot needs root (U3); run with sudo"

chroot_down() {
  local m
  # Unmount binds before anything is removed (section 12), deepest first.
  for m in run dev/pts dev proc sys; do
    if mountpoint -q "${ROOT}/${m}"; then umount -l "${ROOT}/${m}" || true; fi
  done
  rm -f "${ROOT}/usr/sbin/policy-rc.d"
  if [ -e "${ROOT}/etc/resolv.conf.isobuilder" ] || [ -L "${ROOT}/etc/resolv.conf.isobuilder" ]; then
    rm -f "${ROOT}/etc/resolv.conf"; mv "${ROOT}/etc/resolv.conf.isobuilder" "${ROOT}/etc/resolv.conf"
  fi
  rm -rf "${ROOT}/tmp/isobuilder"
  progress chroot-down passed "binds released"
}
trap chroot_down EXIT

mount --bind /dev "${ROOT}/dev"
mount --bind /dev/pts "${ROOT}/dev/pts"
mount -t proc proc "${ROOT}/proc"
mount -t sysfs sysfs "${ROOT}/sys"
mount -t tmpfs tmpfs "${ROOT}/run"
mv "${ROOT}/etc/resolv.conf" "${ROOT}/etc/resolv.conf.isobuilder"
cp -L /etc/resolv.conf "${ROOT}/etc/resolv.conf"
printf '#!/bin/sh\nexit 101\n' > "${ROOT}/usr/sbin/policy-rc.d"; chmod 755 "${ROOT}/usr/sbin/policy-rc.d"
mkdir -p "${ROOT}/tmp/isobuilder"
cp -a "${SPIKE_UPSTREAM}/WhiteSur-gtk-theme" "${SPIKE_UPSTREAM}/WhiteSur-icon-theme" \
      "${SPIKE_UPSTREAM}/WhiteSur-cursors" "${SPIKE_UPSTREAM}/blur-my-shell@aunetx.shell-extension.zip" \
      "${ROOT}/tmp/isobuilder/"
cp "${here}/chroot-theme.sh" "${ROOT}/tmp/isobuilder/"
cp /etc/ssl/certs/ca-certificates.crt "${ROOT}/tmp/isobuilder/host-ca.crt" 2>/dev/null || true
progress "${STAGE}" passed "binds up"

STAGE=customize
# Proxy settings pass through only if the build environment needs them; no secrets are written.
chroot "${ROOT}" /usr/bin/env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin HOME=/root USER=root LOGNAME=root LANG=C.UTF-8 \
  DEBIAN_FRONTEND=noninteractive OS_ID="${SPIKE_OS_ID}" APT_PACKAGE="${SPIKE_APT_PACKAGE}" \
  http_proxy="${http_proxy:-}" https_proxy="${https_proxy:-}" \
  /bin/bash /tmp/isobuilder/chroot-theme.sh 2>&1 | tee "${REPORT}/chroot-theme.log"
cp "${ROOT}/var/log/isobuilder-theme.json" "${REPORT}/theme-install.json"
progress "${STAGE}" passed "theme stack installed"
