#!/usr/bin/env bash
# Release every bind under the root before anything is removed (section 12). Runs on success,
# failure and cancel; safe to run twice. Fails if a mount is left, so no cleanup can delete
# through a bind-mounted /dev, /proc or /sys.
STAGE=chroot-down
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
[ -d "${ROOT}" ] || { progress passed "no root"; exit 0; }
rootreal=$(readlink -f "${ROOT}")
for _ in 1 2 3; do
  mapfile -t mounts < <(awk -v r="${rootreal}/" 'index($2, r) == 1 {print $2}' /proc/mounts | sort -r)
  [ "${#mounts[@]}" -gt 0 ] || break
  for m in "${mounts[@]}"; do umount "${m}" 2>/dev/null || umount -l "${m}" || true; done
done
left=$(awk -v r="${rootreal}/" 'index($2, r) == 1 {print $2}' /proc/mounts)
[ -z "${left}" ] || die "still mounted: ${left}"
rm -f "${ROOT}/usr/sbin/policy-rc.d" "${ROOT}/etc/apt/apt.conf.d/00isobuilder-proxy"
if [ -e "${ROOT}/etc/resolv.conf.isobuilder" ] || [ -L "${ROOT}/etc/resolv.conf.isobuilder" ]; then
  rm -f "${ROOT}/etc/resolv.conf"
  mv "${ROOT}/etc/resolv.conf.isobuilder" "${ROOT}/etc/resolv.conf"
fi
for f in "${ROOT}"/etc/apt/sources.list.d/*.isobuilder-parked; do
  if [ -f "${f}" ]; then mv "${f}" "${f%.isobuilder-parked}"; fi
done
for f in "${ROOT}"/etc/apt/sources.list.d/*.isobuilder-orig "${ROOT}/etc/apt/sources.list.isobuilder-orig"; do
  if [ -f "${f}" ]; then mv "${f}" "${f%.isobuilder-orig}"; fi
done
rm -rf "${ROOT}/tmp/isobuilder" "${ROOT}/root/.cache"
if [ "${ISOBUILDER_FINAL:-1}" = 1 ] && [ -d "${ROOT}/var/lib/apt/lists" ]; then
  rm -rf "${ROOT}/var/cache/apt/archives/"*.deb "${ROOT}/var/lib/apt/lists/"*
fi
progress passed "binds released"
