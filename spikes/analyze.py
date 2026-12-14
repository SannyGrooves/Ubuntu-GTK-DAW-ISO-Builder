#!/usr/bin/env python3
"""Spike analysis: write analysis.json from an extracted ISO tree, merged root and live layer.
Usage: analyze.py ISO_TREE ROOT LIVE"""
import glob
import json
import os
import re
import sys

iso, root, live = sys.argv[1:4]


def read(path, default=""):
    try:
        with open(path, encoding="utf-8", errors="replace") as fh:
            return fh.read()
    except OSError:
        return default


def dpkg_versions(status_text, names):
    out, pkg, state = {}, None, ""
    for line in status_text.splitlines() + [""]:
        if line.startswith("Package: "):
            pkg = line.split(": ", 1)[1]
        elif line.startswith("Status: "):
            state = line
        elif line.startswith("Version: ") and pkg in names and "installed" in state and "not-installed" not in state:
            out[pkg] = line.split(": ", 1)[1]
    return out


status = read(os.path.join(root, "var/lib/dpkg/status"))
wanted = ["gnome-shell", "gdm3", "pipewire", "wireplumber", "systemd", "apt", "libglib2.0-0t64",
          "casper", "xserver-xorg-core", "gnome-shell-extension-ubuntu-dock",
          "gnome-shell-extension-appindicator", "gnome-shell-extension-desktop-icons-ng",
          "gnome-shell-extension-ubuntu-tiling-assistant", "gnome-shell-ubuntu-extensions",
          "gnome-shell-extensions", "power-profiles-daemon", "rtkit", "snapd", "sudo-rs",
          "linux-generic-hwe-24.04", "linux-generic", "ubuntu-desktop-minimal", "ubuntu-desktop"]
versions = dpkg_versions(status, set(wanted))

os_release = dict(re.findall(r'^(\w+)="?([^"\n]*)"?', read(os.path.join(root, "etc/os-release")), re.M))
schemas = os.path.join(root, "usr/share/glib-2.0/schemas")
overrides = {}
for f in sorted(glob.glob(os.path.join(schemas, "*.gschema.override"))):
    text = read(f)
    if "enabled-extensions" in text or "ubuntu-dock" in text or "dash-to-dock" in text:
        overrides[os.path.basename(f)] = text
dock_schemas = sorted(os.path.basename(f) for f in glob.glob(os.path.join(schemas, "*dock*.gschema.xml")))
ext_dir = os.path.join(root, "usr/share/gnome-shell/extensions")
extensions = {}
for meta in sorted(glob.glob(os.path.join(ext_dir, "*/metadata.json"))):
    try:
        m = json.load(open(meta))
        extensions[m.get("uuid")] = {"shell-version": m.get("shell-version"), "settings-schema": m.get("settings-schema")}
    except (OSError, ValueError):
        extensions[os.path.basename(os.path.dirname(meta))] = "unreadable"

kernels = sorted(os.path.basename(k) for k in glob.glob(os.path.join(root, "boot/vmlinuz-*")))
preempt = {}
for cfg in glob.glob(os.path.join(root, "boot/config-*")):
    text = read(cfg)
    preempt[os.path.basename(cfg)] = sorted(set(re.findall(r"^CONFIG_PREEMPT\w*=y", text, re.M)))
if not preempt:  # the config may live only in the modules tree
    for cfg in glob.glob(os.path.join(root, "usr/lib/modules/*/config")):
        preempt[cfg.split("/")[-2]] = sorted(set(re.findall(r"^CONFIG_PREEMPT\w*=y", read(cfg), re.M)))

shadow_candidates = ["usr/share/glib-2.0/schemas/gschemas.compiled", "var/lib/dpkg/status",
                     "etc/dconf", "etc/skel", "etc/passwd", "etc/group", "etc/casper.conf",
                     "usr/share/gnome-shell/extensions", "etc/default/grub", "etc/apt/sources.list.d"]
live_shadow = {p: os.path.lexists(os.path.join(live, p)) for p in shadow_candidates}

isy = read(os.path.join(iso, "casper/install-sources.yaml"))
first = next((l for l in isy.splitlines() if l.strip() and not l.lstrip().startswith("#")), "")
isy_form = "list" if first.startswith("- ") else "dict"

shell_ver = versions.get("gnome-shell", "")
result = {
    "volume_id": re.search(r"Volume Id\s*:\s*(.*)", read(os.path.join(os.path.dirname(iso), "report/pvd_info.txt"))).group(1).strip()
    if os.path.exists(os.path.join(os.path.dirname(iso), "report/pvd_info.txt")) else None,
    "disk_info": read(os.path.join(iso, ".disk/info")).strip(),
    "release": os_release.get("VERSION_ID"),
    "suite": os_release.get("VERSION_CODENAME"),
    "gnome_shell": shell_ver,
    "gnome_shell_major": shell_ver.split(".")[0] if shell_ver else None,
    "packages": versions,
    "install_sources_form": isy_form,
    "casper_files": sorted(os.listdir(os.path.join(iso, "casper"))),
    "apt_sources": sorted(os.listdir(os.path.join(root, "etc/apt/sources.list.d"))),
    "sources_list_present": os.path.exists(os.path.join(root, "etc/apt/sources.list")),
    "schema_overrides_touching_extensions": overrides,
    "dock_schemas": dock_schemas,
    "system_extensions": extensions,
    "kernels": kernels,
    "kernel_preempt_config": preempt,
    "grub_d_present_in_root": os.path.isdir(os.path.join(root, "etc/default/grub.d")),
    "live_layer_has": live_shadow,
}
json.dump(result, sys.stdout, indent=2, sort_keys=True)
print()
