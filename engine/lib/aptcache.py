#!/usr/bin/env python3
"""Offline cache of a third-party apt repository's packages (v2 U4, D-031): WineHQ.

  aptcache.py fetch  DIR URL SUITE ARCHS KEYRING PKG=VER...   (network; skipped when DIR verifies)
  aptcache.py verify DIR KEYRING                              (offline; exit 4 on any mismatch)
  aptcache.py repo   DIR KEYRING OUT                          (verify, then write a flat repo in OUT)

DIR keeps the repository's signed InRelease, the Packages indexes it names and each .deb under
debs/<sha256>.deb, plus manifest.json (what was asked for and what was resolved). Every use checks
the whole chain again, offline: the InRelease signature against the pinned key (gpgv), each
Packages file against the InRelease SHA256, each .deb against its Packages SHA256 and size. A
changed or added byte anywhere stops the build ("sha256 mismatch", exit 4).

Only packages of the repository itself are cached: a dependency the repository does not carry
(an Ubuntu library) comes from the Ubuntu archive at the build's apt snapshot. The repository's
dependencies between its own packages are exact versions (WineHQ: "wine-staging (= 9.21~noble-1)").
ARCHS is comma-separated (amd64 or amd64,i386); PKG may carry :ARCH."""
import gzip
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile


class Mismatch(Exception):
    pass


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for b in iter(lambda: fh.read(1 << 20), b""):
            h.update(b)
    return h.hexdigest()


def curl(url, dest):
    subprocess.run(["curl", "--proto", "=https", "--tlsv1.2", "-fsSL", "--retry", "4", "--retry-delay", "3",
                    "--connect-timeout", "20", "-o", dest, url], check=True)


def gpgv(keyring, inrelease):
    """The signed text of InRelease, after gpgv accepted its signature with the pinned key."""
    out = tempfile.NamedTemporaryFile(delete=False)
    out.close()
    try:
        r = subprocess.run(["gpgv", "--keyring", os.path.abspath(keyring), "--output", out.name, inrelease],
                           stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        if r.returncode != 0:
            raise Mismatch("InRelease: bad signature (gpgv): " + r.stderr.decode(errors="replace").strip()[-300:])
        return open(out.name, encoding="utf-8").read()
    finally:
        os.unlink(out.name)


def release_sums(text):
    """{path: (sha256, size)} from the SHA256 section of a Release file."""
    sums, on = {}, False
    for line in text.splitlines():
        if not line.startswith(" "):
            on = line.strip() == "SHA256:"
            continue
        if on:
            parts = line.split()
            if len(parts) == 3:
                sums[parts[2]] = (parts[0], int(parts[1]))
    return sums


def stanzas(text):
    for block in text.split("\n\n"):
        d, key = {}, None
        for line in block.splitlines():
            if line.startswith((" ", "\t")) and key:
                d[key] += "\n" + line
            elif ": " in line or line.endswith(":"):
                key, _, val = line.partition(":")
                d[key] = val.strip()
        if "Package" in d:
            yield d


def index_name(arch):
    return "main/binary-%s/Packages.gz" % arch


def load_indexes(d, keyring, archs):
    """Check InRelease and the Packages indexes in d; return {(name, arch): {version: stanza}}."""
    rel = release_sums(gpgv(keyring, os.path.join(d, "InRelease")))
    table = {}
    for arch in archs:
        name = index_name(arch)
        path = os.path.join(d, name.replace("/", "_"))
        want = rel.get(name)
        if not want:
            raise Mismatch("InRelease lists no %s" % name)
        if sha256(path) != want[0] or os.path.getsize(path) != want[1]:
            raise Mismatch("sha256 mismatch: %s does not match InRelease" % name)
        for s in stanzas(gzip.open(path, "rt", encoding="utf-8").read()):
            table.setdefault((s["Package"], s.get("Architecture", arch)), {})[s["Version"]] = s
    return table


DEP = re.compile(r"^\s*([a-z0-9][a-z0-9+.-]*)(?::([a-z0-9]+))?\s*(?:\(\s*(<<|<=|=|>=|>>)\s*([^)\s]+)\s*\))?\s*$")


def resolve(table, archs, wanted):
    """Closure of wanted (name[:arch]=version) over the repository's own packages."""
    chosen, todo = {}, []
    for w in wanted:
        name, _, ver = w.partition("=")
        name, _, arch = name.partition(":")
        arch = arch or archs[0]
        if ver not in table.get((name, arch), {}) and ver in table.get((name, "all"), {}):
            arch = "all"
        if ver not in table.get((name, arch), {}):
            raise Mismatch("the repository does not offer %s:%s %s" % (name, arch, ver))
        todo.append((name, arch, ver))
    while todo:
        name, arch, ver = todo.pop()
        if (name, arch) in chosen:
            if chosen[(name, arch)]["Version"] != ver:
                raise Mismatch("%s:%s wanted at %s and %s" % (name, arch, chosen[(name, arch)]["Version"], ver))
            continue
        s = table[(name, arch)][ver]
        chosen[(name, arch)] = s
        for field in ("Pre-Depends", "Depends", "Recommends"):
            for group in filter(None, (g.strip() for g in s.get(field, "").split(","))):
                for alt in group.split("|"):
                    m = DEP.match(alt)
                    if not m:
                        raise Mismatch("cannot read dependency %r of %s" % (alt, name))
                    dn, darch, op, dver = m.groups()
                    cands = [a for a in ([darch] if darch and darch != "any" else [arch, "all"] + archs) if (dn, a) in table]
                    if not cands:
                        continue  # not in this repository: Ubuntu provides it
                    da = cands[0]
                    if op == "=":
                        if dver not in table[(dn, da)]:
                            raise Mismatch("%s needs %s (= %s), which the repository does not offer" % (name, dn, dver))
                        todo.append((dn, da, dver))
                    elif op is None and len(table[(dn, da)]) == 1:
                        todo.append((dn, da, next(iter(table[(dn, da)]))))
                    else:
                        raise Mismatch("%s depends on %s %s %s inside the repository; only exact versions are cached"
                                       % (name, dn, op or "(any version)", dver or ""))
                    break
    return [chosen[k] for k in sorted(chosen)]


def verify(d, keyring):
    m = json.load(open(os.path.join(d, "manifest.json"), encoding="utf-8"))
    table = load_indexes(d, keyring, m["archs"])
    got = resolve(table, m["archs"], m["wanted"])
    if [(s["Package"], s["Architecture"], s["Version"]) for s in got] != [(e["package"], e["arch"], e["version"]) for e in m["debs"]]:
        raise Mismatch("manifest.json does not match the signed indexes")
    for s in got:
        path = os.path.join(d, "debs", s["SHA256"] + ".deb")
        if not os.path.isfile(path):
            raise Mismatch("missing from the cache: %s %s" % (s["Package"], s["Version"]))
        if sha256(path) != s["SHA256"] or os.path.getsize(path) != int(s["Size"]):
            raise Mismatch("sha256 mismatch: %s %s (%s)" % (s["Package"], s["Version"], path))
    return m, got


def fetch(d, url, suite, archs, keyring, wanted):
    want = {"url": url, "suite": suite, "archs": archs, "wanted": sorted(wanted)}
    try:
        m = json.load(open(os.path.join(d, "manifest.json"), encoding="utf-8"))
    except (OSError, ValueError):
        m = None
    if m is not None and {k: m.get(k) for k in want} == want:
        # The same request was cached before: it must verify. A cache that fails is never
        # replaced behind the user's back; it may have been tampered with.
        _, got = verify(d, keyring)
        return "cached, %d packages verified" % len(got)
    tmp = d + ".part"
    shutil.rmtree(tmp, ignore_errors=True)
    os.makedirs(os.path.join(tmp, "debs"))
    base = url.rstrip("/") + "/dists/" + suite + "/"
    curl(base + "InRelease", os.path.join(tmp, "InRelease"))
    for arch in archs:
        curl(base + index_name(arch), os.path.join(tmp, index_name(arch).replace("/", "_")))
    table = load_indexes(tmp, keyring, archs)
    got = resolve(table, archs, wanted)
    old = os.path.join(d, "debs")
    for s in got:
        dest = os.path.join(tmp, "debs", s["SHA256"] + ".deb")
        prev = os.path.join(old, s["SHA256"] + ".deb")
        if os.path.isfile(prev) and sha256(prev) == s["SHA256"]:
            shutil.copy2(prev, dest)
        else:
            curl(url.rstrip("/") + "/" + s["Filename"], dest)
        if sha256(dest) != s["SHA256"] or os.path.getsize(dest) != int(s["Size"]):
            raise Mismatch("sha256 mismatch: downloaded %s %s" % (s["Package"], s["Version"]))
    want["debs"] = [{"package": s["Package"], "arch": s["Architecture"], "version": s["Version"],
                     "sha256": s["SHA256"], "size": int(s["Size"]), "filename": s["Filename"]} for s in got]
    with open(os.path.join(tmp, "manifest.json"), "w", encoding="utf-8") as fh:
        json.dump(want, fh, indent=2, sort_keys=True)
    shutil.rmtree(d, ignore_errors=True)
    os.rename(tmp, d)
    verify(d, keyring)
    return "downloaded, %d packages verified" % len(got)


def repo(d, keyring, out):
    """A flat apt repository (Packages + .debs) in out, made only from verified files."""
    _, got = verify(d, keyring)
    shutil.rmtree(out, ignore_errors=True)
    os.makedirs(out)
    lines = []
    for s in got:
        name = "%s_%s_%s.deb" % (s["Package"], s["Version"].replace(":", "%3a"), s["Architecture"])
        shutil.copy2(os.path.join(d, "debs", s["SHA256"] + ".deb"), os.path.join(out, name))
        st = dict(s)
        st["Filename"] = "./" + name
        lines.append("\n".join("%s: %s" % (k, v) for k, v in st.items()))
    with open(os.path.join(out, "Packages"), "w", encoding="utf-8") as fh:
        fh.write("\n\n".join(lines) + "\n")
    return "%d packages" % len(got)


def main():
    mode, d = sys.argv[1], sys.argv[2]
    try:
        if mode == "fetch":
            print(fetch(d, sys.argv[3], sys.argv[4], sys.argv[5].split(","), sys.argv[6], sys.argv[7:]))
        elif mode == "verify":
            _, got = verify(d, sys.argv[3])
            print("%d packages verified" % len(got))
        elif mode == "repo":
            print(repo(d, sys.argv[3], sys.argv[4]))
        else:
            sys.exit("usage: see the docstring")
    except Mismatch as e:
        print(str(e), file=sys.stderr)
        sys.exit(4)
    except subprocess.CalledProcessError as e:
        print("download failed: %s" % " ".join(e.cmd[-1:]), file=sys.stderr)
        sys.exit(5)


main()
