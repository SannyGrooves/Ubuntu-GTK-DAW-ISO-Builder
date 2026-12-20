#!/usr/bin/env bash
# Read the source ISO with xorriso (no loop mount, S27) and write analysis.json: release, suite,
# layers, GNOME Shell version, install-sources form and the boot setup (U1, U2).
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
args=(-extract /.disk/info "${peek}/.disk/info" -extract /casper/install-sources.yaml "${peek}/casper/install-sources.yaml")
for m in minimal.manifest minimal.standard.manifest minimal.standard.live.manifest filesystem.manifest; do
  if grep -qx "'/casper/${m}'" "${peek}/files.txt"; then args+=(-extract "/casper/${m}" "${peek}/casper/${m}"); fi
done
xorriso -osirrox on -indev "${ISO}" "${args[@]}" 2>/dev/null || die "cannot extract the ISO's small files"
# The kernel config is in the live layer on 24.04 (U4) and in the minimal layer on 26.04; read
# it for CONFIG_PREEMPT_DYNAMIC (preempt=full). The layers fetched here are kept for 10-extract.sh.
mkdir -p "${WORK}/layers"
: > "${peek}/kernel-config"
for layer in minimal.standard.live minimal; do
  progress running "kernel config from the ${layer} layer"
  xorriso -osirrox on -indev "${ISO}" -extract "/casper/${layer}.squashfs" "${WORK}/layers/${layer}.squashfs" 2>/dev/null \
    || die "cannot extract the ${layer} layer"
  cfg=$(unsquashfs -l "${WORK}/layers/${layer}.squashfs" 2>/dev/null | sed -n 's|^squashfs-root/\(boot/config-.*\)$|\1|p' | head -1)
  if [ -n "${cfg}" ]; then
    unsquashfs -cat "${WORK}/layers/${layer}.squashfs" "${cfg}" > "${peek}/kernel-config" 2>/dev/null || true
    break
  fi
done
python3 -I "${ENGINE_DIR}/lib/analyze.py" iso "${peek}" "${REPORT}" > "${REPORT}/analysis.json"
release=$(python3 -I "${ENGINE_DIR}/lib/jget.py" "${REPORT}/analysis.json" release)
shell=$(python3 -I "${ENGINE_DIR}/lib/jget.py" "${REPORT}/analysis.json" gnome_shell_major)
# The accepted releases are internal/release (D-027); internal/release/release_test.go checks this list.
case "${release}" in
  24.04|24.10|25.04|25.10|26.04|26.10) ;;
  *) die "Ubuntu '${release}' is not supported (24.04 to 26.10: LTS and interim releases only)" ;;
esac
grep -q 'minimal.standard.live' "${peek}/files.txt" || die "unexpected layer layout: no minimal.standard.live.squashfs"
progress passed "Ubuntu ${release}, GNOME Shell ${shell}"
