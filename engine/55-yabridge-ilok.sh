#!/usr/bin/env bash
# yabridge (released 5.1.1 only, SC6) system-wide, and for iLok a Wine 9.4 of its own in
# /opt/wine-9.4. The iLok first-login script is an overlay file (SC7: experimental, PACE's
# installer is never bundled).
STAGE=yabridge-ilok
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
if [ "$(jget wine.options.yabridge)" = true ]; then
  [ -f "${CACHE}/yabridge.tar.gz" ] || die "yabridge not fetched"
  tmp=$(mktemp -d)
  tar -xzf "${CACHE}/yabridge.tar.gz" -C "${tmp}"
  src="${tmp}/yabridge"
  [ -x "${src}/yabridgectl" ] || die "unexpected yabridge archive layout"
  # Packaged layout: binaries in /usr/bin, plugin libraries in /usr/lib (yabridge README).
  for f in "${src}"/yabridgectl "${src}"/yabridge-host*; do install -m 0755 "${f}" "${ROOT}/usr/bin/"; done
  for f in "${src}"/*.so; do install -m 0644 "${f}" "${ROOT}/usr/lib/"; done
  mkdir -p "${ROOT}/usr/share/doc/${OS_ID}-yabridge"
  printf 'yabridge %s, GPL-3.0-or-later. Source: https://github.com/robbert-vdh/yabridge\n' "$(jget wine.yabridge_version)" \
    > "${ROOT}/usr/share/doc/${OS_ID}-yabridge/README"
  rm -rf "${tmp}"
  progress running "yabridge installed"
fi
# iLok runs under Wine 9.4, built from the official source tag (WineHQ has no 9.4 package for
# these releases). The compiler and the -dev packages go into a throw-away overlay on top of the
# image, so the image itself only gains /opt/wine-9.4.
if [ "$(jget wine.options.ilok)" = true ]; then
  binds_up || die "chroot is not up"
  ver=9.4
  src="${CACHE}/wine-ilok-src"
  [ -f "${src}/configure" ] || die "the Wine ${ver} source is not fetched"
  commit=$(git -C "${src}" rev-parse HEAD)
  log="${REPORT}/wine-ilok.log"
  # The compiled Wine is kept in the cache, keyed by the source commit, the suite, the build
  # packages and the configure options, so a
  # rebuild of the image does not compile it again. Its sha256 is checked before every use, and a
  # mismatch stops the build like any other cache file (D-031).
  build_pkgs="build-essential flex bison gcc-mingw-w64 pkg-config libfreetype-dev libfontconfig-dev libx11-dev libxext-dev libxrandr-dev libxrender-dev libxi-dev libxcursor-dev libxfixes-dev libxinerama-dev libxcomposite-dev libgl-dev libvulkan-dev libgnutls28-dev libasound2-dev libpulse-dev libdbus-1-dev libudev-dev libusb-1.0-0-dev libsdl2-dev"
  configure_args=("--enable-archs=i386,x86_64" --disable-tests CFLAGS=-O2 CROSSCFLAGS=-O2)
  recipe_id=$(printf '%s|%s|%s|%s' "${commit}" "$(jget source.suite)" "${build_pkgs}" "${configure_args[*]}" | sha256sum | cut -c1-16)
  built="${CACHE}/wine-ilok-build-${recipe_id}.tar"
fi
if [ "$(jget wine.options.ilok)" = true ] && [ -f "${built}" ]; then
  if [ ! -f "${built}.sha256" ] || [ "$(sha256_of "${built}")" != "$(cat "${built}.sha256")" ]; then
    die "wine-ilok: sha256 mismatch: the cached Wine ${ver} build ${built} differs from its recorded hash; remove it to compile again"
  fi
  progress running "Wine ${ver} for iLok: from the cache ($(basename "${built}"))"
  mkdir -p "${ROOT}/opt"
  rm -rf "${ROOT}/opt/wine-${ver}"
  tar -xf "${built}" -C "${ROOT}/opt" --no-same-owner
elif [ "$(jget wine.options.ilok)" = true ]; then
  bld=$(mktemp -d "${WORK}/wine-ilok.XXXXXX")
  mkdir "${bld}/upper" "${bld}/ovl" "${bld}/root"
  unmount_build() {
    local m
    for m in run sys proc dev/pts dev ""; do
      if mountpoint -q "${bld}/root/${m}"; then umount "${bld}/root/${m}" || return 1; fi
    done
  }
  # Nothing is removed while something is still mounted below the folder.
  drop_build() { if unmount_build; then rm -rf "${bld}/upper" "${bld}/ovl"; rmdir "${bld}/root" "${bld}"; fi; }
  trap drop_build EXIT
  mount -t overlay isobuilder-wine -o "lowerdir=${ROOT},upperdir=${bld}/upper,workdir=${bld}/ovl" "${bld}/root"
  mount --bind /dev "${bld}/root/dev"
  mount --bind /dev/pts "${bld}/root/dev/pts"
  mount -t proc proc "${bld}/root/proc"
  mount -t sysfs sysfs "${bld}/root/sys"
  mount -t tmpfs tmpfs "${bld}/root/run"
  in_build() {
    chroot "${bld}/root" /usr/bin/env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin HOME=/root LANG=C.UTF-8 DEBIAN_FRONTEND=noninteractive \
      http_proxy="${http_proxy:-}" https_proxy="${https_proxy:-}" no_proxy="${no_proxy:-}" "$@"
  }
  progress running "Wine ${ver} for iLok: install the build tools (temporary)"
  # shellcheck disable=SC2086 # one word per package
  in_build apt-get install -y -q --no-install-recommends ${build_pkgs} >> "${log}" 2>&1 \
    || { tail -20 "${log}"; die "Wine ${ver}: cannot install the build tools"; }
  mkdir -p "${bld}/root/usr/src/wine-src" "${bld}/root/usr/src/wine-build"
  cp -a "${src}/." "${bld}/root/usr/src/wine-src/"
  rm -rf "${bld}/root/usr/src/wine-src/.git"
  progress running "Wine ${ver} for iLok: compile (this takes a long time)"
  # shellcheck disable=SC2016 # expanded inside the build root
  in_build sh -c 'v=$1; shift; cd /usr/src/wine-build && ../wine-src/configure --prefix="/opt/wine-$v" "$@" && make -j"$(nproc)" && make install DESTDIR=/usr/src/wine-out' sh "${ver}" "${configure_args[@]}" >> "${log}" 2>&1 \
    || { tail -30 "${log}"; die "Wine ${ver}: the build failed"; }
  unmount_build || die "Wine ${ver}: cannot unmount the build overlay"
  mkdir -p "${ROOT}/opt"
  rm -rf "${ROOT}/opt/wine-${ver}"
  cp -a "${bld}/upper/usr/src/wine-out/opt/wine-${ver}" "${ROOT}/opt/"
  tar -cf "${built}.part" -C "${ROOT}/opt" "wine-${ver}" && mv "${built}.part" "${built}"
  sha256_of "${built}" > "${built}.sha256"
  drop_build; trap - EXIT
fi
if [ "$(jget wine.options.ilok)" = true ]; then
  in_chroot "/opt/wine-${ver}/bin/wine" --version | grep -qx "wine-${ver}" || die "Wine ${ver} does not run in the image"
  mkdir -p "${ROOT}/usr/share/doc/${OS_ID}-wine-${ver}"
  printf 'Wine %s, LGPL-2.1-or-later. Built from https://gitlab.winehq.org/wine/wine, tag wine-%s, commit %s.\n' "${ver}" "${ver}" "${commit}" \
    > "${ROOT}/usr/share/doc/${OS_ID}-wine-${ver}/README"
  progress running "Wine ${ver} installed in /opt/wine-${ver}"
fi
progress passed "done"
