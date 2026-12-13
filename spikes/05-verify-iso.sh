#!/usr/bin/env bash
# Spike step 05: check the source ISO before every use (S38): size, SHA-256 against the
# SHA256SUMS file beside it, and the OpenPGP signature on SHA256SUMS (ubuntu-keyring).
set -euo pipefail
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
STAGE=verify-iso

name=$(basename "${SPIKE_ISO}")
progress "${STAGE}" running "${name}"
expected=$(awk -v n="*${name}" '$2==n || $2==substr(n,2) {print $1}' "${SPIKE_SUMS}")
[ -n "${expected}" ] || die "${name} is not listed in ${SPIKE_SUMS}"
actual=$(sha256sum "${SPIKE_ISO}" | cut -d' ' -f1)
[ "${actual}" = "${expected}" ] || die "SHA-256 mismatch: expected ${expected}, got ${actual}"
size=$(stat -c %s "${SPIKE_ISO}")
printf 'iso=%s size=%s sha256=%s\n' "${name}" "${size}" "${actual}" > "${REPORT}/iso-verify.txt"

if [ -f "${SPIKE_SUMS}.gpg" ]; then
  if gpgv --keyring /usr/share/keyrings/ubuntu-archive-keyring.gpg \
      "${SPIKE_SUMS}.gpg" "${SPIKE_SUMS}" >> "${REPORT}/iso-verify.txt" 2>&1; then
    echo "signature=good" >> "${REPORT}/iso-verify.txt"
  else
    die "bad or unverifiable signature on ${SPIKE_SUMS}"
  fi
else
  echo "signature=not run (no ${SPIKE_SUMS}.gpg)" >> "${REPORT}/iso-verify.txt"
fi
progress "${STAGE}" passed "sha256 ${actual}"
