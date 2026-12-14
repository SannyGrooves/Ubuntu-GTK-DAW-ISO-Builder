#!/usr/bin/env bash
# Rebuild the hybrid ISO by replaying the source ISO's own El Torito and system-area setup
# (xorriso -report_el_torito as_mkisofs, U2), with our volume label (at most 32 characters).
STAGE=iso
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
label=$(jget os.iso_label --required)
[ "${#label}" -le 32 ] || die "volume label longer than 32 characters"
out=$(jget output_iso --required)
mkdir -p "$(dirname "${out}")"
( cd "${ISO_TREE}" && find . -type f ! -name md5sum.txt ! -name boot.catalog ! -name '*.isobuilder-orig' -print0 | sort -z \
  | xargs -0 md5sum > "${WORK}/md5sum.txt.new" )
mv "${WORK}/md5sum.txt.new" "${ISO_TREE}/md5sum.txt"
find "${ISO_TREE}" -name '*.isobuilder-orig' -exec mv {} "${STATE}/" \;
mapfile -t opts < <(xorriso -indev "${ISO}" -report_el_torito as_mkisofs 2>/dev/null)
[ "${#opts[@]}" -gt 0 ] || die "no boot report from the source ISO"
# The report is one option per line with shell quoting; replace the -V value with our label.
script="${WORK}/xorriso-cmd.sh"
{
  printf 'exec xorriso -as mkisofs -r -iso-level 3 \\\n'
  for o in "${opts[@]}"; do
    case "${o}" in
      "-V "*) printf "  -V '%s' \\\\\n" "${label}" ;;
      *) printf '  %s \\\n' "${o}" ;;
    esac
  done
  printf "  -o '%s' '%s'\n" "${out}" "${ISO_TREE}"
} > "${script}"
cp "${script}" "${REPORT}/xorriso-cmd.txt"
progress running "xorriso"
rm -f "${out}"
bash "${script}" 2> "${REPORT}/xorriso.log" || { tail -5 "${REPORT}/xorriso.log"; die "xorriso failed"; }
( cd "$(dirname "${out}")" && sha256sum "$(basename "${out}")" > "$(basename "${out}").sha256" )
for f in grub.cfg loopback.cfg; do
  [ -f "${STATE}/${f}.isobuilder-orig" ] && mv "${STATE}/${f}.isobuilder-orig" "${ISO_TREE}/boot/grub/${f}.isobuilder-orig"
done
progress passed "$(stat -c %s "${out}") bytes, sha256 $(cut -d' ' -f1 "${out}.sha256")"
