#!/usr/bin/env bash
# Read the source ISO with xorriso (no loop mount, S27) and write analysis.json: release, suite,
# GNOME Shell version, the boot setup (U1, U2) and the release profile "layout" (v2 U3, D-030).
STAGE=analyze
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
[ -r "${ISO}" ] || die "cannot read ${ISO}"
peek="${WORK}/peek"
rm -rf "${peek}"; mkdir -p "${peek}/.disk" "${peek}/casper"
progress running "boot reports"
xorriso -indev "${ISO}" -report_el_torito as_mkisofs 2>/dev/null > "${REPORT}/el_torito.txt" || die "xorriso cannot read the ISO"
xorriso -indev "${ISO}" -report_system_area as_mkisofs 2>/dev/null > "${REPORT}/system_area.txt"
xorriso -indev "${ISO}" -pvd_info 2>/dev/null > "${REPORT}/pvd_info.txt"
xorriso -indev "${ISO}" -find / \( -type f -or -type l \) 2>/dev/null > "${peek}/files.txt"
# The layer names come from the layout's shape check; an unknown stack stops here (D-030).
names=$(python3 -I "${ENGINE_DIR}/lib/analyze.py" layers "${peek}" 2>"${peek}/layers.err") || die "$(cat "${peek}/layers.err")"
mapfile -t core <<< "${names}"
base=${core[0]}; live=${core[2]}
args=(-extract /.disk/info "${peek}/.disk/info" -extract /casper/install-sources.yaml "${peek}/casper/install-sources.yaml")
for m in "${core[@]}" filesystem; do
  if grep -qx "'/casper/${m}.manifest'" "${peek}/files.txt"; then args+=(-extract "/casper/${m}.manifest" "${peek}/casper/${m}.manifest"); fi
done
# Packed sizes of the files in /casper and of the ISO itself, for the disk plan.
xorriso -indev "${ISO}" -find /casper -type f -exec lsdl 2>/dev/null > "${peek}/casper-ls.txt" || true
stat -L -c %s "${ISO}" > "${peek}/iso-bytes"
xorriso -osirrox on -indev "${ISO}" "${args[@]}" 2>/dev/null || die "cannot extract the ISO's small files"
# The kernel config (CONFIG_PREEMPT_DYNAMIC for preempt=full) is in the live layer on 24.04 and
# in the base layer on 26.04; the layout records which. The layers fetched here are kept for
# 10-extract.sh.
mkdir -p "${WORK}/layers"
: > "${peek}/kernel-config"; : > "${peek}/kernel-config-layer"
for layer in "${live}" "${base}"; do
  progress running "kernel config from the ${layer} layer"
  xorriso -osirrox on -indev "${ISO}" -extract "/casper/${layer}.squashfs" "${WORK}/layers/${layer}.squashfs" 2>/dev/null \
    || die "cannot extract the ${layer} layer"
  cfg=$(unsquashfs -l "${WORK}/layers/${layer}.squashfs" 2>/dev/null | sed -n 's|^squashfs-root/\(boot/config-.*\)$|\1|p' | head -1)
  if [ -n "${cfg}" ]; then
    unsquashfs -cat "${WORK}/layers/${layer}.squashfs" "${cfg}" > "${peek}/kernel-config" 2>/dev/null || true
    printf '%s' "${layer}" > "${peek}/kernel-config-layer"
    break
  fi
done
# Unpacked size of each core layer for the disk plan (v2 U7, D-042), read from the squashfs
# directory tables (no unpacking). Layers not fetched above are fetched here; 10-extract.sh reuses them.
for layer in "${core[@]}"; do
  if [ ! -s "${WORK}/layers/${layer}.squashfs" ]; then
    xorriso -osirrox on -indev "${ISO}" -extract "/casper/${layer}.squashfs" "${WORK}/layers/${layer}.squashfs" 2>/dev/null \
      || die "cannot extract the ${layer} layer"
  fi
  unsquashfs -lls "${WORK}/layers/${layer}.squashfs" 2>/dev/null | python3 -I "${ENGINE_DIR}/lib/analyze.py" unpacked \
    > "${peek}/casper/${layer}.unpacked" || die "cannot list the ${layer} layer"
done
python3 -I "${ENGINE_DIR}/lib/analyze.py" facts "${peek}" > "${REPORT}/layout-facts.json"
# Unknown layouts and releases outside internal/release stop here with "unknown ISO layout".
python3 -I "${ENGINE_DIR}/lib/analyze.py" iso "${peek}" "${REPORT}" > "${REPORT}/analysis.json" 2>"${peek}/iso.err" \
  || die "$(cat "${peek}/iso.err")"
release=$(python3 -I "${ENGINE_DIR}/lib/jget.py" "${REPORT}/analysis.json" release)
shell=$(python3 -I "${ENGINE_DIR}/lib/jget.py" "${REPORT}/analysis.json" gnome_shell_major)
progress passed "Ubuntu ${release}, GNOME Shell ${shell}, layout $(python3 -I "${ENGINE_DIR}/lib/jget.py" "${REPORT}/analysis.json" layout.shape)"
