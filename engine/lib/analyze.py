#!/usr/bin/env python3
"""Write or extend analysis.json, including the release profile ("layout", D-030).
  analyze.py layers PEEK_DIR                               (00-analyze: core layer names, one per line)
  analyze.py iso    PEEK_DIR REPORT_DIR > analysis.json    (00-analyze: small files only)
  analyze.py root   ANALYSIS ROOT LIVE                     (10-extract: adds what needs the trees)
  analyze.py facts  PEEK_DIR > facts.json                  (the inputs of the layout, no ISO content)
  analyze.py layout FACTS.json > layout.json               (fixtures: testdata/layouts)
PEEK_DIR holds .disk/info, casper/install-sources.yaml, casper/*.manifest, the file list and
kernel-config-layer (the layer 00-analyze.sh found the kernel config in).
An ISO whose layout matches no known shape exits 3 with "unknown ISO layout: ..." and is never
guessed at. This file and the layout reader (lget in lib.sh) are the only places that know how
releases differ; the stages read the layout."""
import glob
import json
import os
import re
import sys


# Kernel options the wizard asks about: preempt=full (U4) and the NT sync driver (D-043).
KERNEL_FACTS = r"^CONFIG_(?:(?:PREEMPT\w*|IRQ_FORCED_THREADING)=y|NTSYNC=[ym])"


def read(path, default=""):
    try:
        with open(path, encoding="utf-8", errors="replace") as fh:
            return fh.read()
    except OSError:
        return default


def manifest(text):
    out = {}
    for line in text.splitlines():
        # Layer manifests are diffs ("+name<TAB>version") on 24.04.5.1 and 26.04.1; skip headers and removals.
        if line.startswith(("---", "+++", "-", "@@")):
            continue
        line = line[1:] if line.startswith("+") else line
        parts = line.split()
        if len(parts) >= 2:
            out[parts[0].split(":")[0]] = parts[1]
    return out


# Accepted releases; internal/release is the source and release_test.go keeps this in step (D-027).
SUPPORTED = ["24.04", "24.10", "25.04", "25.10", "26.04", "26.10"]

# Known shapes of the casper layer stack. The published file lists of 24.04 to 26.10 all show the
# first (D-027); 24.04.5.1 and 26.04.1 are fixtures (testdata/layouts).
SHAPES = [{"id": "layered-minimal-standard-live", "base": "minimal", "standard": "minimal.standard",
           "live": "minimal.standard.live"}]
# Layer families next to the core layers. Each is a variant the installer can offer; our changes
# replace the core layers, so the build drops these (SC10). Anything else stops the build.
FAMILIES = {"enhanced-secureboot": "signed snapd system label (TPM-backed encryption); invalid once the layers change"}
LANG = re.compile(r"^(?:[a-z]{2,3}|no-languages)$")
SIDE_EXT = (".squashfs", ".manifest", ".manifest.full", ".size")


class UnknownLayout(Exception):
    pass


def casper_names(files):
    return sorted(f[len("/casper/"):] for f in files if f.startswith("/casper/") and "/" not in f[len("/casper/"):])


def classify_layers(files):
    names = casper_names(files)
    layers = sorted(n[: -len(".squashfs")] for n in names if n.endswith(".squashfs"))
    for shape in SHAPES:
        core = [shape["base"], shape["standard"], shape["live"]]
        if not all(c in layers for c in core):
            continue
        langs, fams, unknown = set(), set(), []
        for layer in layers:
            if layer in core:
                continue
            parent = next((p for p in (shape["standard"], shape["base"]) if layer.startswith(p + ".")), None)
            parts = layer[len(parent) + 1:].split(".") if parent else []
            if len(parts) == 1 and LANG.match(parts[0]):
                langs.add(parts[0])
            elif parts and parts[0] in FAMILIES and (len(parts) == 1 or (len(parts) == 2 and LANG.match(parts[1]))):
                fams.add(parts[0])
            else:
                unknown.append(layer)
        if unknown:
            raise UnknownLayout("layers no known shape has: " + ", ".join(unknown))
        extra = [l for l in layers if l not in core]
        drop = sorted(n for n in names for l in extra if n in [l + e for e in SIDE_EXT])
        return shape, sorted(langs), sorted(fams), drop
    raise UnknownLayout("the casper layers (%s) match no known shape" % (", ".join(layers) or "none"))


def layout(facts):
    """The release profile from facts (see facts_from_peek). Raises UnknownLayout."""
    problems = []
    files = facts["files"]
    shape, langs, fams, drop = classify_layers(files)
    names = casper_names(files)
    for f in ("vmlinuz", "initrd", "install-sources.yaml"):
        if f not in names:
            problems.append("no casper/" + f)
    mformat = facts.get("base_manifest_format") or None
    if mformat not in ("diff", "plain"):
        problems.append("no %s.manifest" % shape["base"])
    # 26.04.1 ships the full lists (.manifest.full) beside the diffs; 24.04.5.1 does not.
    full = all(l + ".manifest.full" in names for l in (shape["base"], shape["standard"], shape["live"]))
    first = facts.get("install_sources_first_line", "")
    form = "list" if first.startswith("- ") else ("dict" if re.match(r"^[a-z_]+:", first) else None)
    if form is None:
        problems.append("install-sources.yaml is neither a list nor a dict")
    if "ubuntu-desktop" not in facts.get("install_sources_ids", []):
        problems.append("install-sources.yaml has no 'ubuntu-desktop' source")
    kl = facts.get("kernel_config_layer", "")
    if kl not in (shape["base"], shape["live"]):
        problems.append("no kernel config in the %s or %s layer" % (shape["live"], shape["base"]))
    if facts.get("release") not in SUPPORTED:
        problems.append("Ubuntu '%s' is not supported (%s: LTS and interim releases only)"
                        % (facts.get("release"), "24.04 to 26.10"))
    if problems:
        raise UnknownLayout("; ".join(problems))
    return {
        "shape": shape["id"],
        "layers": {"base": shape["base"], "standard": shape["standard"], "live": shape["live"]},
        "layer_order": [shape["base"], shape["standard"], shape["live"]],
        "kernel_config_layer": kl,
        "manifest_format": mformat,
        "manifest_full": full,
        "install_sources_form": form,
        "language_layers": langs,
        "extra_layer_families": fams,
        "drop_files": drop,
        "gnome_shell_major": facts.get("gnome_shell_major"),
    }


WANT = ["gnome-shell", "gdm3", "pipewire", "wireplumber", "systemd", "apt", "casper", "xserver-xorg-core",
        "gnome-shell-extension-ubuntu-dock", "gnome-shell-ubuntu-extensions", "gnome-shell-extensions",
        "snapd", "sudo-rs", "linux-generic-hwe-24.04", "linux-generic", "ubuntu-desktop-minimal"]


def peek_files(peek):
    return [l.strip().strip("'") for l in read(os.path.join(peek, "files.txt")).splitlines() if l.strip()]


def release_of(info):
    m = re.match(r'Ubuntu(?:-\w+)? (\d+\.\d+)(?:\.\d+)*(?: LTS)? "(\w+)', info)
    return (m.group(1), m.group(2).lower()) if m else (None, None)


def packages(peek, shape):
    pkgs = {}
    for name in (shape["live"], shape["standard"], shape["base"], "filesystem"):
        for k, v in manifest(read(os.path.join(peek, "casper", name + ".manifest"))).items():
            pkgs.setdefault(k, v)
    return pkgs


def facts_from_peek(peek):
    """Everything the layout is decided from: file names and a few header lines, no ISO content."""
    files = peek_files(peek)
    release, suite = release_of(read(os.path.join(peek, ".disk/info")).strip())
    isy = read(os.path.join(peek, "casper/install-sources.yaml"))
    lines = [l for l in isy.splitlines() if l.strip() and not l.lstrip().startswith("#")]
    shell = ""
    try:
        shape = classify_layers(files)[0]
        shell = packages(peek, shape).get("gnome-shell", "")
        base_head = read(os.path.join(peek, "casper", shape["base"] + ".manifest")).split("\n", 1)[0]
    except UnknownLayout:
        base_head = ""
    return {
        "release": release,
        "suite": suite,
        "files": sorted(f for f in files if f.startswith(("/casper/", "/.disk/"))),
        # 24.04.5.1 and 26.04.1 write each layer's manifest as a diff against the layer below.
        "base_manifest_format": "diff" if base_head.startswith("--- ") else ("plain" if base_head.strip() else ""),
        "install_sources_first_line": lines[0] if lines else "",
        "install_sources_ids": sorted(set(re.findall(r"^\s*(?:- )?id:\s*(\S+)\s*$", isy, re.M))),
        "kernel_config_layer": read(os.path.join(peek, "kernel-config-layer")).strip(),
        "gnome_shell_major": re.split(r"[.~-]", shell)[0] if shell else None,
    }


def unpacked_bytes(listing):
    """Disk use of a squashfs once unpacked, from `unsquashfs -lls`: files rounded up to 4 KiB
    blocks, 4 KiB per directory. Hard links are listed once per name; a large file whose size,
    time and name repeat is counted once (snapd's seed and snaps folders). Within 2 % of du on
    the 24.04.5.1 layers (D-042)."""
    seen, total = set(), 0
    for line in listing.splitlines():
        p = line.split(None, 5)
        if len(p) < 6:
            continue
        if p[0].startswith("d"):
            total += 4096
            continue
        if not p[0].startswith("-") or not p[2].isdigit():
            continue
        size = int(p[2])
        key = (size, p[3], p[4], os.path.basename(p[5].strip()))
        if size > 65536 and key in seen:
            continue
        seen.add(key)
        total += (size + 4095) // 4096 * 4096
    return total


def disk_facts(peek, lay):
    """Sizes the disk plan is computed from (v2 U7, D-042): the ISO, every file in /casper as
    packed in the ISO, and the unpacked size of each core layer (see unpacked_bytes)."""
    packed = {}
    for line in read(os.path.join(peek, "casper-ls.txt")).splitlines():
        m = re.match(r"^\S+\s+\d+\s+\S+\s+\S+\s+(\d+)\s+.*'/casper/([^']+)'$", line.strip())
        if m:
            packed[m.group(2)] = int(m.group(1))
    layers = {}
    for role in ("base", "standard", "live"):
        name = lay["layers"].get(role)
        if not name:
            continue
        size = read(os.path.join(peek, "casper", name + ".unpacked")).strip()
        layers[role] = {"name": name, "packed": packed.get(name + ".squashfs", 0),
                        "unpacked": int(size) if size.isdigit() else 0}
    iso = read(os.path.join(peek, "iso-bytes")).strip()
    return {
        "iso_bytes": int(iso) if iso.isdigit() else 0,
        "squashfs_bytes": sum(v for k, v in packed.items() if k.endswith(".squashfs")),
        "dropped_bytes": sum(packed.get(f, 0) for f in lay.get("drop_files", [])),
        "layers": layers,
    }


def iso_mode(peek, report):
    info = read(os.path.join(peek, ".disk/info")).strip()
    release, suite = release_of(info)
    facts = facts_from_peek(peek)
    lay = layout(facts)
    pkgs = packages(peek, lay["layers"])
    shell = pkgs.get("gnome-shell", "")
    files = peek_files(peek)
    layers = sorted(os.path.basename(f)[: -len(".squashfs")] for f in files
                    if f.startswith("/casper/") and f.endswith(".squashfs"))
    pvd = read(os.path.join(report, "pvd_info.txt"))
    vol = re.search(r"Volume Id\s*:\s*(.*)", pvd)
    kcfg = read(os.path.join(peek, "kernel-config"))
    preempt = {lay["kernel_config_layer"] + ":boot/config": sorted(set(re.findall(KERNEL_FACTS, kcfg, re.M)))} if kcfg else {}
    el = [l for l in read(os.path.join(report, "el_torito.txt")).splitlines() if l.strip()]
    return {
        "volume_id": vol.group(1).strip() if vol else None,
        "disk_info": info,
        "release": release,
        "suite": suite,
        "gnome_shell": shell,
        "gnome_shell_major": re.split(r"[.~-]", shell)[0] if shell else None,
        "install_sources_form": lay["install_sources_form"],
        "layers": layers,
        "layout": lay,
        "packages": {k: pkgs[k] for k in WANT if k in pkgs},
        "has_xorg": "xserver-xorg-core" in pkgs,
        "el_torito": el,
        "kernel_preempt_config": preempt,
        "disk": disk_facts(peek, lay),
    }


def root_mode(analysis, root, live):
    a = json.load(open(analysis))
    try:
        mode = json.load(open(os.path.join(root, "usr/share/gnome-shell/modes/ubuntu.json")))
        a["ubuntu_enabled_extensions"] = mode.get("enabledExtensions", [])
    except (OSError, ValueError):
        a["ubuntu_enabled_extensions"] = []
    schemas = os.path.join(root, "usr/share/glib-2.0/schemas")
    a["dock_schemas"] = sorted(os.path.basename(f) for f in glob.glob(os.path.join(schemas, "*dock*.gschema.xml")))
    preempt = {}
    for base in (root, live):
        for cfg in glob.glob(os.path.join(base, "boot/config-*")) + glob.glob(os.path.join(base, "usr/lib/modules/*/config")):
            preempt[cfg.replace(base, "", 1)] = sorted(set(re.findall(KERNEL_FACTS, read(cfg), re.M)))
    a.setdefault("kernel_preempt_config", {}).update(preempt)
    a["grub_d_present_in_root"] = os.path.isdir(os.path.join(root, "etc/default/grub.d"))
    shadow = ["usr/share/glib-2.0/schemas/gschemas.compiled", "var/lib/dpkg/status", "etc/dconf", "etc/skel",
              "etc/passwd", "etc/group", "usr/share/gnome-shell/extensions", "var/lib/snapd/seed/seed.yaml"]
    a["live_layer_has"] = {p: os.path.lexists(os.path.join(live, p)) for p in shadow}
    # apt sources that point at the installer medium (file:///cdrom, cdrom:): the ISO is not
    # mounted in the chroot, so 20-chroot-up.sh parks them for the build (D-022).
    park = []
    for f in sorted(glob.glob(os.path.join(root, "etc/apt/sources.list.d/*.sources")) +
                    glob.glob(os.path.join(root, "etc/apt/sources.list.d/*.list"))):
        if re.search(r"file:/+cdrom|cdrom:", read(f)):
            park.append(os.path.relpath(f, root))
    a.setdefault("layout", {})["park_apt_sources"] = park
    json.dump(a, open(analysis, "w"), indent=2, sort_keys=True)


def main():
    mode = sys.argv[1]
    if mode == "unpacked":
        print(unpacked_bytes(sys.stdin.read()))
        return
    try:
        if mode == "layers":
            shape = classify_layers(peek_files(sys.argv[2]))[0]
            print("\n".join([shape["base"], shape["standard"], shape["live"]]))
        elif mode == "iso":
            json.dump(iso_mode(sys.argv[2], sys.argv[3]), sys.stdout, indent=2, sort_keys=True)
            print()
        elif mode == "facts":
            json.dump(facts_from_peek(sys.argv[2]), sys.stdout, indent=2, sort_keys=True)
            print()
        elif mode == "layout":
            json.dump(layout(json.load(open(sys.argv[2], encoding="utf-8"))), sys.stdout, indent=2, sort_keys=True)
            print()
        else:
            root_mode(sys.argv[2], sys.argv[3], sys.argv[4])
    except UnknownLayout as e:
        print("unknown ISO layout: %s" % e, file=sys.stderr)
        sys.exit(3)


main()
