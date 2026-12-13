#!/usr/bin/env python3
"""Read one value from the engine's input JSON. Usage: jget.py FILE PATH [--required]
PATH is dotted (a.b.c). Scalars print as text (booleans as true/false), lists one item per
line (objects in lists as compact JSON), objects as JSON. A missing path prints nothing,
or exits 3 with --required."""
import json
import sys

data = json.load(open(sys.argv[1], encoding="utf-8"))
path = sys.argv[2]
required = "--required" in sys.argv[3:]
cur = data
for part in path.split(".") if path else []:
    if isinstance(cur, dict) and part in cur:
        cur = cur[part]
    else:
        if required:
            sys.stderr.write("missing input key: %s\n" % path)
            sys.exit(3)
        sys.exit(0)


def fmt(v):
    if isinstance(v, bool):
        return "true" if v else "false"
    if v is None:
        return ""
    if isinstance(v, (dict, list)):
        return json.dumps(v, separators=(",", ":"), sort_keys=True)
    return str(v)


if isinstance(cur, list):
    for item in cur:
        print(fmt(item))
else:
    out = fmt(cur)
    if out != "":
        print(out)
