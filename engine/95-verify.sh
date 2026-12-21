#!/usr/bin/env bash
# Structure checks on the built ISO that need Linux tools. Each check is passed, failed or
# not run, never assumed (rule 6). Writes report/verify-structure.json.
STAGE=verify
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
out=$(jget output_iso --required)
need_layout
base=$(lget layers.base); standard=$(lget layers.standard); live=$(lget layers.live)
[ -f "${out}" ] || die "no ISO at ${out}"
res="${REPORT}/verify-structure.txt"; : > "${res}"
check() { printf '%s|%s|%s\n' "$1" "$2" "$3" >> "${res}"; }
# expect ID PASS-MSG FAIL-MSG COMMAND...: passed when the command succeeds.
expect() { local id="$1" ok="$2" bad="$3"; shift 3; if "$@"; then check "${id}" passed "${ok}"; else check "${id}" failed "${bad}"; fi; }
sumok() { (cd "$(dirname "${out}")" && sha256sum -c "$(basename "${out}").sha256" >/dev/null 2>&1); }
expect iso-sha256 "matches .sha256" "sha256 file does not match" sumok
src=$(xorriso -indev "${ISO}" -report_el_torito as_mkisofs 2>/dev/null | grep -vE '^-V |interval:|^-append_partition|-partition_offset|^-c ' | sort)
new=$(xorriso -indev "${out}" -report_el_torito as_mkisofs 2>/dev/null | grep -vE '^-V |interval:|^-append_partition|-partition_offset|^-c ' | sort)
if [ "${src}" = "${new}" ]; then check boot-structure passed "El Torito and system area match the source ISO"; else
  diff <(printf '%s\n' "${src}") <(printf '%s\n' "${new}") > "${REPORT}/boot-structure.diff" || true
  check boot-structure failed "boot setup differs from the source ISO (see boot-structure.diff)"; fi
label=$(xorriso -indev "${out}" -pvd_info 2>/dev/null | sed -n 's/^Volume Id\s*:\s*//p')
expect volume-label "${label}" "label is '${label}'" test "${label}" = "$(jget os.iso_label)"
listing=$(xorriso -indev "${out}" -find /casper -type f 2>/dev/null; xorriso -indev "${out}" -find /casper -type l 2>/dev/null)
for f in vmlinuz initrd "${base}.squashfs" "${standard}.squashfs" "${live}.squashfs" install-sources.yaml; do
  expect "file-${f}" present missing grep -q "/casper/${f}'" <<< "${listing}"
done
nosig() { ! grep -q 'SHA256SUMS.gpg' <<< "${listing}"; }
expect no-stale-signature "signature removed (ISO no longer Canonical-signed)" "SHA256SUMS.gpg still present" nosig
expect install-sources "one source, merged layer, no variants" "unexpected install-sources.yaml" python3 -I -c 'import sys,yaml; d=yaml.safe_load(open(sys.argv[1])); s=d if isinstance(d,list) else d["sources"]; sys.exit(0 if len(s)==1 and s[0]["path"]==sys.argv[2] and not s[0].get("variations") else 1)' "${ISO_TREE}/casper/install-sources.yaml" "${standard}.squashfs"
# No language or variant layer of the source may ship: the installer would copy it unchanged.
stale=$(lget drop_files | while IFS= read -r f; do [ -n "${f}" ] && grep -q "/casper/${f}'" <<< "${listing}" && printf '%s ' "${f}"; done || true)
expect no-stale-layers "no language or variant layers of the source left" "source layers still on the ISO: ${stale}" test -z "${stale}"
md5ok() { (cd "${ISO_TREE}" && md5sum -c --quiet md5sum.txt >/dev/null 2>&1); }
expect md5sum "md5sum.txt matches the tree" "md5sum.txt mismatch" md5ok
# No other vendor's logo as the start-here icon (30-theme.sh replaces WhiteSur's).
if [ ! -d "${ROOT}/usr/share/icons" ]; then
  check neutral-start-here "not run" "the build root is not there to read"
elif ! compgen -G "${ROOT}/usr/share/icons/WhiteSur*" >/dev/null; then
  check neutral-start-here info "no WhiteSur icon theme in the image"
else
  vendor=$(find "${ROOT}/usr/share/icons" -path '*/WhiteSur*' \( -name start-here.svg -o -name start-here-symbolic.svg \) \
    -exec grep -L isobuilder-neutral-start-here {} + 2>/dev/null | sed "s|^${ROOT}||" | head -5 | tr '\n' ' ')
  expect neutral-start-here "start-here icons are the neutral grid" "start-here icons not replaced: ${vendor}" test -z "${vendor}"
fi
size=$(stat -c %s "${out}")
check size info "${size} bytes; single-layer DVD 4700000000, dual-layer 8500000000"
if grep -q '|failed|' "${res}"; then progress failed "$(grep -c '|failed|' "${res}") structure check(s) failed"; exit 1; fi
progress passed "$(grep -c '|passed|' "${res}") structure checks passed"
