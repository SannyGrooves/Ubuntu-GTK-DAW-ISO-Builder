#!/usr/bin/env bash
# Plain chroot with explicit binds and a policy-rc.d that blocks service starts. No
# systemd-nspawn, so it works in WSL2 without systemd (P0-02). Idempotent.
STAGE=chroot-up
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
[ -x "${ROOT}/bin/sh" ] || die "no extracted root at ${ROOT}; run 10-extract.sh"
mountpoint -q "${ROOT}/dev" || mount --bind /dev "${ROOT}/dev"
mountpoint -q "${ROOT}/dev/pts" || mount --bind /dev/pts "${ROOT}/dev/pts"
mountpoint -q "${ROOT}/proc" || mount -t proc proc "${ROOT}/proc"
mountpoint -q "${ROOT}/sys" || mount -t sysfs sysfs "${ROOT}/sys"
mountpoint -q "${ROOT}/run" || mount -t tmpfs tmpfs "${ROOT}/run"
if [ ! -e "${ROOT}/etc/resolv.conf.isobuilder" ] && [ ! -L "${ROOT}/etc/resolv.conf.isobuilder" ]; then
  mv "${ROOT}/etc/resolv.conf" "${ROOT}/etc/resolv.conf.isobuilder"
fi
cp -L /etc/resolv.conf "${ROOT}/etc/resolv.conf"
printf '#!/bin/sh\nexit 101\n' > "${ROOT}/usr/sbin/policy-rc.d"
chmod 755 "${ROOT}/usr/sbin/policy-rc.d"
if [ -n "${http_proxy:-}" ]; then
  printf 'Acquire::http::Proxy "%s";\nAcquire::https::Proxy "%s";\n' "${http_proxy}" "${https_proxy:-${http_proxy}}" \
    > "${ROOT}/etc/apt/apt.conf.d/00isobuilder-proxy"
fi
# 26.04 ships a cdrom.sources (file:///cdrom) in the root for the installer; the ISO is not
# mounted in the chroot, so apt-get update fails on it. Park it for the build and put it back
# in chroot-down unchanged (D-022).
for f in "${ROOT}"/etc/apt/sources.list.d/*.sources "${ROOT}"/etc/apt/sources.list.d/*.list; do
  [ -f "${f}" ] || continue
  if grep -Eq '(file:/+cdrom|cdrom:)' "${f}"; then mv "${f}" "${f}.isobuilder-parked"; fi
done
# The stock ubuntu.sources already lists the three locked suites plus <suite>-backports (C1-5);
# check the locked ones are there rather than rewriting the file.
suite=$(jget source.suite --required)
srcs="${ROOT}/etc/apt/sources.list.d/ubuntu.sources"
if [ -f "${srcs}" ]; then
  for s in "${suite}" "${suite}-updates" "${suite}-security"; do
    sed -n 's/^Suites://p' "${srcs}" | tr ' ' '\n' | grep -qx "${s}" || die "ubuntu.sources lacks ${s}"
  done
fi
progress running "apt-get update"
in_chroot apt-get update -q > "${REPORT}/apt-update.txt" 2>&1 || { tail -5 "${REPORT}/apt-update.txt"; die "apt-get update failed in the chroot"; }
progress passed "binds up"
