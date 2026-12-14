#!/usr/bin/env bash
# Legacy-hardware profile (section 9): zram package; the adaptive-effects script and the zram
# configuration are overlay files. Boot parity is kept by 90-iso.sh (U2).
STAGE=legacy
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
binds_up || die "chroot is not up"
mapfile -t pk < <(jget legacy.packages)
if [ "${#pk[@]}" -gt 0 ]; then
  progress running "packages: ${pk[*]}"
  apt_safe_install --no-install-recommends -- "${pk[@]}"
fi
progress passed "legacy profile packages installed"
