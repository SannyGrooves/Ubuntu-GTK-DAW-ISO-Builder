#!/usr/bin/env python3
"""Renders the program schematic tree for the marketing page.

Takes docs/schematics/current.dot, drops the engineering annotations (the red problem markers
and the analysis title), restyles it in WhiteSur colours and writes marketing/assets/schematic-tree.svg.
Needs Graphviz (`dot`).  Usage: python3 marketing/render-schematic.py
"""
import pathlib
import re
import subprocess

root = pathlib.Path(__file__).resolve().parent.parent
src = (root / "docs" / "schematics" / "current.dot").read_text(encoding="utf-8")

# Problem markers: <br/><font color="#c0392b"><b>[P..] ...</b></font>
src = re.sub(r'<br/><font color="#c0392b">.*?</font>', "", src, flags=re.S)
# Graph title from the analysis
src = re.sub(r'label="Ubuntu GTK DAW ISO Builder: program schematic tree[^"]*"', 'label=""', src, flags=re.S)
# WhiteSur palette: light panels, blue accent, GNOME-era sans
src = src.replace('fontname="Helvetica"', 'fontname="Inter, Cantarell, Helvetica"')
src = src.replace('fillcolor="#f4f6f8", color="#5b6b7a"', 'fillcolor="#ffffff", color="#c7c7cc", penwidth=1.2')
src = src.replace('fillcolor="#e3edf7"', 'fillcolor="#e5f0ff"')
src = src.replace('fillcolor="#e8f5e9"', 'fillcolor="#e3f7e8"')
src = src.replace('color="#3b6ea5"', 'color="#0860f2"; fontcolor="#0860f2"')
src = src.replace('color="#8e5b2f"', 'color="#ff9500"; fontcolor="#c46a00"')
src = src.replace('edge  [color="#7a8794"', 'edge  [color="#8e8e93"')
src = src.replace("graph [rankdir=TB,", 'graph [rankdir=TB, bgcolor="transparent", pad=0.3,')

out = root / "marketing" / "assets" / "schematic-tree.svg"
svg = subprocess.run(["dot", "-Tsvg"], input=src.encode(), capture_output=True, check=True).stdout
out.write_bytes(svg)
print(f"wrote {out.relative_to(root)} ({len(svg)} bytes)")
