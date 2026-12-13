#!/usr/bin/env python3
"""Rewrite casper/install-sources.yaml to one merged source (SC10).

24.04 ships a YAML list (one entry per source); the rewrite keeps the list form, keeps the
'ubuntu-desktop' entry (the full layered source), makes it the default, points it at the
merged layer, drops 'preinstalled_langs' (subiquity then uses the path as is instead of a
per-language layer: subiquity/models/source.py, read 2026-12-13) and updates 'size'.
The 26.04 dict form (version 2, kernel, sources, variations) is handled in Phase 2; the
spike refuses it rather than guess.
Usage: install_sources.py PATH SIZE_BYTES
"""
import sys

path, size = sys.argv[1], int(sys.argv[2])
text = open(path, encoding="utf-8").read()
first = next(l for l in text.splitlines() if l.strip() and not l.lstrip().startswith("#"))
if not first.startswith("- "):
    sys.exit("install-sources|failed|dict form (26.04) is not handled by the spike")

# Minimal, explicit writer for the known 24.04 shape; values copied from the stock entry.
out = """- default: true
  description:
    en: Ubuntu Desktop with the ISO Builder customizations.
  id: ubuntu-desktop
  locale_support: langpack
  name:
    en: Ubuntu Desktop
  path: minimal.standard.squashfs
  size: %d
  type: fsimage-layered
  variant: desktop
""" % size
if "id: ubuntu-desktop\n" not in text:
    sys.exit("install-sources|failed|no ubuntu-desktop entry in the source list")
open(path + ".orig", "w", encoding="utf-8").write(text)
open(path, "w", encoding="utf-8").write(out)
print("install-sources|passed|one source, list form kept, size %d" % size)
