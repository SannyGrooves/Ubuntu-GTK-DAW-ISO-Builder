#!/usr/bin/env python3
"""Write or extend analysis.json.
  analyze.py iso  PEEK_DIR REPORT_DIR > analysis.json     (00-analyze: small files only)
  analyze.py root ANALYSIS ROOT LIVE                       (10-extract: adds what needs the trees)
PEEK_DIR holds .disk/info, casper/install-sources.yaml, casper/*.manifest and the file list."""
import glob
import json
import os
import re
import sys


def read(path, default=""):
    try:
        with open(path, encoding="utf-8", errors="replace") as fh:
            return fh.read()
    except OSError:
        return default


def manifest(text):
    out = {}
    for line in text.splitlines():
        # 26.04 manifests are unified diffs ("+name<TAB>version"); skip headers and removals.
        if line.startswith(("---", "+++", "-", "@@")):
            continue
        line = line[1:] if line.startswith("+") else line
        parts = line.split()
        if len(parts) >= 2:
            out[parts[0].split(":")[0]] = parts[1]
    return out


WANT = ["gnome-shell", "gdm3", "pipewire", "wireplumber", "systemd", "apt", "casper", "xserver-xorg-core",
        "gnome-shell-extension-ubuntu-dock", "gnome-shell-ubuntu-extensions", "gnome-shell-extensions",
        "snapd", "sudo-rs", "linux-generic-hwe-24.04", "linux-generic", "ubuntu-desktop-minimal"]


def iso_mode(peek, report):
    info = read(os.path.join(peek, ".disk/info")).strip()
    m = re.match(r'Ubuntu(?:-\w+)? (\d+\.\d+)(?:\.\d+)*(?: LTS)? "(\w+)', info)
    release, suite = (m.group(1), m.group(2).lower()) if m else (None, None)
    pkgs = {}
    for name in ("minimal.standard.live.manifest", "minimal.standard.manifest", "minimal.manifest", "filesystem.manifest"):
        for k, v in manifest(read(os.path.join(peek, "casper", name))).items():
            pkgs.setdefault(k, v)
    shell = pkgs.get("gnome-shell", "")
    isy = read(os.path.join(peek, "casper/install-sources.yaml"))
    first = next((l for l in isy.splitlines() if l.strip() and not l.lstrip().startswith("#")), "")
    files = [l.strip().strip("'") for l in read(os.path.join(peek, "files.txt")).splitlines() if l.strip()]
    layers = sorted(os.path.basename(f)[: -len(".squashfs")] for f in files
                    if f.startswith("/casper/") and f.endswith(".squashfs"))
    pvd = read(os.path.join(report, "pvd_info.txt"))
    vol = re.search(r"Volume Id\s*:\s*(.*)", pvd)
    kcfg = read(os.path.join(peek, "kernel-config"))
    preempt = {"live:boot/config": sorted(set(re.findall(r"^CONFIG_(?:PREEMPT\w*|IRQ_FORCED_THREADING)=y", kcfg, re.M)))} if kcfg else {}
    el = [l for l in read(os.path.join(report, "el_torito.txt")).splitlines() if l.strip()]
    return {
        "volume_id": vol.group(1).strip() if vol else None,
        "disk_info": info,
        "release": release,
        "suite": suite,
        "gnome_shell": shell,
        "gnome_shell_major": re.split(r"[.~-]", shell)[0] if shell else None,
        "install_sources_form": "list" if first.startswith("- ") else ("dict" if first else None),
        "layers": layers,
        "packages": {k: pkgs[k] for k in WANT if k in pkgs},
        "has_xorg": "xserver-xorg-core" in pkgs,
        "el_torito": el,
        "kernel_preempt_config": preempt,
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
            preempt[cfg.replace(base, "", 1)] = sorted(set(re.findall(r"^CONFIG_(?:PREEMPT\w*|IRQ_FORCED_THREADING)=y", read(cfg), re.M)))
    a.setdefault("kernel_preempt_config", {}).update(preempt)
    a["grub_d_present_in_root"] = os.path.isdir(os.path.join(root, "etc/default/grub.d"))
    shadow = ["usr/share/glib-2.0/schemas/gschemas.compiled", "var/lib/dpkg/status", "etc/dconf", "etc/skel",
              "etc/passwd", "etc/group", "usr/share/gnome-shell/extensions", "var/lib/snapd/seed/seed.yaml"]
    a["live_layer_has"] = {p: os.path.lexists(os.path.join(live, p)) for p in shadow}
    json.dump(a, open(analysis, "w"), indent=2, sort_keys=True)


if sys.argv[1] == "iso":
    json.dump(iso_mode(sys.argv[2], sys.argv[3]), sys.stdout, indent=2, sort_keys=True)
    print()
else:
    root_mode(sys.argv[2], sys.argv[3], sys.argv[4])
