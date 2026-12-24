#!/usr/bin/env python3
"""Turn a zip with icons into icon themes in the image (30-theme.sh).

  iconzip.py ZIP ICONS_DIR LINK_NAME FALLBACK dark|light
      ZIP         an icon pack, or just pictures
      ICONS_DIR   the image's /usr/share/icons
      LINK_NAME   a link of this name to the theme for the chosen colour; the desktop uses it
      FALLBACK    comma-separated themes for what the zip lacks

Two kinds of zip work: an icon pack with an index.theme in every theme folder, or just pictures.
Pictures without a theme become one theme; a picture replaces the icon with the same name. Only
checked pictures, safe names and links that stay inside reach the image.
Taken from Nix-DAW-OS (github.com/SannyGrooves/Nix-DAW-OS, commit 77c993d) and adapted to Ubuntu.
"""
import configparser
import io
import os
import posixpath
import re
import shutil
import struct
import sys
import zipfile


class Refused(Exception):
    pass


MOST_FILES = 150_000
MOST_BYTES = 1 << 30  # unpacked
ONE_FILE = 20 << 20
PNG = b"\x89PNG\r\n\x1a\n"
OWN = "My-Icons"
MARK = ".isobuilder"  # this script made the folder
# GNOME programs look for their own name; packs often have only the general one.
SAME = {
    "org.gnome.Nautilus": "system-file-manager", "org.gnome.Terminal": "utilities-terminal", "org.gnome.Ptyxis": "utilities-terminal",
    "org.gnome.Settings": "preferences-system", "org.gnome.TextEditor": "accessories-text-editor",
    "org.gnome.Calculator": "accessories-calculator", "org.gnome.SystemMonitor": "utilities-system-monitor",
    "org.gnome.Software": "system-software-install", "org.gnome.Yelp": "help-browser", "org.gnome.Rhythmbox3": "rhythmbox",
}


def safe(name):
    name = re.sub(r"[^A-Za-z0-9._-]+", "-", name).strip(".-_")[:64]
    return name or OWN


def picture(data):
    """svg, png or None. What is inside counts, not the name."""
    if data.startswith(PNG) and len(data) > 32:
        return "png"
    start = data[:65536].lstrip(b"\xef\xbb\xbf \t\r\n")
    if start.startswith(b"<") and b"<svg" in start:
        return "svg"
    return None


def png_size(data):
    return struct.unpack(">I", data[16:20])[0]


def tidy(source, title="", fallback=()):
    """({path: (kind, content)}, theme names, facts) from a zip."""
    try:
        archive = zipfile.ZipFile(source)
        members = [m for m in archive.infolist() if not m.is_dir()]
    except (zipfile.BadZipFile, ValueError, OSError):
        raise Refused("this is not a zip file")
    with archive:
        if len(members) > MOST_FILES:
            raise Refused(f"more than {MOST_FILES} files")
        if sum(m.file_size for m in members) > MOST_BYTES:
            raise Refused("larger than 1 GB when unpacked")
        files, links, skipped = {}, {}, 0
        try:
            for member in members:
                # Older Windows tools write \ between folders.
                path = posixpath.normpath(member.filename.replace("\\", "/"))
                if path.startswith(("/", "../")) or path == ".." or "__MACOSX" in path or posixpath.basename(path).startswith("._"):
                    continue
                if member.flag_bits & 1:
                    raise Refused("the zip has a password")
                if member.file_size > ONE_FILE:
                    skipped += 1
                    continue
                name = posixpath.basename(path)
                data = archive.read(member)
                if (member.external_attr >> 16) & 0o170000 == 0o120000:
                    links[path] = data.decode(errors="replace")
                elif name == "index.theme":
                    files[path] = data
                elif picture(data):
                    files[path] = data
                elif name.lower().endswith((".svg", ".png")) and len(data) < 300 and b"<" not in data:
                    links[path] = data.decode(errors="replace").strip()  # a link that Windows made a text file of
                else:
                    skipped += not name.lower().endswith((".md", ".txt", ".cache", ".license")) and name not in ("LICENSE", "COPYING", "AUTHORS")
        except (zipfile.BadZipFile, NotImplementedError, RuntimeError, EOFError, OSError, ValueError):
            raise Refused("the zip is damaged, or packed in a way that is not supported")
    roots = [posixpath.dirname(p) for p in files if posixpath.basename(p) == "index.theme"]
    roots = [r for r in roots if directories(files[posixpath.join(r, "index.theme")])]
    out = {}
    names = pack(files, links, roots, out, fallback) if roots else loose(files, title, out, fallback)
    pictures = sum(kind in ("file", "link") for kind, _ in out.values()) - len(names)
    if pictures < 1:
        raise Refused("there are no .svg or .png pictures in it")
    gnome_names(out)
    # Packs hold the same picture under many names. One copy and links are much smaller.
    first = {}
    for path in sorted(out):
        kind, data = out[path]
        if kind == "file" and not path.endswith("/index.theme"):
            theme = path.split("/")[0]
            original = first.setdefault((theme, data), path)
            if original != path:
                out[path] = ("link", posixpath.relpath(original, posixpath.dirname(path)))
    return out, names, {"pictures": pictures, "skipped": skipped}


def gnome_names(out):
    """Give GNOME's programs the icon that a pack has under the general name."""
    have = {(path.split("/")[0], posixpath.basename(path).rsplit(".", 1)[0]) for path in out}
    for path in sorted(out):
        folder, name = posixpath.split(path)
        stem, _, ending = name.rpartition(".")
        for program, general in SAME.items():
            if stem == general and (path.split("/")[0], program) not in have:
                out.setdefault(f"{folder}/{program}.{ending}", ("link", name))


def reader(data):
    ini = configparser.RawConfigParser(strict=False, interpolation=None, delimiters=("=",), comment_prefixes=("#",))
    ini.optionxform = str
    try:
        ini.read_string(data.decode("utf-8", "replace").lstrip("\ufeff"))
    except configparser.Error:
        return None
    return ini


def written(ini):
    text = io.StringIO()
    ini.write(text, space_around_delimiters=False)
    return text.getvalue().encode()


def directories(data):
    ini = reader(data)
    return ini.get("Icon Theme", "Directories", fallback="") if ini else ""


def inherits(ini, me, fallback, own=()):
    """Whatever a pack lacks comes from what it names itself, and then from the fallback."""
    asked = [n.strip() for n in ini.get("Icon Theme", "Inherits", fallback="").split(",") if n.strip() and n.strip() != "hicolor"]
    asked = [safe(n) if n in own else n for n in asked]
    return ",".join(dict.fromkeys(n for n in [*asked, *fallback, "hicolor"] if n != me))


def is_dark(name):
    return "dark" in name.lower()


def best(names, dark):
    """The theme for the chosen colour: packs often come in pairs, such as Name and Name-dark."""
    fits = [n for n in names if is_dark(n) == dark]
    return min(fits or names, key=lambda n: (len(n), n))


def pack(files, links, roots, out, fallback):
    """An icon pack: copy its theme folders."""
    names = {}
    for root in sorted(roots):
        name = safe(posixpath.basename(root) or "Icons")
        while name in names.values():
            name += "-2"
        names[root] = name
    own = {posixpath.basename(r) for r in roots}
    where = {}  # old path -> new path, to follow links with
    for path in [*files, *links]:
        root = max((r for r in roots if path.startswith(r + "/") or not r), key=len, default=None)
        if root is None:
            continue
        inside = path[len(root) + 1:] if root else path
        if re.fullmatch(r"[^\x00-\x1f\x7f]+", inside):
            where[path] = names[root] + "/" + inside
    for path, data in files.items():
        if path not in where:
            continue
        if posixpath.basename(path) == "index.theme":
            if posixpath.dirname(path) not in names:
                continue
            ini = reader(data)
            name = names[posixpath.dirname(path)]
            ini.set("Icon Theme", "Inherits", inherits(ini, name, fallback, own))
            data = written(ini)
        out[where[path]] = ("file", data)
    # A link can also stand for a whole folder: "scalable@2x" is often a link to "scalable".
    for path in list(where):
        folder, new = posixpath.dirname(path), posixpath.dirname(where[path])
        while folder and new and folder not in where:
            where[folder] = new
            folder, new = posixpath.dirname(folder), posixpath.dirname(new)
    for path in links:
        target = follow(path, files, links, where)
        if path in where and target in where and not (where[path] + "/").startswith(where[target] + "/"):
            out[where[path]] = ("link", posixpath.relpath(where[target], posixpath.dirname(where[path])))
    return sorted(names.values())


def follow(path, files, links, known):
    for _ in range(10):
        if path not in links:
            return path if path in files or path in known else None
        path = posixpath.normpath(posixpath.join(posixpath.dirname(path), links[path].replace("\\", "/")))
    return None


def loose(files, title, out, fallback):
    """Just pictures: one theme of them, by file name."""
    name = safe(title) if title else OWN
    sizes = set()
    for path, data in files.items():
        kind = picture(data)
        if not kind:
            continue
        stem = re.sub(r"[^A-Za-z0-9._+-]+", "-", posixpath.basename(path).rsplit(".", 1)[0]).strip("-")
        if not stem:
            continue
        folder = "scalable" if kind == "svg" else str(min(max(png_size(data), 8), 1024))
        sizes.add(folder)
        out[f"{name}/{folder}/{stem}.{kind}"] = ("file", data)
    order = sorted(sizes, key=lambda s: -1 if s == "scalable" else int(s))
    ini = reader(b"[Icon Theme]\n")
    lines = ["[Icon Theme]", f"Name={name}", "Comment=Made by ISO Builder", f"Inherits={inherits(ini, name, fallback)}",
             "FollowsColorScheme=true", "Example=folder", "Directories=" + ",".join(order)]
    for folder in order:
        lines += ["", f"[{folder}]"]
        lines += ["Size=48", "MinSize=8", "MaxSize=512", "Type=Scalable"] if folder == "scalable" else [f"Size={folder}", "MinSize=8", "MaxSize=512", "Type=Scalable"]
    out[f"{name}/index.theme"] = ("file", written(reader("\n".join(lines).encode())))
    return [name]


def install(out, names, icons):
    """Write the themes. A theme that Ubuntu or another choice already put there stays as it is."""
    for name in names:
        folder = os.path.join(icons, name)
        if os.path.exists(os.path.join(folder, MARK)):
            shutil.rmtree(folder)  # from a build that stopped here
        if os.path.lexists(folder):
            raise Refused(f"the image already has an icon theme named {name}; rename the folder in the zip")
        os.makedirs(folder)
        open(os.path.join(folder, MARK), "w").close()
    for path in sorted(out):
        kind, data = out[path]
        file = os.path.join(icons, path)
        os.makedirs(os.path.dirname(file), exist_ok=True)
        if kind == "link":
            os.symlink(data, file)
        else:
            with open(file, "wb") as f:
                f.write(data)


def main(argv):
    if len(argv) != 6 or argv[5] not in ("dark", "light"):
        sys.exit(__doc__)
    source, icons, link, fallback, colour = argv[1:]
    os.umask(0o022)
    try:
        out, names, facts = tidy(source, link + "-pictures", [n for n in fallback.split(",") if n])
        install(out, names, icons)
    except Refused as why:
        sys.exit(f"{os.path.basename(source)}: {why}")
    chosen = best(names, colour == "dark")
    if chosen != link:
        path = os.path.join(icons, link)
        if os.path.islink(path):
            os.unlink(path)
        os.symlink(chosen, path)
    print(f"{chosen}: {facts['pictures']} pictures" + (f", {facts['skipped']} other files left out" if facts["skipped"] else ""))


if __name__ == "__main__":
    main(sys.argv)
