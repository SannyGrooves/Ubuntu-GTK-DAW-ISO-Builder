#!/usr/bin/env python3
"""Make an icon theme from a folder of application pictures (30-theme.sh).

  iconpack.py pick PACK INPUT_JSON DEST   choose the pictures (standard library only)
  iconpack.py render DEST THEME_DIR NAME INHERITS
                                          scale them into a theme (needs GdkPixbuf, so this
                                          runs inside the image)

The pack is PNG files in dated folders, not a freedesktop icon theme. input.theme.icon_map
names the pictures to use and the Linux icon names each one gets; the newest copy wins.
"""
import json
import os
import re
import shutil
import sys

# Newest first: "27.2", then "Beta 7", "Beta 6" and so on, then everything else.
SIZES = (256, 512)


def age(folder):
    top = folder.split(os.sep)[0]
    if re.match(r"^\d+(\.\d+)*$", top):
        return (0, [-int(n) for n in top.split(".")])
    beta = re.match(r"^Beta (\d+)", top)
    if beta:
        return (1, [-int(beta.group(1))])
    return (2, [0])


def pick(pack, input_json, dest):
    with open(input_json, encoding="utf-8") as f:
        wanted = json.load(f)["theme"]["icon_map"]
    found = {}
    for folder, _, files in os.walk(pack):
        rel = os.path.relpath(folder, pack)
        for name in files:
            stem, ext = os.path.splitext(name)
            path = os.path.join(folder, name)
            # A link could point outside the pack, so only real files count.
            if ext.lower() != ".png" or os.path.islink(path):
                continue
            key = (age(rel), rel.count(os.sep), rel)
            if stem not in found or key < found[stem][0]:
                found[stem] = (key, path)
    os.makedirs(dest, exist_ok=True)
    chosen, missing = [], []
    for entry in wanted:
        if entry["file"] not in found:
            missing.append(entry["file"])
            continue
        names = entry["names"]
        if not all(re.match(r"^[A-Za-z0-9._-]+$", n) for n in names):
            sys.exit("icon name is not safe: %s" % names)
        shutil.copyfile(found[entry["file"]][1], os.path.join(dest, names[0] + ".png"))
        chosen.append(names)
    if not chosen:
        sys.exit("no usable pictures in %s: is it the icon pack folder?" % pack)
    with open(os.path.join(dest, "names.json"), "w", encoding="utf-8") as f:
        json.dump(chosen, f)
    print("%d icons chosen%s" % (len(chosen), ", not in this pack: " + ", ".join(missing) if missing else ""))


def render(src, theme_dir, name, inherits):
    import gi

    gi.require_version("GdkPixbuf", "2.0")
    from gi.repository import GdkPixbuf

    with open(os.path.join(src, "names.json"), encoding="utf-8") as f:
        chosen = json.load(f)
    shutil.rmtree(theme_dir, ignore_errors=True)
    dirs = ["%dx%d/apps" % (s, s) for s in SIZES]
    for size, sub in zip(SIZES, dirs):
        out = os.path.join(theme_dir, sub)
        os.makedirs(out)
        for names in chosen:
            pix = GdkPixbuf.Pixbuf.new_from_file_at_scale(os.path.join(src, names[0] + ".png"), size, size, True)
            pix.savev(os.path.join(out, names[0] + ".png"), "png", [], [])
            for alias in names[1:]:
                os.symlink(names[0] + ".png", os.path.join(out, alias + ".png"))
    index = ["[Icon Theme]", "Name=" + name, "Comment=Application pictures over " + inherits.split(",")[0],
             "Inherits=" + inherits, "Directories=" + ",".join(dirs), ""]
    for size, sub in zip(SIZES, dirs):
        low, high = (16, 384) if size == SIZES[0] else (385, 1024)
        index += ["[%s]" % sub, "Size=%d" % size, "MinSize=%d" % low, "MaxSize=%d" % high,
                  "Context=Applications", "Type=Scalable", ""]
    with open(os.path.join(theme_dir, "index.theme"), "w", encoding="utf-8", newline="\n") as f:
        f.write("\n".join(index))
    print("%d icons in %s" % (len(chosen), name))


if __name__ == "__main__":
    if len(sys.argv) == 5 and sys.argv[1] == "pick":
        pick(*sys.argv[2:])
    elif len(sys.argv) == 6 and sys.argv[1] == "render":
        render(*sys.argv[2:])
    else:
        sys.exit(__doc__)
