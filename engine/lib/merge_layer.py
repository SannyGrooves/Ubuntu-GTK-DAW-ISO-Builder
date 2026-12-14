#!/usr/bin/env python3
"""Merge an extracted overlay layer (upper) into an extracted lower tree, in place.

Overlay whiteouts in Ubuntu's layered squashfs are character devices 0:0; an opaque
directory carries the xattr trusted.overlay.opaque=y (kernel overlayfs docs). For each
entry in the upper tree, in top-down order:
  * whiteout      -> delete the path in the lower tree;
  * opaque dir    -> empty the lower directory first, then copy;
  * anything else -> replace the lower entry (files, symlinks, dirs, metadata, xattrs).
No loop mounts and no overlayfs mount are used (section 4).
Usage: merge_layer.py LOWER UPPER
"""
import os
import shutil
import stat
import sys


def is_whiteout(st):
    return stat.S_ISCHR(st.st_mode) and st.st_rdev == 0


def is_opaque(path):
    try:
        return os.getxattr(path, "trusted.overlay.opaque", follow_symlinks=False) == b"y"
    except OSError:
        return False


def remove(path):
    if os.path.lexists(path):
        if os.path.isdir(path) and not os.path.islink(path):
            shutil.rmtree(path)
        else:
            os.unlink(path)


def copy_meta(src, dst):
    st = os.lstat(src)
    os.chown(dst, st.st_uid, st.st_gid, follow_symlinks=False)
    if not stat.S_ISLNK(st.st_mode):
        os.chmod(dst, stat.S_IMODE(st.st_mode))
    for name in os.listxattr(src, follow_symlinks=False):
        if name.startswith("trusted.overlay."):
            continue
        os.setxattr(dst, name, os.getxattr(src, name, follow_symlinks=False), follow_symlinks=False)
    os.utime(dst, ns=(st.st_atime_ns, st.st_mtime_ns), follow_symlinks=False)


def main(lower, upper):
    counts = {"whiteouts": 0, "opaque": 0, "entries": 0}
    dirs = []
    for root, subdirs, files in os.walk(upper):
        rel = os.path.relpath(root, upper)
        target_dir = os.path.normpath(os.path.join(lower, rel))
        if rel != ".":
            if os.path.lexists(target_dir) and not (os.path.isdir(target_dir) and not os.path.islink(target_dir)):
                remove(target_dir)
            if is_opaque(root):
                counts["opaque"] += 1
                remove(target_dir)
            os.makedirs(target_dir, exist_ok=True)
            dirs.append((root, target_dir))
        for name in files + [d for d in subdirs if os.path.islink(os.path.join(root, d))]:
            src = os.path.join(root, name)
            dst = os.path.join(target_dir, name)
            st = os.lstat(src)
            remove(dst)
            if is_whiteout(st):
                counts["whiteouts"] += 1
                continue
            counts["entries"] += 1
            if stat.S_ISLNK(st.st_mode):
                os.symlink(os.readlink(src), dst)
            elif stat.S_ISREG(st.st_mode):
                shutil.copyfile(src, dst, follow_symlinks=False)
            else:
                os.mknod(dst, st.st_mode, st.st_rdev)
            copy_meta(src, dst)
        subdirs[:] = [d for d in subdirs if not os.path.islink(os.path.join(root, d))]
    for src, dst in reversed(dirs):  # directory metadata last, deepest first
        copy_meta(src, dst)
    print("merge|passed|whiteouts=%(whiteouts)d opaque=%(opaque)d entries=%(entries)d" % counts)


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
