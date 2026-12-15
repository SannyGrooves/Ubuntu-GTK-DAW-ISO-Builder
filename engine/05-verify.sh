#!/usr/bin/env bash
# Verify the source ISO: size, SHA-256 against SHA256SUMS, and the SHA256SUMS signature with
# gpgv and Ubuntu's archive keyring (S38). A missing signature is reported, never passed.
STAGE=verify-source
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
sums=$(jget source.sums)
[ -n "${sums}" ] || sums="$(dirname "${ISO}")/SHA256SUMS"
[ -r "${sums}" ] || die "SHA256SUMS not found next to the ISO (${sums}); download it from the same release folder"
name=$(basename "${ISO}")
# A SHA256SUMS saved on Windows ends its lines in CR LF; without the sub the file name never matches.
want=$(awk -v n="${name}" '{sub(/\r$/, ""); f=$2; sub(/^\*/, "", f); if (f == n) print $1}' "${sums}")
[ -n "${want}" ] || die "${name} is not listed in ${sums}"
progress running "SHA-256 of ${name}"
got=$(sha256_of "${ISO}")
[ "${got}" = "${want}" ] || die "SHA-256 mismatch: the ISO is incomplete or not the file SHA256SUMS describes"
sig=not-run
keyring=/usr/share/keyrings/ubuntu-archive-keyring.gpg
cdkeyring=/usr/share/keyrings/ubuntu-cloudimage-keyring.gpg
if [ -r "${sums}.gpg" ] && command -v gpgv >/dev/null; then
  for k in "${keyring}" /usr/share/keyrings/ubuntu-cdimage-keyring.gpg "${cdkeyring}"; do
    [ -r "${k}" ] || continue
    if gpgv --keyring "${k}" "${sums}.gpg" "${sums}" 2>"${REPORT}/gpgv.txt"; then sig=passed; break; else sig=failed; fi
  done
fi
printf '{"sha256":"%s","signature":"%s"}\n' "${got}" "${sig}" > "${REPORT}/iso-verify.json"
[ "${sig}" != failed ] || die "SHA256SUMS.gpg does not verify with Ubuntu's keyrings"
progress passed "sha256 ok, signature ${sig}"
