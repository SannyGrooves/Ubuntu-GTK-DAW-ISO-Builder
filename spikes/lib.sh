#!/usr/bin/env bash
# Shared helpers for the Phase 0 feasibility spike. Not product code.
# Progress lines use the engine format STAGE|STATUS|message (section 3).

: "${SPIKE_WORK:=${HOME}/.cache/isobuilder/spike}"   # ext4, never /mnt/c (section 4)
: "${SPIKE_ISO:?set SPIKE_ISO to the stock Ubuntu Desktop ISO}"
: "${SPIKE_SUMS:=$(dirname "${SPIKE_ISO}")/SHA256SUMS}"
: "${SPIKE_UPSTREAM:=${SPIKE_WORK}/upstream}"
export SPIKE_WORK SPIKE_ISO SPIKE_SUMS SPIKE_UPSTREAM

# shellcheck disable=SC2034 # used by the scripts that source this file
ISO_TREE="${SPIKE_WORK}/iso-tree"     # extracted ISO without the big squashfs layers
# shellcheck disable=SC2034
ROOT="${SPIKE_WORK}/root"             # merged minimal + standard layer (customized)
# shellcheck disable=SC2034
LIVE="${SPIKE_WORK}/live"             # extracted live layer (kept separate)
OUT="${SPIKE_WORK}/out"
REPORT="${SPIKE_WORK}/report"
mkdir -p "${SPIKE_WORK}" "${OUT}" "${REPORT}"

progress() { printf '%s|%s|%s\n' "$1" "$2" "$3"; }
die() { progress "${STAGE:-spike}" failed "$*"; exit 1; }

# Wall time and peak disk use of the work tree, appended to the report.
timed() {
  local name="$1"; shift
  local start end
  start=$(date +%s)
  "$@"
  end=$(date +%s)
  printf '%s seconds=%s work_disk=%s\n' "${name}" "$((end - start))" \
    "$(du -sh "${SPIKE_WORK}" 2>/dev/null | cut -f1)" >> "${REPORT}/timings.txt"
}
