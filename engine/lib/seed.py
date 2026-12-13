#!/usr/bin/env python3
"""Remove snaps from the installer seed in every layer that has one (removal only, U8).
Usage: seed.py ROOT LIVE NAME...  Protected snaps are refused by the caller and here."""
import os
import re
import sys

PROTECTED = {"snapd", "core22", "core24", "bare", "ubuntu-desktop-bootstrap", "ubuntu-desktop-init", "subiquity"}
root, live, names = sys.argv[1], sys.argv[2], set(sys.argv[3:])
bad = names & PROTECTED
if bad:
    sys.exit("refusing to remove installer snaps: " + ", ".join(sorted(bad)))
removed = set()
for layer in (root, live):
    seed = os.path.join(layer, "var/lib/snapd/seed/seed.yaml")
    if not os.path.exists(seed):
        continue
    text = open(seed).read()
    # seed.yaml is a list of '-\n    name: x\n    channel: y\n    file: z' blocks under 'snaps:'.
    head, _, body = text.partition("snaps:\n")
    blocks = re.split(r"(?m)^  -\s*\n", body)
    keep, files = [blocks[0]] if blocks[0].strip() else [], []
    out = []
    for b in blocks[1:]:
        m = re.search(r"(?m)^\s+name:\s*(\S+)", b)
        f = re.search(r"(?m)^\s+file:\s*(\S+)", b)
        if m and m.group(1) in names:
            removed.add(m.group(1))
            if f:
                files.append(f.group(1))
            continue
        out.append(b)
    open(seed, "w").write(head + "snaps:\n" + "".join("  -\n" + b for b in out))
    for layer2 in (root, live):
        for fn in files:
            p = os.path.join(layer2, "var/lib/snapd/seed/snaps", fn)
            if os.path.exists(p):
                os.remove(p)
missing = names - removed
if missing:
    sys.exit("not in the seed: " + ", ".join(sorted(missing)))
print("removed from seed: " + ", ".join(sorted(removed)))
