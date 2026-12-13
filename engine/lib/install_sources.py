#!/usr/bin/env python3
"""Rewrite casper/install-sources.yaml to one merged source and keep its form (SC10).

24.04: a YAML list. 26.04: a version-2 dict with kernel, sources and variations. Either way the
'ubuntu-desktop' entry (the full layered source) is kept, made the default, pointed at the merged
layer, its size updated, and 'preinstalled_langs' dropped (subiquity uses <path>.<lang>.squashfs
whenever that list is set: subiquity/models/source.py, read 2026-12-13). In the dict form
'kernel' and 'version' are kept and 'variations' (enhanced-secureboot layers whose signed snapd
system label our changes would invalidate) is dropped.
Usage: install_sources.py PATH SIZE_BYTES   (writes PATH.orig next to it)"""
import sys

import yaml

path, size = sys.argv[1], int(sys.argv[2])
text = open(path, encoding="utf-8").read()
data = yaml.safe_load(text)


def pick(sources):
    full = [s for s in sources if isinstance(s, dict) and s.get("id") == "ubuntu-desktop"]
    if not full:
        sys.exit("install-sources: no 'ubuntu-desktop' entry; unexpected layout")
    s = dict(full[0])
    s["default"] = True
    s["path"] = "minimal.standard.squashfs"
    s["size"] = size
    s.pop("preinstalled_langs", None)
    return [s]


if isinstance(data, list):
    out, form = pick(data), "list"
elif isinstance(data, dict) and isinstance(data.get("sources"), list):
    out = {k: v for k, v in data.items() if k not in ("sources", "variations")}
    out["sources"] = pick(data["sources"])
    form = "dict"
else:
    sys.exit("install-sources: neither the list nor the version-2 dict form")
open(path + ".orig", "w", encoding="utf-8").write(text)
with open(path, "w", encoding="utf-8") as fh:
    yaml.safe_dump(out, fh, default_flow_style=False, sort_keys=True, allow_unicode=True)
print("one source, %s form kept, size %d" % (form, size))
