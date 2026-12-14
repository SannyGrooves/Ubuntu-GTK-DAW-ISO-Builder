#!/usr/bin/env bash
# One Wine for ".exe apps" and the audio profile (section 10, SC5): WineHQ's repository with its
# key fingerprint pinned (checked in 15-fetch.sh), exact versions, apt-mark hold. i386 multiarch
# only where WineHQ publishes it (24.04).
STAGE=wine
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
[ "$(jget wine.enabled)" = true ] || { progress passed "Wine off"; exit 0; }
binds_up || die "chroot is not up"
suite=$(jget source.suite --required)
[ -f "${CACHE}/winehq-key.asc" ] || die "WineHQ key not fetched"
install -d -m 0755 "${ROOT}/etc/apt/keyrings"
gpg --batch --yes --dearmor -o "${ROOT}/etc/apt/keyrings/winehq-archive.gpg" "${CACHE}/winehq-key.asc"
arch=amd64
if [ "$(jget wine.i386)" = true ]; then
  in_chroot dpkg --add-architecture i386
  arch="amd64 i386"
fi
cat > "${ROOT}/etc/apt/sources.list.d/winehq-${suite}.sources" <<SRC
Types: deb
URIs: https://dl.winehq.org/wine-builds/ubuntu
Suites: ${suite}
Components: main
Architectures: ${arch}
Signed-By: /etc/apt/keyrings/winehq-archive.gpg
SRC
progress running "apt-get update with WineHQ"
in_chroot apt-get update -q >> "${REPORT}/apt-update.txt" 2>&1 || die "apt-get update failed after adding WineHQ"
mapfile -t pk < <(jget wine.packages)
for p in "${pk[@]}"; do
  name=${p%%=*}; want=${p#*=}
  [ "${name}" = "${p}" ] && continue
  avail=$(in_chroot apt-cache madison "${name}" | awk -F'|' '{gsub(/ /,"",$2); print $2}')
  printf '%s\n' "${avail}" | grep -qx "${want}" || die "WineHQ does not offer ${name} ${want} for ${suite} (rule 7: no substitute is picked)"
done
progress running "install ${pk[*]}"
apt_safe_install --install-recommends -- "${pk[@]}"
mapfile -t hold < <(jget wine.hold)
in_chroot apt-mark hold "${hold[@]}" > /dev/null
in_chroot sh -c 'command -v wine >/dev/null || ls /opt/wine-*/bin/wine >/dev/null' || die "wine binary missing after install"
progress passed "Wine $(jget wine.options.branch) $(jget wine.options.version) installed and held"
