#!/usr/bin/env bash
# The user's own Windows software (D-047): installers and programs are copied from the user's disk
# when their sha256 is still the one in the confirmed recipe. The window "Install Windows plug-ins"
# and the first-start installation are engine/windows; the catalogue, the menu entries and the
# autostart entry are overlay files. Nothing runs Wine during the build.
STAGE=windows
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
[ "$(jget windows.enabled)" = true ] || { progress passed "no Windows software"; exit 0; }
binds_up || die "chroot is not up"
apt_safe_install --no-install-recommends -- python3-gi gir1.2-gtk-4.0 libnotify-bin
dir=/usr/lib/windows-plugins
rm -rf "${ROOT:?}${dir}"
install -d -m 0755 "${ROOT}${dir}"
install -m 0644 "${ENGINE_DIR}/windows/kinds.py" "${ROOT}${dir}/"
install -m 0755 "${ENGINE_DIR}/windows/plugins.py" "${ENGINE_DIR}/windows/window.py" "${ROOT}${dir}/"
ln -sfn "${dir}/plugins.py" "${ROOT}/usr/bin/windows-plugins"
ln -sfn "${dir}/window.py" "${ROOT}/usr/bin/windows-plugins-window"
in_chroot env PYTHONDONTWRITEBYTECODE=1 windows-plugins list > /dev/null || die "the plug-in installer does not run in the image"
rm -rf "${ROOT}/usr/share/windows-programs"
n=0
while IFS= read -r item; do
  [ -n "${item}" ] || continue
  # One value per line: names may hold spaces.
  { read -r src; read -r dest; read -r sha; } < <(printf '%s' "${item}" | python3 -I -c 'import json,sys; f=json.load(sys.stdin); print(f["source"], f["dest"], f["sha256"], sep="\n")')
  case "${dest}" in /usr/share/windows-programs/*) ;; *) die "unexpected destination ${dest}" ;; esac
  [ -f "${src}" ] || die "Windows file not found: ${src}"
  progress running "copy $(basename "${dest}")"
  # The copy is checked, not the file on the user's disk, which could change in between.
  install -D -m 0644 "${src}" "${ROOT}${dest}"
  [ "$(sha256_of "${ROOT}${dest}")" = "${sha}" ] \
    || die "$(basename "${dest}") changed since it was added to the project; add it again on page 5 and confirm the recipe"
  n=$((n + 1))
done < <(jget windows.files)
progress passed "Windows software: ${n} files and the plug-in installer"
