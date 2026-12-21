#!/usr/bin/env bash
# Plain chroot with explicit binds and a policy-rc.d that blocks service starts. No
# systemd-nspawn, so it works in WSL2 without systemd (P0-02). Idempotent.
STAGE=chroot-up
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
[ -x "${ROOT}/bin/sh" ] || die "no extracted root at ${ROOT}; run 10-extract.sh"
need_layout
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
# Some releases (26.04) ship an apt source for the installer medium (file:///cdrom) in the root;
# the ISO is not mounted in the chroot, so apt-get update fails on it. The layout lists them
# (analyze.py root mode); park them for the build and put them back in chroot-down (D-022, D-030).
while IFS= read -r rel; do
  [ -n "${rel}" ] || continue
  if [ -f "${ROOT}/${rel}" ]; then mv "${ROOT}/${rel}" "${ROOT}/${rel}.isobuilder-parked"; fi
done < <(lget park_apt_sources)
# The stock ubuntu.sources already lists the three locked suites plus <suite>-backports (C1-5);
# check the locked ones are there rather than rewriting the file.
suite=$(jget source.suite --required)
srcs="${ROOT}/etc/apt/sources.list.d/ubuntu.sources"
if [ -f "${srcs}" ]; then
  for s in "${suite}" "${suite}-updates" "${suite}-security"; do
    sed -n 's/^Suites://p' "${srcs}" | tr ' ' '\n' | grep -qx "${s}" || die "ubuntu.sources lacks ${s}"
  done
fi
# Point the chroot's Ubuntu sources at one archive state for the build (D-031): the apt snapshot
# from the recipe (snapshot.ubuntu.com), or, for a recipe without one, old-releases.ubuntu.com once
# archive.ubuntu.com no longer serves an interim suite (D-027). Each file is kept as
# *.isobuilder-orig and put back in chroot-down, so the shipped image keeps Ubuntu's own sources.
redirect_sources() {
  local f
  for f in "${ROOT}"/etc/apt/sources.list.d/*.sources "${ROOT}"/etc/apt/sources.list.d/*.list "${ROOT}/etc/apt/sources.list"; do
    [ -f "${f}" ] || continue
    grep -Eq '(archive|security)\.ubuntu\.com' "${f}" || continue
    [ -e "${f}.isobuilder-orig" ] || cp -p "${f}" "${f}.isobuilder-orig"
    cp -p "${f}.isobuilder-orig" "${f}"
    sed -i -E "s#https?://([a-z]{2}\.)?archive\.ubuntu\.com/ubuntu/?#$1#g; s#https?://security\.ubuntu\.com/ubuntu/?#$1#g" "${f}"
  done
}
snapshot=$(jget packages.snapshot)
archive_has() { curl -fsI --max-time 30 "http://archive.ubuntu.com/ubuntu/dists/${1}/Release" > /dev/null 2>&1; }
old_has() { curl -fsI --max-time 30 "http://old-releases.ubuntu.com/ubuntu/dists/${1}/Release" > /dev/null 2>&1; }
if [ -n "${snapshot}" ]; then
  url=$(jget packages.snapshot_url --required)
  for s in "${suite}" "${suite}-updates" "${suite}-security"; do
    curl -fsI --max-time 60 "${url}/dists/${s}/InRelease" > /dev/null 2>&1 \
      || die "the apt snapshot ${snapshot} has no ${s} (${url}); pick another snapshot time on the summary page"
  done
  progress running "apt snapshot ${snapshot} for the build"
  redirect_sources "${url}/"
elif ! archive_has "${suite}"; then
  old_has "${suite}" || die "neither archive.ubuntu.com nor old-releases.ubuntu.com serves ${suite}"
  progress running "archive.ubuntu.com no longer serves ${suite}; using old-releases.ubuntu.com for this build"
  redirect_sources "http://old-releases.ubuntu.com/ubuntu/"
fi
progress running "apt-get update"
in_chroot apt-get update -q > "${REPORT}/apt-update.txt" 2>&1 || { tail -5 "${REPORT}/apt-update.txt"; die "apt-get update failed in the chroot"; }
progress passed "binds up"
