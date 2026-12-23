#!/usr/bin/env python3
"""List the software of the image with versions, licences and home pages, as CSV (D-050).

    software_list.py ROOT PACKAGES COMPONENTS OUT

ROOT is the image's file system, PACKAGES the output of dpkg-query with one line per package
(name, version, source, home page, separated by tabs), COMPONENTS the image's components.json.
Licences come from each package's own copyright file. A file that is not in Debian's
machine-readable form gives "see /usr/share/doc/NAME/copyright", for a person to read.
"""
import csv
import json
import os
import re
import sys

FORMAT = re.compile(r"^Format(-Specification)?:", re.I)
LICENCE = re.compile(r"^License:[ \t]*(\S.*)$", re.I)


def licences(text):
    """The licence names of a DEP-5 copyright file, or None when it is not one."""
    lines = text.splitlines()
    if not any(FORMAT.match(line) for line in lines[:10]):
        return None
    found = []
    for line in lines:
        match = LICENCE.match(line)
        name = match and " ".join(match.group(1).split())[:120]
        if name and name not in found:
            found.append(name)
    return "; ".join(found) or None


def copyright_file(root, name):
    """The text of a package's copyright file. Links stay inside ROOT."""
    path = os.path.join("usr/share/doc", name, "copyright")
    for _ in range(8):
        full, done = root, ""
        for part in path.split("/"):
            done = os.path.join(done, part)
            full = os.path.join(root, done)
            if os.path.islink(full):
                rest = path[len(done):].lstrip("/")
                target = os.readlink(full)
                target = target.lstrip("/") if target.startswith("/") else os.path.join(os.path.dirname(done), target)
                path = os.path.normpath(os.path.join(target, rest)) if rest else os.path.normpath(target)
                break
        else:
            break
    if path.startswith(".."):
        return None
    try:
        with open(os.path.join(root, path), encoding="utf-8", errors="replace") as f:
            return f.read(4 << 20)
    except OSError:
        return None


def rows(root, packages, components):
    for line in packages.splitlines():
        name, version, source, home = (line.split("\t") + ["", "", ""])[:4]
        if not name:
            continue
        text = copyright_file(root, name.split(":")[0])
        where = f"see /usr/share/doc/{name.split(':')[0]}/copyright" if text else "NOT FOUND"
        yield name, version, "Ubuntu package" + (f" (source {source})" if source and source != name else ""), licences(text or "") or where, home
    for pin in components.get("pins", []):
        yield pin["id"], pin.get("tag") or pin.get("commit") or "", "fetched by ISO Builder", pin.get("licence") or "NOT FOUND", pin.get("url") or ""
    for app in components.get("github_bundles", []):
        yield app["repo"], app.get("commit", ""), "GitHub, picked by the user", app.get("licence") or "NOT FOUND", "https://github.com/" + app["repo"]


def main(root, packages, components, out):
    with open(packages, encoding="utf-8") as f:
        listed = f.read()
    with open(components, encoding="utf-8") as f:
        known = json.load(f)
    with open(out, "w", newline="", encoding="utf-8") as f:
        table = csv.writer(f)
        table.writerow(["name", "version", "from", "licences", "home page"])
        table.writerows(rows(root, listed, known))


if __name__ == "__main__":
    if len(sys.argv) != 5:
        sys.exit(__doc__)
    main(*sys.argv[1:])
