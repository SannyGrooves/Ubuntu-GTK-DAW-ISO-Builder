#!/usr/bin/env python3
"""Spike live-layer fix-up (engine 65-live-layer.sh, U6).

The live layer (minimal.standard.live.squashfs) carries its own copies of
/var/lib/dpkg/status and /usr/share/glib-2.0/schemas/gschemas.compiled, which shadow the
customized root in the live session. Rebuild both from the union of root + live layer:
  * dpkg status: the customized root's status plus the stanzas the live layer adds
    (packages that are in the live status but not in the original base status);
  * gschemas.compiled: compiled by the caller from root schemas + live-layer schemas.
Usage: live_layer.py ROOT LIVE BASE_STATUS
"""
import sys


def stanzas(path):
    with open(path, encoding="utf-8") as fh:
        text = fh.read()
    out = {}
    for block in text.strip().split("\n\n"):
        name = next((l.split(": ", 1)[1] for l in block.splitlines() if l.startswith("Package: ")), None)
        arch = next((l.split(": ", 1)[1] for l in block.splitlines() if l.startswith("Architecture: ")), "")
        if name:
            out[(name, arch)] = block
    return out


root, live, base_status = sys.argv[1:4]
new_root = stanzas(f"{root}/var/lib/dpkg/status")
base = stanzas(base_status)
live_st = stanzas(f"{live}/var/lib/dpkg/status")
live_only = {k: v for k, v in live_st.items() if k not in base}
merged = dict(new_root)
merged.update(live_only)
with open(f"{live}/var/lib/dpkg/status", "w", encoding="utf-8") as fh:
    fh.write("\n\n".join(merged[k] for k in sorted(merged)) + "\n")
print(f"live-layer|passed|dpkg status: {len(new_root)} root + {len(live_only)} live-only stanzas")
