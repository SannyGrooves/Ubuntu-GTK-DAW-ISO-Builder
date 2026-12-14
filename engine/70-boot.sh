#!/usr/bin/env bash
# Kernel parameters in the ISO boot menu (grub.cfg and loopback.cfg), before '---' so they apply
# to the live session; the installed system gets them from /etc/default/grub.d (section 8).
# Every source entry is kept, including safe graphics (section 9).
STAGE=boot
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
mapfile -t params < <(jget kernel_params)
for cfg in "${ISO_TREE}/boot/grub/grub.cfg" "${ISO_TREE}/boot/grub/loopback.cfg"; do
  [ -f "${cfg}" ] || continue
  [ -f "${cfg}.isobuilder-orig" ] || cp -p "${cfg}" "${cfg}.isobuilder-orig"
  cp -p "${cfg}.isobuilder-orig" "${cfg}"
  if [ "${#params[@]}" -gt 0 ]; then
    p="${params[*]}"
    sed -i "s|^\(\s*linux\s\+/casper/vmlinuz\b.*\)\s---|\1 ${p} ---|" "${cfg}"
    grep -q " ${p} ---" "${cfg}" || die "could not add kernel parameters to $(basename "${cfg}")"
  fi
  rm -f "${cfg}.isobuilder-orig.keep"
done
grep -n 'linux' "${ISO_TREE}/boot/grub/grub.cfg" > "${REPORT}/grub-kernel-lines.txt"
progress passed "kernel parameters: ${params[*]:-none}"
