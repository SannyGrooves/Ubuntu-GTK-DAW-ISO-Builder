#!/usr/bin/env bash
# Package manifests and sizes for each layer, and the component manifest (pins, bundles,
# versions) shipped in the image (sections 7 and 10).
STAGE=manifest
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
C="${ISO_TREE}/casper"
dpkg-query --admindir="${ROOT}/var/lib/dpkg" -W > "${C}/minimal.manifest"
cp "${C}/minimal.manifest" "${C}/minimal.standard.manifest"
python3 -I "${ENGINE_DIR}/lib/live_layer.py" "${ROOT}" "${LIVE}" "${STATE}/base-dpkg-status"
dpkg-query --admindir="${LIVE}/var/lib/dpkg" -W > "${C}/minimal.standard.live.manifest"
cp "${C}/minimal.standard.live.manifest" "${C}/filesystem.manifest"
root_size=$(du -sx --block-size=1 "${ROOT}" | cut -f1)
live_size=$(du -sx --block-size=1 "${LIVE}" | cut -f1)
printf '%s' "${root_size}" > "${C}/minimal.size"
printf '%s' "${root_size}" > "${C}/minimal.standard.size"
printf '%s' "${live_size}" > "${C}/minimal.standard.live.size"
printf '%s' "$((root_size + live_size))" > "${C}/filesystem.size"
printf '%s' "${root_size}" > "${STATE}/root-size"
mkdir -p "${ROOT}/usr/share/${OS_ID}"
python3 -I - "${STATE}/fetched.jsonl" "${C}/minimal.manifest" "${ROOT}/usr/share/${OS_ID}/components.json" "${INPUT}" <<'PY'
import json, sys
pins = [json.loads(l) for l in open(sys.argv[1]) if l.strip()]
pk = dict(l.split("\t", 1) for l in open(sys.argv[2]).read().splitlines() if "\t" in l)
inp = json.load(open(sys.argv[4]))
def L(sec, key):
    return list((inp.get(sec) or {}).get(key) or [])
watch = set(L("audio", "packages") + L("legacy", "packages") + L("apps", "ubuntu")
            + [p.split("=")[0].split(":")[0] for p in L("wine", "packages")] + [(inp.get("theme") or {}).get("user_themes_pkg") or ""])
json.dump({"os": inp["os"], "source_sha256": inp["source"].get("sha256"),
           "pins": [{k: p.get(k) for k in ("id", "url", "tag", "commit", "sha256", "licence") if p.get(k)} for p in pins],
           "packages": {k: v for k, v in sorted(pk.items()) if k.split(":")[0] in watch},
           "github_bundles": inp.get("bundles") or []}, open(sys.argv[3], "w"), indent=2, sort_keys=True)
PY
cp "${ROOT}/usr/share/${OS_ID}/components.json" "${REPORT}/components.json"
progress passed "root ${root_size} bytes, live ${live_size} bytes"
