#!/usr/bin/env bash
# One Wine for ".exe apps" and the audio profile (section 10, SC5): WineHQ's packages at exact
# versions, apt-mark hold, i386 multiarch only where WineHQ publishes it (24.04). They install
# only from the build's cache (15-fetch.sh, lib/aptcache.py, D-031), checked again here through
# WineHQ's signed index with the pinned key; the build never reaches WineHQ from here. The
# shipped image gets WineHQ's normal source for later updates, put in place by chroot-down.
STAGE=wine
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
[ "$(jget wine.enabled)" = true ] || { progress passed "Wine off"; exit 0; }
binds_up || die "chroot is not up"
suite=$(jget source.suite --required)
[ -f "${CACHE}/winehq-key.gpg" ] || die "WineHQ key not fetched"
install -d -m 0755 "${ROOT}/etc/apt/keyrings"
install -m 0644 "${CACHE}/winehq-key.gpg" "${ROOT}/etc/apt/keyrings/winehq-archive.gpg"
arch=amd64
if [ "$(jget wine.i386)" = true ]; then
  in_chroot dpkg --add-architecture i386
  arch="amd64 i386"
fi
# The local repository holds only files that passed the signature and sha256 checks just now.
local_repo=/var/tmp/isobuilder-winehq
msg=$(python3 -I "${ENGINE_DIR}/lib/aptcache.py" repo "${CACHE}/winehq-packages-${suite}" "${CACHE}/winehq-key.gpg" \
  "${ROOT}${local_repo}" 2>&1) || die "WineHQ cache: ${msg}"
progress running "WineHQ packages from the cache: ${msg}"
printf 'deb [trusted=yes] file:%s ./\n' "${local_repo}" > "${ROOT}/etc/apt/sources.list.d/isobuilder-winehq.list"
drop_local() { rm -rf "${ROOT}${local_repo}" "${ROOT}/etc/apt/sources.list.d/isobuilder-winehq.list"; }
trap drop_local EXIT
# WineHQ's own source is written parked: chroot-down puts it in place for the shipped image.
cat > "${ROOT}/etc/apt/sources.list.d/winehq-${suite}.sources.isobuilder-parked" <<SRC
Types: deb
URIs: https://dl.winehq.org/wine-builds/ubuntu
Suites: ${suite}
Components: main
Architectures: ${arch}
Signed-By: /etc/apt/keyrings/winehq-archive.gpg
SRC
progress running "apt-get update with the cached WineHQ packages"
in_chroot apt-get update -q >> "${REPORT}/apt-update.txt" 2>&1 || die "apt-get update failed after adding the cached WineHQ packages"
mapfile -t pk < <(jget wine.packages)
for p in "${pk[@]}"; do
  name=${p%%=*}; want=${p#*=}
  [ "${name}" = "${p}" ] && continue
  avail=$(in_chroot apt-cache madison "${name}" | awk -F'|' '{gsub(/ /,"",$2); print $2}')
  printf '%s\n' "${avail}" | grep -qx "${want}" || die "the WineHQ cache does not offer ${name} ${want} for ${suite} (rule 7: no substitute is picked)"
done
progress running "install ${pk[*]}"
apt_safe_install --install-recommends -- "${pk[@]}"
mapfile -t hold < <(jget wine.hold)
in_chroot apt-mark hold "${hold[@]}" > /dev/null
in_chroot sh -c 'command -v wine >/dev/null || ls /opt/wine-*/bin/wine >/dev/null' || die "wine binary missing after install"
progress passed "Wine $(jget wine.options.branch) $(jget wine.options.version) installed and held"

# Windows apps by default (D-032): .exe, .msi, .lnk and .bat files open with Wine from the file
# manager, "./setup.exe" runs through binfmt_misc, and .msix/.appx packages install into Wine
# with msix-install. Nothing here needs the network.
if [ "$(jget wine.options.windowsApps)" = true ]; then
  wa="${ENGINE_DIR}/winapps"
  install -m 0755 "${wa}/wine-run" "${wa}/msix-install" "${ROOT}/usr/bin/"
  install -D -m 0644 "${wa}/windows-exe.conf" "${ROOT}/usr/lib/binfmt.d/windows-exe.conf"
  install -m 0644 "${wa}/wine-run.desktop" "${wa}/msix-install.desktop" "${ROOT}/usr/share/applications/"
  msg=$(python3 -I "${ENGINE_DIR}/lib/mimeapps.py" "${ROOT}/etc/xdg/mimeapps.list" "${wa}/mimeapps.list") \
    || die "cannot write the Windows app associations"
  progress running "${msg}"
  in_chroot sh -c 'command -v python3 >/dev/null' || die "msix-install needs python3, which the image lacks"
  if in_chroot sh -c 'command -v update-desktop-database >/dev/null'; then
    in_chroot update-desktop-database -q /usr/share/applications || die "update-desktop-database failed"
  fi
  progress passed "Windows apps: .exe/.msi open with Wine, .msix/.appx install with msix-install"
fi

# Win32 subsystem (D-043): the kernel's NT sync driver at boot, the win32-subsystem tool, and a
# check that the installed kernel32, user32 and other DLLs export what Impossible SDK's list names.
if [ "$(jget wine.options.win32Subsystem)" = true ]; then
  w32="${ENGINE_DIR}/win32"
  install -D -m 0644 "${w32}/ntsync.conf" "${ROOT}/usr/lib/modules-load.d/win32-ntsync.conf"
  install -m 0755 "${w32}/win32-subsystem" "${ROOT}/usr/bin/win32-subsystem"
  install -D -m 0644 "${w32}/api-tiers.json" "${ROOT}/usr/share/win32-subsystem/api-tiers.json"
  install -D -m 0644 "${w32}/copyright" "${ROOT}/usr/share/doc/win32-subsystem/copyright"
  in_chroot win32-subsystem check --json > "${REPORT}/win32-api.json" || die "Parts of Wine's Win32 layer are missing or unreadable (see report/win32-api.json)"
  progress passed "Win32 subsystem: $(in_chroot win32-subsystem check | tail -n 1) in Impossible SDK's list"
fi
