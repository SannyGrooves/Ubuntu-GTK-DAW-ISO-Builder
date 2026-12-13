#!/usr/bin/env bash
# Spike step 15: fetch every theme source pinned (rule 4, section 7 "Recipe"):
# git init + fetch --depth=1 <sha> + checkout FETCH_HEAD; never a branch; zips by sha256.
set -euo pipefail
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
# shellcheck source=pins.env
. "$(dirname "$0")/pins.env"
STAGE=fetch
mkdir -p "${SPIKE_UPSTREAM}"

fetch_commit() { # dir url sha
  local dir="${SPIKE_UPSTREAM}/$1"
  if [ -d "${dir}/.git" ] && [ "$(git -C "${dir}" rev-parse HEAD)" = "$3" ]; then
    progress "${STAGE}" passed "$1 cached at $3"; return
  fi
  rm -rf "${dir}"; git init -q "${dir}"
  git -C "${dir}" fetch -q --depth=1 "$2" "$3"
  git -C "${dir}" checkout -q FETCH_HEAD
  [ "$(git -C "${dir}" rev-parse HEAD)" = "$3" ] || die "$1: HEAD is not $3"
  progress "${STAGE}" passed "$1 at $3"
}
fetch_commit WhiteSur-gtk-theme "${WHITESUR_GTK_URL}" "${WHITESUR_GTK_SHA}"
fetch_commit WhiteSur-icon-theme "${WHITESUR_ICON_URL}" "${WHITESUR_ICON_SHA}"
fetch_commit WhiteSur-cursors "${WHITESUR_CURSORS_URL}" "${WHITESUR_CURSORS_SHA}"

zip="${SPIKE_UPSTREAM}/blur-my-shell@aunetx.shell-extension.zip"
[ -f "${zip}" ] || curl -fsSL -o "${zip}" "${BLUR_MY_SHELL_URL}"
echo "${BLUR_MY_SHELL_SHA256}  ${zip}" | sha256sum -c --quiet - || die "Blur my Shell sha256 mismatch"
progress "${STAGE}" passed "blur-my-shell ${BLUR_MY_SHELL_TAG} sha256 ok"
