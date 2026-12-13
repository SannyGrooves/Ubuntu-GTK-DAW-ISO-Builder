#!/usr/bin/env python3
"""Replace the enabled-extensions placeholder in a GSettings override.
Usage: enabled_extensions.py OVERRIDE ROOT EXTRA_UUID...
enabled-extensions is computed, not hard-coded (section 7): Ubuntu's own session-mode list
(/usr/share/gnome-shell/modes/ubuntu.json in the extracted root) is kept in order, ours added."""
import json
import os
import sys

PLACEHOLDER = "@ISOBUILDER_ENABLED_EXTENSIONS@"
override, root, extra = sys.argv[1], sys.argv[2], sys.argv[3:]
mode = json.load(open(os.path.join(root, "usr/share/gnome-shell/modes/ubuntu.json")))
seen, out = set(), []
for uuid in list(mode.get("enabledExtensions", [])) + extra:
    if uuid and uuid not in seen:
        seen.add(uuid)
        out.append("'%s'" % uuid)
text = open(override).read()
if PLACEHOLDER not in text:
    sys.exit("placeholder missing in " + override)
open(override, "w").write(text.replace(PLACEHOLDER, "[" + ", ".join(out) + "]"))
print("[" + ", ".join(out) + "]")
