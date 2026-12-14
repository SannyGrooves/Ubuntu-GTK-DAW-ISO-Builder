#!/usr/bin/env bash
# Squash the merged root and the live layer, link minimal.standard to the merged layer (Cubic's
# layout), drop the language layers, rewrite install-sources.yaml to one source in its own form,
# regenerate casper/SHA256SUMS and drop its signature (SC10).
STAGE=squash
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
C="${ISO_TREE}/casper"
comp=$(jget legacy.options.compression); comp=${comp:-zstd}
bs=$(jget legacy.options.blockSize); bs=${bs:-128K}
find "${C}" -regextype posix-extended -regex '.*/minimal(\.standard)?\.([a-z][a-z]|no-languages)\.(squashfs|manifest|size)' -delete
rm -f "${C}/minimal.squashfs" "${C}/minimal.standard.squashfs" "${C}/minimal.standard.live.squashfs"
progress running "mksquashfs root (${comp}, ${bs})"
mksquashfs "${ROOT}" "${C}/minimal.squashfs" -comp "${comp}" -b "${bs}" -xattrs -noappend -no-progress -quiet || die "mksquashfs root failed"
ln -s minimal.squashfs "${C}/minimal.standard.squashfs"
progress running "mksquashfs live layer"
mksquashfs "${LIVE}" "${C}/minimal.standard.live.squashfs" -comp "${comp}" -b "${bs}" -xattrs -noappend -no-progress -quiet || die "mksquashfs live failed"
[ -f "${C}/install-sources.yaml.orig" ] && cp "${C}/install-sources.yaml.orig" "${C}/install-sources.yaml"
msg=$(python3 -I "${ENGINE_DIR}/lib/install_sources.py" "${C}/install-sources.yaml" "$(cat "${STATE}/root-size")") || die "install-sources.yaml rewrite failed"
mv -f "${C}/install-sources.yaml.orig" "${REPORT}/install-sources.yaml.orig"
rm -f "${C}/SHA256SUMS.gpg"
if [ -f "${C}/SHA256SUMS" ]; then
  ( cd "${C}" && sha256sum minimal.squashfs minimal.standard.squashfs minimal.standard.live.squashfs | sed 's/  / */' > SHA256SUMS )
fi
progress passed "layers written; ${msg}"
