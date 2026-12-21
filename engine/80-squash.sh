#!/usr/bin/env bash
# Squash the merged root and the live layer, link the standard layer to the merged one (Cubic's
# layout), drop the language and variant layers listed by the layout (D-030), rewrite
# install-sources.yaml to one source in its own form, regenerate casper/SHA256SUMS and drop its signature (SC10).
STAGE=squash
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
C="${ISO_TREE}/casper"
need_layout
base=$(lget layers.base); standard=$(lget layers.standard); live=$(lget layers.live)
comp=$(jget legacy.options.compression); comp=${comp:-zstd}
bs=$(jget legacy.options.blockSize); bs=${bs:-128K}
# Drop the language layers and the extra layer families (enhanced-secureboot): the installer
# would copy them unchanged over our root (SC10). The layout lists their exact files.
dropped=0
while IFS= read -r f; do
  [ -n "${f}" ] || continue
  rm -f "${C}/${f}"; dropped=$((dropped + 1))
done < <(lget drop_files)
rm -f "${C}/${base}.squashfs" "${C}/${standard}.squashfs" "${C}/${live}.squashfs"
progress running "mksquashfs root (${comp}, ${bs})"
mksquashfs "${ROOT}" "${C}/${base}.squashfs" -comp "${comp}" -b "${bs}" -xattrs -noappend -no-progress -quiet || die "mksquashfs root failed"
ln -s "${base}.squashfs" "${C}/${standard}.squashfs"
progress running "mksquashfs live layer"
mksquashfs "${LIVE}" "${C}/${live}.squashfs" -comp "${comp}" -b "${bs}" -xattrs -noappend -no-progress -quiet || die "mksquashfs live failed"
[ -f "${C}/install-sources.yaml.orig" ] && cp "${C}/install-sources.yaml.orig" "${C}/install-sources.yaml"
msg=$(python3 -I "${ENGINE_DIR}/lib/install_sources.py" "${C}/install-sources.yaml" "$(cat "${STATE}/root-size")" \
  "${standard}.squashfs" "$(lget install_sources_form)") || die "install-sources.yaml rewrite failed"
mv -f "${C}/install-sources.yaml.orig" "${REPORT}/install-sources.yaml.orig"
rm -f "${C}/SHA256SUMS.gpg"
if [ -f "${C}/SHA256SUMS" ]; then
  ( cd "${C}" && sha256sum "${base}.squashfs" "${standard}.squashfs" "${live}.squashfs" | sed 's/  / */' > SHA256SUMS )
fi
progress passed "layers written; ${dropped} language and variant files dropped; ${msg}"
