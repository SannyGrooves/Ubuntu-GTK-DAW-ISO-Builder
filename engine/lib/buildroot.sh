# shellcheck shell=bash
# A throw-away copy of the image to compile in: an overlay on top of the root, so compilers and
# headers never reach the image. Sourced after lib.sh by the stages that compile something.
#   build_root_up NAME     mounts it; BUILD_ROOT is its path. Set the EXIT trap first.
#   in_build COMMAND...    runs a command in it, as in_chroot does in the image
#   build_root_down        unmounts and removes it; safe to call twice (use it in the EXIT trap)
BUILD_DIR=""
BUILD_ROOT=""
build_root_up() {
  binds_up || die "chroot is not up"
  BUILD_DIR=$(mktemp -d "${WORK}/$1.XXXXXX")
  BUILD_ROOT="${BUILD_DIR}/root"
  mkdir "${BUILD_DIR}/upper" "${BUILD_DIR}/ovl" "${BUILD_ROOT}"
  mount -t overlay "isobuilder-$1" -o "lowerdir=${ROOT},upperdir=${BUILD_DIR}/upper,workdir=${BUILD_DIR}/ovl" "${BUILD_ROOT}"
  mount --bind /dev "${BUILD_ROOT}/dev"
  mount --bind /dev/pts "${BUILD_ROOT}/dev/pts"
  mount -t proc proc "${BUILD_ROOT}/proc"
  mount -t sysfs sysfs "${BUILD_ROOT}/sys"
  mount -t tmpfs tmpfs "${BUILD_ROOT}/run"
}
in_build() {
  chroot "${BUILD_ROOT}" /usr/bin/env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin HOME=/root LANG=C.UTF-8 DEBIAN_FRONTEND=noninteractive \
    http_proxy="${http_proxy:-}" https_proxy="${https_proxy:-}" no_proxy="${no_proxy:-}" "$@"
}
build_root_unmount() {
  local m
  for m in run sys proc dev/pts dev ""; do
    if mountpoint -q "${BUILD_ROOT}/${m}"; then umount "${BUILD_ROOT}/${m}" || return 1; fi
  done
}
# Nothing is removed while something is still mounted below the folder.
build_root_down() {
  [ -n "${BUILD_DIR}" ] || return 0
  if build_root_unmount; then
    rm -rf "${BUILD_DIR}/upper" "${BUILD_DIR}/ovl"
    rmdir "${BUILD_ROOT}" "${BUILD_DIR}"
    BUILD_DIR=""
  fi
}
