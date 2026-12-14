#!/usr/bin/env bash
# Audio workstation profile (section 8). The generated files (limits, sysctl, grub.d, PipeWire,
# rtirq, units) are installed with the other overlay files in 58-apps.sh; this step installs
# packages and rtcqs. Sources per item: docs/audio-tuning.md.
STAGE=audio
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
[ "$(jget audio.enabled)" = true ] || { progress passed "audio profile off"; exit 0; }
binds_up || die "chroot is not up"
mapfile -t pk < <(jget audio.packages)
progress running "packages: ${pk[*]}"
apt_safe_install --no-install-recommends -- "${pk[@]}"
if [ -f "${CACHE}/rtcqs.tar.gz" ]; then
  progress running "rtcqs"
  dest="${ROOT}/usr/lib/${OS_ID}/rtcqs"
  rm -rf "${dest}"; mkdir -p "${dest}"
  tmp=$(mktemp -d)
  tar -xzf "${CACHE}/rtcqs.tar.gz" -C "${tmp}"
  cp -r "${tmp}"/rtcqs-*/src/rtcqs "${dest}/"
  cp "${tmp}"/rtcqs-*/LICENSE "${dest}/LICENSE"
  rm -rf "${tmp}"
  # The command-line checker only: rtcqs's GUI needs FreeSimpleGUI, which Ubuntu does not ship.
  cat > "${ROOT}/usr/local/bin/rtcqs" <<WRAP
#!/bin/sh
PYTHONPATH=/usr/lib/${OS_ID}/rtcqs exec python3 -c 'from rtcqs.rtcqs import main; main()' "\$@"
WRAP
  chmod 755 "${ROOT}/usr/local/bin/rtcqs"
  in_chroot /usr/local/bin/rtcqs --help >/dev/null 2>&1 || in_chroot python3 -c "import sys; sys.path.insert(0, '/usr/lib/${OS_ID}/rtcqs'); import rtcqs.rtcqs" \
    || die "rtcqs does not import in the image"
fi
progress passed "audio packages installed"
