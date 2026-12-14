#!/usr/bin/env bash
# Manual crash test used for v2 U1 (docs/phases/v2-u1-safe-runs.md). Needs a project already
# built once, the CLI at /tmp/ibcli-u1 and root. Paths are those of that run; adjust before use.
# Kill the CLI with SIGKILL while each chroot stage runs, then check the host and resume.
W=/work/cache/isobuilder/work/studio-desk
LOG=${LOG:-/work/proj/u1-crash.log}
: > "$LOG"
check() {
  sleep 2
  local m p l
  m=$(grep -c "$W" /proc/mounts)
  p=$(pgrep -f "$W/engine" | wc -l)
  if flock -n "$W/.lock" true; then l=free; else l=held; fi
  echo "after kill in $1: host mounts under work=$m, engine processes=$p, lock=$l" | tee -a "$LOG"
}
for st in chroot-up theme audio legacy apps; do
  out=/work/proj/u1-run-$st.out
  (cd /work/proj/u0 && XDG_CACHE_HOME=/work/cache exec /tmp/ibcli-u1 build --project /work/proj/u0 --floor-boot=false --boot-test=false > $out 2>&1) &
  pid=$!
  hit=no
  while kill -0 $pid 2>/dev/null; do
    if grep -q "\[running\] $st " $out; then
      # theme takes ~15 s; audio/legacy a few seconds; kill as soon as the stage starts
      kill -9 $pid; hit=yes; break
    fi
    sleep 0.2
  done
  wait $pid 2>/dev/null
  echo "stage $st: killed=$hit; last lines: $(tail -2 $out | tr '\n' ' ')" >> "$LOG"
  check $st
done
