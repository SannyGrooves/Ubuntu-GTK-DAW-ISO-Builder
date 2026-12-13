#!/usr/bin/env bash
# Runs the Phase 0 spike end to end on a Linux build environment (native or WSL2), as root.
# Usage: SPIKE_ISO=/path/ubuntu-24.04.5.1-desktop-amd64.iso [SPIKE_WORK=~/.cache/isobuilder/spike] ./run-all.sh
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=lib.sh
. "${here}/lib.sh"
timed verify  "${here}/05-verify-iso.sh"
timed extract "${here}/10-analyze-extract.sh"
timed fetch   "${here}/15-fetch-pinned.sh"
timed customize "${here}/20-customize.sh"
timed rebuild "${here}/25-rebuild-iso.sh"
rc=0
timed boot-bios "${here}/30-boot-test.sh" bios || rc=1
timed boot-uefi "${here}/30-boot-test.sh" uefi || rc=1
"${here}/40-theme-check.sh" || rc=1
echo "spike|$([ "${rc}" -eq 0 ] && echo passed || echo failed)|report in ${REPORT}"
exit "${rc}"
