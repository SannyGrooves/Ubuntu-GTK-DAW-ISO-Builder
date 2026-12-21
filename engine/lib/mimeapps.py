"""Merge default applications into a mimeapps.list (XDG MIME Applications spec).

Usage: mimeapps.py TARGET DEFAULTS
Entries already in TARGET's [Default Applications] win; DEFAULTS only fills the gaps. Other
groups and keys in TARGET are kept as they are.
"""
import configparser
import os
import sys

GROUP = "Default Applications"


def load(path):
    c = configparser.ConfigParser(interpolation=None, strict=False, delimiters=("=",))
    c.optionxform = str  # MIME types and desktop ids are case-sensitive
    if os.path.exists(path):
        with open(path, encoding="utf-8") as f:
            c.read_file(f)
    return c


def main(target, defaults):
    have, add = load(target), load(defaults)
    if not have.has_section(GROUP):
        have.add_section(GROUP)
    n = 0
    for mime, app in add.items(GROUP):
        if not have.has_option(GROUP, mime):
            have.set(GROUP, mime, app)
            n += 1
    os.makedirs(os.path.dirname(target) or ".", exist_ok=True)
    tmp = target + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        have.write(f, space_around_delimiters=False)
    os.chmod(tmp, 0o644)
    os.replace(tmp, target)
    print(f"{n} default applications added to {target}")


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit("usage: mimeapps.py TARGET DEFAULTS")
    main(sys.argv[1], sys.argv[2])
