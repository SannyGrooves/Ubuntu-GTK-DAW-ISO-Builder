#!/usr/bin/env bash
# Rebuilds engine/vendor/ext-rounded-corners*.zip from the pinned commits (internal/theme/pins.json).
# Rounded Window Corners Reborn is written in TypeScript; the build host has no Node, so the
# compiled extension is vendored and its sha256 pinned. Its upstream "just build" steps are:
# npm install, tsc, copy resources and non-TypeScript files. Needs git, node/npm and python3.
#
#   scripts/vendor/build-rounded-corners.sh
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
out="${here}/../../engine/vendor"
work=$(mktemp -d)
trap 'rm -rf "${work}"' EXIT
build() { # <pin id> <commit>
  local id=$1 commit=$2 src="${work}/$1"
  git init -q "${src}"
  git -C "${src}" fetch -q --depth=1 https://github.com/flexagoon/rounded-window-corners "${commit}"
  git -C "${src}" checkout -q FETCH_HEAD
  ( cd "${src}" && npm ci --ignore-scripts --no-audit --no-fund > /dev/null && npx tsc --outDir _build )
  cp -r "${src}/resources/." "${src}/_build/"
  ( cd "${src}/src" && find . -type f ! -name '*.ts' -printf '%P\n' ) | while read -r f; do
    mkdir -p "${src}/_build/$(dirname "${f}")"; cp "${src}/src/${f}" "${src}/_build/${f}"
  done
  cp "${src}/LICENSE" "${src}/_build/"
  python3 -I "${here}/detzip.py" "${src}/_build" "${out}/${id}.zip"
  sha256sum "${out}/${id}.zip"
}
build ext-rounded-corners-46 f484422fc4d263d46a3e78bd8ed495b3d933528f
build ext-rounded-corners 0543f167cda02f2a013ae7d614a990d241e2352c
