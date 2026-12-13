#!/usr/bin/env bash
# yabridge (released 5.1.1 only, SC6) system-wide; the iLok first-login script is an overlay
# file (SC7: experimental, PACE's installer is never bundled).
STAGE=yabridge-ilok
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
if [ "$(jget wine.options.yabridge)" = true ]; then
  [ -f "${CACHE}/yabridge.tar.gz" ] || die "yabridge not fetched"
  tmp=$(mktemp -d)
  tar -xzf "${CACHE}/yabridge.tar.gz" -C "${tmp}"
  src="${tmp}/yabridge"
  [ -x "${src}/yabridgectl" ] || die "unexpected yabridge archive layout"
  # Packaged layout: binaries in /usr/bin, plugin libraries in /usr/lib (yabridge README).
  for f in "${src}"/yabridgectl "${src}"/yabridge-host*; do install -m 0755 "${f}" "${ROOT}/usr/bin/"; done
  for f in "${src}"/*.so; do install -m 0644 "${f}" "${ROOT}/usr/lib/"; done
  mkdir -p "${ROOT}/usr/share/doc/${OS_ID}-yabridge"
  printf 'yabridge %s, GPL-3.0-or-later. Source: https://github.com/robbert-vdh/yabridge\n' "$(jget wine.yabridge_version)" \
    > "${ROOT}/usr/share/doc/${OS_ID}-yabridge/README"
  rm -rf "${tmp}"
  progress running "yabridge installed"
fi
progress passed "done"
