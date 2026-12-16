# Writes a zip with sorted entries, a fixed date and mode 0644, so the same tree gives the same bytes.
#   python3 -I detzip.py <dir> <out.zip>
import os, sys, zipfile
src, out = sys.argv[1], sys.argv[2]
files = []
for root, dirs, fs in os.walk(src):
    dirs.sort()
    for f in sorted(fs):
        p = os.path.join(root, f)
        files.append((os.path.relpath(p, src), p))
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
    for rel, p in sorted(files):
        zi = zipfile.ZipInfo(rel, date_time=(2026, 1, 1, 0, 0, 0))
        zi.external_attr = 0o644 << 16
        zi.compress_type = zipfile.ZIP_DEFLATED
        z.writestr(zi, open(p, "rb").read())
