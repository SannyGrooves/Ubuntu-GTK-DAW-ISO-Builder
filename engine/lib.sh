#!/usr/bin/env bash
# Shared engine helpers (brief section 3). Every script: set -euo pipefail, idempotent, LF,
# ShellCheck-clean, no prompts, one JSON input, progress lines STAGE|STATUS|message.
set -euo pipefail
INPUT="${1:?usage: $0 <build.json>}"
ENGINE_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
export LC_ALL=C.UTF-8

progress() { printf '%s|%s|%s\n' "${STAGE:-engine}" "$1" "$2"; }
die() { progress failed "$*"; exit 1; }
jget() { python3 -I "${ENGINE_DIR}/lib/jget.py" "${INPUT}" "$@"; }

[ "$(id -u)" -eq 0 ] || die "the engine needs root for chroot, mounts and file ownership (U3)"
WORK=$(jget work --required)
case "${WORK}" in
  /mnt/[a-z]/*) die "the work directory ${WORK} is on a Windows drive; use the Linux file system (section 4)" ;;
  /|/root|/home|/usr|/etc|/var) die "refusing work directory ${WORK}" ;;
esac
# Enter the build sandbox (D-023): the private mount and PID namespace that run-sandboxed.sh
# keeps for this work dir. Every mount the engine makes then lives only there. A script started
# outside a sandbox stops here; ISOBUILDER_SANDBOX=0 skips this for a manual debugging run only.
if [ "${ISOBUILDER_SANDBOX:-1}" != 0 ] && [ -z "${ISOBUILDER_IN_SANDBOX:-}" ]; then
  sbpid=$(cat "${WORK}/.sandbox/pid" 2>/dev/null || true)
  if [ -z "${sbpid}" ] || [ ! -e "/proc/${sbpid}/ns/mnt" ]; then
    die "no build sandbox for ${WORK}; start builds with isobuilder-cli or the app (D-023)"
  fi
  exec nsenter --target "${sbpid}" --mount --pid -- env ISOBUILDER_IN_SANDBOX="${sbpid}" bash "$0" "$@"
fi
ISO=$(jget source.iso --required)
OS_ID=$(jget os.id --required)
INPUT_DIR=$(dirname "${INPUT}")
ISO_TREE="${WORK}/iso-tree"
ROOT="${WORK}/root"
LIVE="${WORK}/live"
OUT="${WORK}/out"
REPORT="${WORK}/report"
CACHE="${WORK}/cache"
STATE="${WORK}/state"
mkdir -p "${WORK}" "${OUT}" "${REPORT}" "${CACHE}" "${STATE}"
export WORK ISO OS_ID ISO_TREE ROOT LIVE OUT REPORT CACHE STATE INPUT_DIR

# The release profile (v2 U3, D-030): stages read layer names and release differences from the
# layout that 00-analyze.sh and lib/analyze.py wrote, never from the release number. Call
# need_layout once, then lget KEY (dotted, under "layout"; lists print one item per line).
need_layout() {
  python3 -I "${ENGINE_DIR}/lib/jget.py" "${REPORT}/analysis.json" layout.shape --required > /dev/null 2>&1 \
    || die "analysis.json has no release profile (layout); run the analyze stage again"
}
lget() { python3 -I "${ENGINE_DIR}/lib/jget.py" "${REPORT}/analysis.json" "layout.$1"; }

# Packages the build never changes (SC11): kernel, boot loader, casper, installer.
HELD_PATTERN='^(linux-(image|modules|headers|generic|hwe|signed)|grub-|shim-|casper|subiquity|ubuntu-desktop-(bootstrap|provision|init)|snapd$)'

# Run a command inside the extracted root with a clean environment. Proxy variables pass
# through so a build environment behind a proxy works; nothing secret is written.
in_chroot() {
  chroot "${ROOT}" /usr/bin/env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin HOME=/root USER=root LOGNAME=root \
    LANG=C.UTF-8 DEBIAN_FRONTEND=noninteractive \
    http_proxy="${http_proxy:-}" https_proxy="${https_proxy:-}" no_proxy="${no_proxy:-}" "$@"
}

binds_up() { mountpoint -q "${ROOT}/proc"; }

# apt install with the SC11 guard: simulate first and refuse if a held package would be
# upgraded, downgraded or removed. Extra apt options come before "--".
apt_safe_install() {
  local opts=()
  while [ $# -gt 0 ] && [ "$1" != "--" ]; do opts+=("$1"); shift; done
  [ "${1:-}" = "--" ] && shift
  [ $# -gt 0 ] || return 0
  binds_up || die "chroot is not up"
  local sim
  sim=$(in_chroot apt-get -s -y -q "${opts[@]}" install "$@" 2>&1) || { printf '%s\n' "${sim}" | tail -20; die "apt cannot resolve: $*"; }
  local bad
  bad=$(printf '%s\n' "${sim}" | awk '/^(Inst|Remv|Purg) /{print $2}' | while read -r p; do
    # shellcheck disable=SC2016 # dpkg-query format string
    if in_chroot dpkg-query -W -f '${Status}' "$p" 2>/dev/null | grep -q 'installed'; then
      printf '%s\n' "$p" | grep -E "${HELD_PATTERN}" || true
    fi
  done)
  if [ -n "${bad}" ]; then
    die "apt wants to change held packages (SC11): $(echo "${bad}" | tr '\n' ' ')"
  fi
  printf '%s\n' "${sim}" | awk '/^(Inst|Remv) /' >> "${REPORT}/apt-changes.txt"
  in_chroot apt-get install -y -q "${opts[@]}" "$@"
}

# sha256 of a file.
sha256_of() { sha256sum "$1" | cut -d' ' -f1; }
