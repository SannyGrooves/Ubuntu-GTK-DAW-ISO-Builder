#!/usr/bin/env bash
# Package manifests and sizes for each layer, and the component manifest (pins, bundles,
# versions) shipped in the image (sections 7 and 10).
STAGE=manifest
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
C="${ISO_TREE}/casper"
need_layout
base=$(lget layers.base); standard=$(lget layers.standard); live=$(lget layers.live)
full="${STATE}/manifests"; mkdir -p "${full}"
dpkg-query --admindir="${ROOT}/var/lib/dpkg" -W > "${full}/${base}"
cp "${full}/${base}" "${full}/${standard}"
python3 -I "${ENGINE_DIR}/lib/live_layer.py" "${ROOT}" "${LIVE}" "${STATE}/base-dpkg-status"
dpkg-query --admindir="${LIVE}/var/lib/dpkg" -W > "${full}/${live}"
# Write each manifest in the source ISO's own format (D-030): "plain" is the full package list;
# "diff" (24.04.5.1, 26.04.1) is the change from the layer below, and where the source has
# .manifest.full files (26.04.1) they get the full lists.
if [ "$(lget manifest_format)" = diff ]; then
  python3 -I - "${full}" "${C}" "$(lget manifest_full)" "${base}" "${standard}" "${live}" <<'PY'
import os, sys
full, casper, with_full, layers = sys.argv[1], sys.argv[2], sys.argv[3] == "true", sys.argv[4:]
def lines(name):
    return set(open(os.path.join(full, name)).read().splitlines()) if name else set()
lower = ""
for layer in layers:
    cur = lines(layer)
    old = lines(lower)
    if with_full:
        with open(os.path.join(casper, layer + ".manifest.full"), "w") as fh:
            fh.write("\n".join(sorted(cur)) + "\n")
    out = ["--- %s.manifest.full" % lower, "+++ %s.manifest.full" % layer]
    out += ["-" + l for l in sorted(old - cur)] + ["+" + l for l in sorted(cur - old)]
    open(os.path.join(casper, layer + ".manifest"), "w").write("\n".join(out) + "\n")
    lower = layer
PY
else
  for layer in "${base}" "${standard}" "${live}"; do cp "${full}/${layer}" "${C}/${layer}.manifest"; done
fi
cp "${full}/${live}" "${C}/filesystem.manifest"
root_size=$(du -sx --block-size=1 "${ROOT}" | cut -f1)
live_size=$(du -sx --block-size=1 "${LIVE}" | cut -f1)
printf '%s' "${root_size}" > "${C}/${base}.size"
printf '%s' "${root_size}" > "${C}/${standard}.size"
printf '%s' "${live_size}" > "${C}/${live}.size"
printf '%s' "$((root_size + live_size))" > "${C}/filesystem.size"
printf '%s' "${root_size}" > "${STATE}/root-size"
mkdir -p "${ROOT}/usr/share/${OS_ID}"
python3 -I - "${STATE}/fetched.jsonl" "${full}/${base}" "${ROOT}/usr/share/${OS_ID}/components.json" "${INPUT}" <<'PY'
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
           "github_bundles": inp.get("bundles") or [],
           "apt_snapshot": (inp.get("packages") or {}).get("snapshot") or None}, open(sys.argv[3], "w"), indent=2, sort_keys=True)
PY
cp "${ROOT}/usr/share/${OS_ID}/components.json" "${REPORT}/components.json"
# Every program with its version, licence and home page, for the output folder (D-050).
# shellcheck disable=SC2016 # dpkg-query's own fields
dpkg-query --admindir="${ROOT}/var/lib/dpkg" -W -f '${binary:Package}\t${Version}\t${source:Package}\t${Homepage}\n' > "${STATE}/software.tsv"
python3 -I "${ENGINE_DIR}/lib/software_list.py" "${ROOT}" "${STATE}/software.tsv" "${REPORT}/components.json" "${REPORT}/software.csv" \
  || die "the software list could not be written"
progress passed "root ${root_size} bytes, live ${live_size} bytes"
