#!/usr/bin/env bash
# Build sandbox keeper (v2 U1, D-023). internal/build starts this once per build, before
# anything is copied into <work>, and keeps its stdin open for the whole build. It:
#   1. takes the project lock: flock on <work>/.lock, holder written to <work>/.lock.info;
#   2. starts a private mount and PID namespace whose PID 1 waits for EOF on stdin;
#   3. writes the host PID of that namespace init to <work>/.sandbox/pid and prints
#      "sandbox|ready|<pid>".
# Engine scripts enter the namespace through lib.sh (nsenter), so every bind and mount the
# build makes lives in it and never shows in the host's mount table. When the build ends the
# caller closes stdin. If the caller dies (crash, SIGKILL, a killed wsl.exe), stdin closes too.
# Either way namespace init exits, the kernel kills every process left in the namespace, and
# the namespace and all its mounts go away. The flock is released when the last holder exits.
# Usage: run-sandboxed.sh <work>   (as root; also run as: bash -c "<this text>" name <work>)
set -euo pipefail
work="${1:?usage: run-sandboxed.sh <work>}"
case "${work}" in
  /|/root|/home|/usr|/etc|/var|/mnt/[a-z]/*) echo "sandbox|failed|refusing work directory ${work}"; exit 1 ;;
esac
[ "$(id -u)" -eq 0 ] || { echo "sandbox|failed|the sandbox needs root"; exit 1; }
for tool in unshare nsenter flock; do
  command -v "${tool}" >/dev/null || { echo "sandbox|failed|${tool} (util-linux) is required"; exit 1; }
done
# This script runs as root, but the app then copies the engine and the inputs into <work> as the
# ordinary user. So <work>, and any parent folder made here or left by an earlier run, belongs to
# the owner of the closest parent that is not root's. A plain mkdir as root left every new
# project's folder owned by root, and that copy failed with "Permission denied".
owner=""
top="${work}"
while [ "${top}" != / ] && [ "${top}" != . ]; do
  if [ -e "${top}" ] && [ "$(stat -c %u "${top}")" != 0 ]; then
    owner=$(stat -c %u:%g "${top}")
    break
  fi
  top=$(dirname "${top}")
done
mkdir -p "${work}/.sandbox"
if [ -n "${owner}" ]; then
  d="${work}"
  while [ "${d}" != "${top}" ]; do
    chown "${owner}" "${d}"
    d=$(dirname "${d}")
  done
fi
exec 9>>"${work}/.lock"
if ! flock -n 9; then
  printf 'sandbox|locked|%s\n' "$(tr '\n' ' ' < "${work}/.lock.info" 2>/dev/null || echo 'another build')"
  exit 75
fi
printf 'pid %s on %s since %s\n' "$$" "$(hostname)" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "${work}/.lock.info"
rm -f "${work}/.sandbox/pid"
# The namespace init only waits for EOF. The lock fd is not passed into the namespace.
unshare --mount --propagation private --pid --fork --mount-proc -- bash -c 'read -r _ || true' <&0 9>&- &
upid=$!
child=""
for _ in $(seq 1 200); do
  child=$(awk '{print $1}' "/proc/${upid}/task/${upid}/children" 2>/dev/null || true)
  [ -n "${child}" ] && break
  sleep 0.05
done
if [ -z "${child}" ]; then
  kill "${upid}" 2>/dev/null || true
  echo "sandbox|failed|could not start the build namespace (unshare)"
  exit 1
fi
echo "${child}" > "${work}/.sandbox/pid"
echo "sandbox|ready|${child}"
wait "${upid}" || true
rm -f "${work}/.sandbox/pid" "${work}/.lock.info"
echo "sandbox|passed|namespace closed"
