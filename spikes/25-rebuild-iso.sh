#!/usr/bin/env bash
# Spike step 25 (engine 60-manifest.sh, 65-live-layer.sh, 70-boot.sh, 80-squash.sh, 90-iso.sh):
# fix the live layer, squash, rewrite install-sources.yaml to one source (SC10), regenerate
# checksums, and rebuild the hybrid ISO by replaying the source ISO's own boot setup (U2).
set -euo pipefail
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
here=$(cd "$(dirname "$0")" && pwd)
: "${SPIKE_COMP:=zstd}"                 # section 2 default; level decided in Phase 5
: "${SPIKE_TEST_CONSOLE:=1}"            # test ISO only: kernel messages on the serial port
: "${SPIKE_OUT_ISO:=${OUT}/spike-24.04-whitesur.iso}"
C="${ISO_TREE}/casper"

STAGE=live-layer
progress "${STAGE}" running "rebuild shadowed files"
python3 -I "${here}/live_layer.py" "${ROOT}" "${LIVE}" "${SPIKE_WORK}/base-dpkg-status"
tmp=$(mktemp -d)
cp -a "${ROOT}/usr/share/glib-2.0/schemas/." "${tmp}/"
find "${LIVE}/usr/share/glib-2.0/schemas" -maxdepth 1 \( -name '*.xml' -o -name '*.override' \) -exec cp -a {} "${tmp}/" \;
glib-compile-schemas --strict --targetdir="${LIVE}/usr/share/glib-2.0/schemas" "${tmp}"
rm -rf "${tmp}"
if [ "${SPIKE_TEST_CONSOLE}" = 1 ]; then
  # Test-only marker unit (never in a product ISO): prints the effective defaults and the
  # display-manager state to the serial console so the headless boot test can read them.
  install -D -m 0755 "${here}/spike-check.sh" "${LIVE}/usr/local/sbin/isobuilder-spike-check"
  mkdir -p "${LIVE}/etc/systemd/system"
  cat > "${LIVE}/etc/systemd/system/isobuilder-spike-check.service" <<'UNIT'
[Unit]
Description=ISO Builder spike check (test ISO only)
After=graphical.target
[Service]
Type=oneshot
ExecStart=/usr/local/sbin/isobuilder-spike-check
StandardOutput=tty
TTYPath=/dev/ttyS0
[Install]
WantedBy=graphical.target
UNIT
  mkdir -p "${LIVE}/etc/systemd/system/graphical.target.wants"
  ln -sf ../isobuilder-spike-check.service "${LIVE}/etc/systemd/system/graphical.target.wants/isobuilder-spike-check.service"
fi
progress "${STAGE}" passed "live layer updated"

STAGE=manifest
dpkg-query --admindir="${ROOT}/var/lib/dpkg" -W > "${C}/minimal.manifest"
cp "${C}/minimal.manifest" "${C}/minimal.standard.manifest"
dpkg-query --admindir="${LIVE}/var/lib/dpkg" -W > "${C}/minimal.standard.live.manifest"
cp "${C}/minimal.standard.live.manifest" "${C}/filesystem.manifest"
root_size=$(du -sx --block-size=1 "${ROOT}" | cut -f1)
live_size=$(du -sx --block-size=1 "${LIVE}" | cut -f1)
printf '%s' "${root_size}" > "${C}/minimal.size"
printf '%s' "${root_size}" > "${C}/minimal.standard.size"
printf '%s' "${live_size}" > "${C}/minimal.standard.live.size"
printf '%s' "$((root_size + live_size))" > "${C}/filesystem.size"
progress "${STAGE}" passed "root ${root_size} bytes, live ${live_size} bytes"

STAGE=squash
# Language layers (minimal[.standard].<lang>) carry their own dpkg status and compiled schemas
# and would shadow the customization after install; the single merged source drops them (SC10).
find "${C}" -regextype posix-extended -regex '.*/minimal(\.standard)?\.(de|en|es|fr|it|pt|ru|zh|no-languages)\.(squashfs|manifest|size)' -delete
rm -f "${C}/minimal.squashfs" "${C}/minimal.standard.squashfs" "${C}/minimal.standard.live.squashfs"
progress "${STAGE}" running "mksquashfs root (${SPIKE_COMP})"
timed squash-root mksquashfs "${ROOT}" "${C}/minimal.squashfs" -comp "${SPIKE_COMP}" -xattrs -noappend -no-progress -quiet
ln -s minimal.squashfs "${C}/minimal.standard.squashfs"   # Cubic's layout: standard -> merged
progress "${STAGE}" running "mksquashfs live layer"
timed squash-live mksquashfs "${LIVE}" "${C}/minimal.standard.live.squashfs" -comp "${SPIKE_COMP}" -xattrs -noappend -no-progress -quiet
progress "${STAGE}" passed "layers written"

STAGE=install-sources
python3 -I "${here}/install_sources.py" "${C}/install-sources.yaml" "${root_size}"
mv "${C}/install-sources.yaml.orig" "${REPORT}/install-sources.yaml.orig"
rm -f "${C}/SHA256SUMS.gpg"      # cannot be recreated: the ISO is no longer Canonical-signed (SC10)
( cd "${C}" && sha256sum minimal.squashfs minimal.standard.squashfs minimal.standard.live.squashfs \
  | sed 's/  / */' > SHA256SUMS )   # sha256sum reads through the standard -> merged symlink
progress "${STAGE}" passed "one source, SHA256SUMS regenerated, .gpg dropped"

STAGE=boot
if [ "${SPIKE_TEST_CONSOLE}" = 1 ]; then
  for cfg in "${ISO_TREE}/boot/grub/grub.cfg" "${ISO_TREE}/boot/grub/loopback.cfg"; do
    sed -i 's|^\(\s*linux\s\+/casper/vmlinuz\b.*\)--- quiet splash|\1--- console=tty0 console=ttyS0,115200|' "${cfg}"
  done
fi
grep -n 'linux' "${ISO_TREE}/boot/grub/grub.cfg" > "${REPORT}/grub-kernel-lines.txt"
progress "${STAGE}" passed "kernel lines recorded"

STAGE=iso
( cd "${ISO_TREE}" && find . -type f ! -name md5sum.txt ! -name boot.catalog -print0 | sort -z \
  | xargs -0 md5sum > "${SPIKE_WORK}/md5sum.txt.new" )
mv "${SPIKE_WORK}/md5sum.txt.new" "${ISO_TREE}/md5sum.txt"
# Replay the source ISO's El Torito and system-area setup exactly (U2). The report references
# the source ISO for the MBR template and the EFI partition image, so it must stay readable.
mapfile -t opts < <(xorriso -indev "${SPIKE_ISO}" -report_el_torito as_mkisofs 2>/dev/null)
cmd="xorriso -as mkisofs -r -iso-level 3 ${opts[*]} -o '${SPIKE_OUT_ISO}' '${ISO_TREE}'"
echo "${cmd}" > "${REPORT}/xorriso-cmd.txt"
timed xorriso bash -c "${cmd}" 2> "${REPORT}/xorriso.log"
sha256sum "${SPIKE_OUT_ISO}" | tee "${SPIKE_OUT_ISO}.sha256"
xorriso -indev "${SPIKE_OUT_ISO}" -report_el_torito as_mkisofs 2>/dev/null > "${REPORT}/out-el_torito.txt"
progress "${STAGE}" passed "$(stat -c %s "${SPIKE_OUT_ISO}") bytes"
