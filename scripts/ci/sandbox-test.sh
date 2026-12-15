#!/usr/bin/env bash
# Integration test for the build sandbox and the project lock (v2 U1, D-023). Needs root and
# util-linux; CI runs it with sudo on ubuntu-latest. It uses the real engine/lib.sh and
# engine/run-sandboxed.sh with a tiny stage script, so no ISO is needed.
#  1. the keeper starts and reports ready;
#  2. a second keeper on the same work dir is refused (exit 75, "locked");
#  3. mounts made by a stage are invisible in the host mount table;
#  4. SIGKILL of a stage leaves no host mount, and killing all stage processes (the cancel
#     path) works through nsenter;
#  5. closing the keeper's stdin ends the namespace: no process and no mount survive, and the
#     lock is free again;
#  6. a work folder under a user's home belongs to that user, not to root, both when the keeper
#     creates it and when an earlier run left it owned by root.
set -euo pipefail
repo=$(cd "$(dirname "$0")/../.." && pwd)
[ "$(id -u)" -eq 0 ] || { echo "run as root"; exit 2; }
t=$(mktemp -d /tmp/isobuilder-sbtest.XXXXXX)
cp -r "${repo}/engine" "${t}/engine"
eng="${t}/engine"
work="${t}/work"
mkdir -p "${work}"
fail() { echo "FAIL: $*"; exit 1; }
cleanup() { exec 8>&- 2>/dev/null || true; sleep 0.5; rm -rf "${t}"; }
trap cleanup EXIT
printf '{"work":"%s","source":{"iso":"/nonexistent.iso"},"os":{"id":"sbtest"}}\n' "${work}" > "${t}/build.json"
cat > "${eng}/zz-sbtest.sh" <<'EOS'
#!/usr/bin/env bash
STAGE=sbtest
. "$(dirname "$0")/lib.sh"
mkdir -p "${WORK}/m1" "${WORK}/m2"
mount -t tmpfs tmpfs "${WORK}/m1"
mount --bind "${WORK}/m1" "${WORK}/m2"
echo "mounted $$"
sleep 300
EOS

# Same text as build.killStageScript in internal/build/sandbox.go.
# shellcheck disable=SC2016 # expanded by the inner bash, not here
killall_inner='for p in /proc/[0-9]*; do n=${p#/proc/}; [ "$n" = 1 ] || [ "$n" = $$ ] || kill -9 "$n" 2>/dev/null; done; true'
mkfifo "${t}/stdin"
bash "${eng}/run-sandboxed.sh" "${work}" < "${t}/stdin" > "${t}/keeper.out" 2>&1 &
keeper=$!
exec 8> "${t}/stdin"
for _ in $(seq 1 100); do grep -q '^sandbox|ready|' "${t}/keeper.out" && break; sleep 0.1; done
grep -q '^sandbox|ready|' "${t}/keeper.out" || fail "keeper not ready: $(cat "${t}/keeper.out")"
nspid=$(cat "${work}/.sandbox/pid")
echo "ok 1 keeper ready, namespace init ${nspid}"

set +e
out=$(bash "${eng}/run-sandboxed.sh" "${work}" < /dev/null 2>&1); code=$?
set -e
if [ "${code}" -ne 75 ] || ! printf '%s' "${out}" | grep -q '^sandbox|locked|'; then
  fail "second keeper not refused (exit ${code}): ${out}"
fi
echo "ok 2 second build refused: ${out}"

bash "${eng}/zz-sbtest.sh" "${t}/build.json" > "${t}/stage.out" 2>&1 &
stage=$!
for _ in $(seq 1 100); do grep -q '^mounted' "${t}/stage.out" && break; sleep 0.1; done
grep -q '^mounted' "${t}/stage.out" || fail "stage did not mount: $(cat "${t}/stage.out")"
! grep -q "${work}/m" /proc/mounts || fail "stage mounts leaked into the host mount table"
nsenter --target "${nspid}" --mount --pid -- grep -q "${work}/m1" /proc/self/mounts || fail "mounts not in the namespace"
echo "ok 3 stage mounts exist only inside the namespace"

kill -9 "${stage}" 2>/dev/null || true
wait "${stage}" 2>/dev/null || true
! grep -q "${work}/m" /proc/mounts || fail "host has mounts after SIGKILL"
# The cancel path: kill every process in the namespace except its init.
nsenter --target "${nspid}" --pid --mount -- bash -c "${killall_inner}" || true
sleep 0.5
left=$(nsenter --target "${nspid}" --pid --mount -- ps -e -o pid=,stat= | awk '$1 != 1 && $2 !~ /^Z/' | wc -l)
# ps itself is one of them.
nsenter --target "${nspid}" --pid --mount -- ps -e -o pid,ppid,stat,comm >&2; [ "${left}" -le 1 ] || fail "${left} processes left in the namespace after the cancel kill"
echo "ok 4 SIGKILL left no host mount; cancel kill emptied the namespace"

exec 8>&-
for _ in $(seq 1 100); do kill -0 "${keeper}" 2>/dev/null || break; sleep 0.1; done
! kill -0 "${keeper}" 2>/dev/null || fail "keeper still running after stdin closed"
[ ! -e "/proc/${nspid}" ] || fail "namespace init ${nspid} still alive"
! grep -q "${work}" /proc/mounts || fail "mounts left after the namespace closed"
flock -n "${work}/.lock" true || fail "lock still held after the build ended"
echo "ok 5 namespace closed, lock free"

# The app copies into <work> as the user, so the keeper (root) must not keep it for itself.
u=65534
mkdir -p "${t}/home" "${t}/home2/work/old/.sandbox"
chown "${u}:${u}" "${t}/home" "${t}/home2" "${t}/home2/work"
for w in "${t}/home/.cache/isobuilder/work/new" "${t}/home2/work/old"; do
  out=$( { sleep 1; } | bash "${eng}/run-sandboxed.sh" "${w}" 2>&1 ) || fail "keeper failed for ${w}: ${out}"
  d="${w}"
  while [ "${d}" != "${t}" ]; do
    [ "$(stat -c %u "${d}")" = "${u}" ] || fail "${d} is owned by $(stat -c %U "${d}"), not by the user"
    d=$(dirname "${d}")
  done
done
echo "ok 6 work folders belong to the user (new, and left over from root)"
echo "sandbox test passed"
