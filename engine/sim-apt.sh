#!/usr/bin/env bash
# Section 11 check 2: simulate the package selection with apt-get -s in a fresh copy of the
# stock root (check --simulate). Runs after 10-extract.sh and 20-chroot-up.sh in a separate
# work directory, so the build's own root is never touched. Wine packages are not simulated
# here: their source is added in stage 50, which checks the exact versions with apt-cache.
STAGE=simulate
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
binds_up || die "chroot is not up"
mapfile -t pk < <(python3 -I - "${INPUT}" <<'PY'
import json, sys
inp = json.load(open(sys.argv[1]))
def L(sec, key):
    return list((inp.get(sec) or {}).get(key) or [])
seen = []
for p in L("audio", "packages") + L("legacy", "packages") + L("apps", "ubuntu") + [(inp.get("theme") or {}).get("user_themes_pkg") or ""]:
    if p and p not in seen:
        seen.append(p)
print("\n".join(seen))
PY
)
out="${REPORT}/apt-sim.txt"
if [ "${#pk[@]}" -eq 0 ] || [ -z "${pk[0]}" ]; then
  : > "${out}"
  printf '0' > "${REPORT}/apt-sim.exit"
  progress passed "nothing to simulate"
  exit 0
fi
progress running "apt-get -s install ${pk[*]}"
set +e
in_chroot apt-get -s -y -q install "${pk[@]}" > "${out}" 2>&1
rc=$?
set -e
printf '%s' "${rc}" > "${REPORT}/apt-sim.exit"
progress passed "simulation exit ${rc}, $(grep -c '^Inst ' "${out}") packages would be installed"
