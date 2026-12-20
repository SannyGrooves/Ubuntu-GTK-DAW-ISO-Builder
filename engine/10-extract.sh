#!/usr/bin/env bash
# Extract the ISO tree without the squashfs layers (xorriso -osirrox, no loop mount), unsquash
# the base and standard layers into one root with overlay-whiteout handling, and keep the live
# layer separate (cubic-analysis, U1, U6, P0-03). Layer names come from the layout (D-030).
STAGE=extract
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
need_layout
base=$(lget layers.base); standard=$(lget layers.standard); live=$(lget layers.live)
if mountpoint -q "${ROOT}/proc" 2>/dev/null || grep -q " ${ROOT}/" /proc/mounts; then
  die "binds are still mounted under ${ROOT}; run 59-chroot-down.sh first"
fi
rm -rf "${ISO_TREE}" "${ROOT}" "${LIVE}" "${WORK}/layers/standard" "${WORK}/layers/${standard}.squashfs"
mkdir -p "${ISO_TREE}" "${WORK}/layers"
strip_quotes() { sed "s/^'//; s/'$//"; }
xorriso -indev "${ISO}" -find / -type d 2>/dev/null | strip_quotes > "${WORK}/iso-dirs.txt"
xorriso -indev "${ISO}" -find / \( -type f -or -type l \) -not -wholename '/casper/*.squashfs' 2>/dev/null \
  | strip_quotes > "${WORK}/iso-files.txt"
while IFS= read -r d; do mkdir -p "${ISO_TREE}${d}"; done < "${WORK}/iso-dirs.txt"
args=()
while IFS= read -r f; do args+=(-extract "$f" "${ISO_TREE}$f"); done < "${WORK}/iso-files.txt"
progress running "ISO tree"
xorriso -osirrox on -indev "${ISO}" "${args[@]}" 2>/dev/null || die "xorriso extract failed"
chmod -R u+w "${ISO_TREE}"
for layer in "${base}" "${standard}" "${live}"; do
  # 00-analyze.sh keeps the layers it read the kernel config from; reuse them if complete.
  if [ "${layer}" != "${standard}" ] && [ -s "${WORK}/layers/${layer}.squashfs" ] \
     && unsquashfs -s "${WORK}/layers/${layer}.squashfs" >/dev/null 2>&1; then continue; fi
  progress running "extract ${layer}.squashfs"
  xorriso -osirrox on -indev "${ISO}" -extract "/casper/${layer}.squashfs" "${WORK}/layers/${layer}.squashfs" 2>/dev/null \
    || die "missing layer ${layer}.squashfs"
done
progress running "unsquashfs ${base}"
unsquashfs -q -no-progress -d "${ROOT}" "${WORK}/layers/${base}.squashfs"
unsquashfs -q -no-progress -d "${WORK}/layers/standard" "${WORK}/layers/${standard}.squashfs"
if [ "$(jget legacy.options.lean)" = true ]; then
  # Lean build (section 9): keep Ubuntu's own "Default installation" (the minimal layer) and
  # leave out what the standard ("Extended selection") layer adds. The standard layer's dpkg
  # status is still the base the live layer was built on, so 65-live-layer.sh diffs against it.
  progress running "lean: ${base} layer only, ${standard} layer left out"
  mkdir -p "${STATE}"
  cp -a "${WORK}/layers/standard/var/lib/dpkg/status" "${STATE}/base-dpkg-status"
  printf 'lean build: standard layer not merged\n' > "${REPORT}/merge.txt"
else
  progress running "merge ${standard}"
  python3 -I "${ENGINE_DIR}/lib/merge_layer.py" "${ROOT}" "${WORK}/layers/standard" > "${REPORT}/merge.txt"
  cp -a "${ROOT}/var/lib/dpkg/status" "${STATE}/base-dpkg-status"
fi
rm -rf "${WORK}/layers/standard"
progress running "unsquashfs live layer (kept separate)"
unsquashfs -q -no-progress -d "${LIVE}" "${WORK}/layers/${live}.squashfs"
rm -rf "${WORK}/layers"
python3 -I "${ENGINE_DIR}/lib/analyze.py" root "${REPORT}/analysis.json" "${ROOT}" "${LIVE}"
progress passed "root $(du -sh "${ROOT}" | cut -f1), live $(du -sh "${LIVE}" | cut -f1)"
