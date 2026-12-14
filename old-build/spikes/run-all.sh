#!/usr/bin/env bash
# Run the whole Phase 0 spike and collect the evidence in spike-report.txt.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
export REPORT="${REPORT:-$PWD/spike-report.txt}"
: > "$REPORT"
echo "spike started $(date -u +%Y-%m-%dT%H:%M:%SZ) on $(uname -sr)" | tee -a "$REPORT"
[ "${SKIP_SETUP:-0}" = 1 ] || bash "$HERE/00-setup-build-env.sh"
export PATH="$HOME/.local/bin:$PATH"
bash "$HERE/10-build-image.sh"
bash "$HERE/40-theme-check.sh"
bash "$HERE/20-make-iso.sh"
bash "$HERE/30-boot-test.sh"
echo "spike finished $(date -u +%Y-%m-%dT%H:%M:%SZ)" | tee -a "$REPORT"
