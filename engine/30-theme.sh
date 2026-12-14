#!/usr/bin/env bash
# Theme stack (section 7, rule 2). WhiteSur GTK, icons and cursors are built OUTSIDE the image as
# an unprivileged user and only their output is copied in (C1-2), so the image keeps its stock
# libraries and needs no purge. User Themes comes from the Ubuntu archive (SC4), Blur my Shell
# from its pinned release, the dock is Ubuntu's own (SC2). Defaults: vendor override (S20).
STAGE=theme
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
binds_up || die "chroot is not up"
t() { jget "theme.$1"; }
shell_major=$(t shell_major)
stage="${WORK}/theme-stage"
rm -rf "${stage}"
mkdir -p "${stage}/home" "${stage}/skel" "${stage}/out/usr/share/themes" "${stage}/out/usr/share/icons" "${stage}/shim"
for id in whitesur-theme whitesur-icons; do
  [ -d "${CACHE}/${id}/.git" ] || die "${id} is not fetched; run 15-fetch.sh"
  cp -a "${CACHE}/${id}/." "${stage}/${id}"
  rm -rf "${stage}/${id}/.git"
done
# WhiteSur picks its Shell theme from 'gnome-shell --version' of the machine it runs on; the
# shim reports the image's Shell major so the build environment's own Shell does not matter.
printf '#!/bin/sh\necho "GNOME Shell %s.0"\n' "${shell_major}" > "${stage}/shim/gnome-shell"
chmod 755 "${stage}/shim/gnome-shell"
chown -R nobody:nogroup "${stage}"
as_builder() {
  # TERM is set because the installer's progress animation calls setterm; stdin is closed and a
  # timeout bounds the run, so a prompt can never hang the build.
  timeout 1200 setpriv --reuid=nobody --regid=nogroup --clear-groups --inh-caps=-all \
    env -i PATH="${stage}/shim:/usr/sbin:/usr/bin:/sbin:/bin" HOME="$1" USER=nobody LOGNAME=nobody LANG=C.UTF-8 TERM=xterm "${@:2}" < /dev/null
}
mapfile -t gtk_args < <(t install_args)
progress running "whitesur-theme: install.sh ${gtk_args[*]}"
( cd "${stage}/whitesur-theme" && as_builder "${stage}/home" ./install.sh "${gtk_args[@]}" ) > "${REPORT}/whitesur-install.log" 2>&1 \
  || { tail -20 "${REPORT}/whitesur-install.log"; die "WhiteSur install.sh failed"; }
gtk_name=$(t gtk_name)
[ -f "${stage}/out/usr/share/themes/${gtk_name}/gtk-3.0/gtk.css" ] || die "WhiteSur did not produce ${gtk_name}"
if [ "$(t shell_theme)" = true ]; then
  [ -f "${stage}/out/usr/share/themes/${gtk_name}/gnome-shell/gnome-shell.css" ] || die "WhiteSur Shell theme missing for Shell ${shell_major} (SC3)"
fi
if [ "$(t libadwaita)" = true ]; then
  mapfile -t adw_args < <(t libadwaita_args)
  progress running "theme-skel: install.sh ${adw_args[*]}"
  ( cd "${stage}/whitesur-theme" && as_builder "${stage}/skel" ./install.sh "${adw_args[@]}" ) >> "${REPORT}/whitesur-install.log" 2>&1 \
    || progress running "libadwaita step exited non-zero; checking its output"
  g4="${stage}/skel/.config/gtk-4.0"
  [ -f "${g4}/gtk.css" ] || die "libadwaita files were not written"
  # The installer links gtk.css/gtk-dark.css to absolute paths under its HOME; point them at the
  # sibling file so they resolve in /etc/skel and in every new home (P0-13).
  find "${g4}" -maxdepth 1 -type l | while read -r link; do
    case "$(readlink "${link}")" in "${stage}"/*) ln -sfn "$(basename "$(readlink "${link}")")" "${link}" ;; esac
  done
  mkdir -p "${stage}/out/etc/skel/.config"
  cp -a "${g4}" "${stage}/out/etc/skel/.config/gtk-4.0"
fi
mapfile -t icon_args < <(t icon_args)
progress running "whitesur-icons: install.sh ${icon_args[*]}"
( cd "${stage}/whitesur-icons" && as_builder "${stage}/home" ./install.sh "${icon_args[@]}" ) > "${REPORT}/whitesur-icons.log" 2>&1 \
  || { tail -20 "${REPORT}/whitesur-icons.log"; die "WhiteSur icon install.sh failed"; }
[ -d "${stage}/out/usr/share/icons/$(t icon_name)" ] || die "icon theme $(t icon_name) missing"
progress running "whitesur-cursors"
[ -d "${CACHE}/whitesur-cursors/dist" ] || die "whitesur-cursors is not fetched"
cp -pr "${CACHE}/whitesur-cursors/dist" "${stage}/out/usr/share/icons/WhiteSur-cursors"
chown -R root:root "${stage}/out"
chmod -R a+rX,go-w "${stage}/out"
for d in "${stage}/out/usr/share/themes/"* "${stage}/out/usr/share/icons/"*; do rm -rf "${ROOT}${d#"${stage}/out"}"; done
cp -a "${stage}/out/." "${ROOT}/"

progress running "gnome-user-themes: $(t user_themes_pkg)"
apt_safe_install --no-install-recommends -- "$(t user_themes_pkg)"
uuid=user-theme@gnome-shell-extensions.gcampax.github.com
grep -q "\"${shell_major}\"" "${ROOT}/usr/share/gnome-shell/extensions/${uuid}/metadata.json" \
  || die "User Themes does not list GNOME Shell ${shell_major}"

if [ "$(t blur_installed)" = true ]; then
  progress running "blur-my-shell"
  buuid=$(t blur_uuid)
  ext="${ROOT}/usr/share/gnome-shell/extensions/${buuid}"
  rm -rf "${ext}"; mkdir -p "${ext}"
  python3 -I -c 'import sys, zipfile; zipfile.ZipFile(sys.argv[1]).extractall(sys.argv[2])' "${CACHE}/blur-my-shell.zip" "${ext}"
  python3 -I -c 'import json,sys; m=json.load(open(sys.argv[1])); sys.exit(0 if sys.argv[2] in m["shell-version"] else 1)' \
    "${ext}/metadata.json" "${shell_major}" || die "Blur my Shell does not list GNOME Shell ${shell_major}"
  cp "${ext}"/schemas/*.gschema.xml "${ROOT}/usr/share/glib-2.0/schemas/"
  # The extension reads its own schemas/ directory first; the zip ships only the XML (P0-13).
  in_chroot glib-compile-schemas --strict "/usr/share/gnome-shell/extensions/${buuid}/schemas"
  chown -R root:root "${ext}"; chmod -R a+rX,go-w "${ext}"
fi

# Add-ons (docs/whitesur-addons-report.md): Inter and GNOME Sushi from the Ubuntu archive, and
# pinned extensions copied from their fetched commit. Screenshots, assets and test folders are
# not used at run time and stay out of the image.
mapfile -t addon_pkgs < <(t addon_packages)
if [ "${#addon_pkgs[@]}" -gt 0 ]; then
  progress running "theme-addon-packages: ${addon_pkgs[*]}"
  apt_safe_install --no-install-recommends -- "${addon_pkgs[@]}"
fi
addon_n=0
while IFS= read -r ext; do
  [ -n "${ext}" ] || continue
  read -r eid euuid etag < <(printf '%s' "${ext}" | python3 -I -c 'import json,sys; e=json.load(sys.stdin); print(e["id"], e["uuid"], e.get("tag") or "-")')
  [ -d "${CACHE}/${eid}/.git" ] || die "${eid} is not fetched; run 15-fetch.sh"
  progress running "theme-addon-extensions: ${euuid}"
  edir="${ROOT}/usr/share/gnome-shell/extensions/${euuid}"
  rm -rf "${edir}"; mkdir -p "${edir}"
  ( cd "${CACHE}/${eid}/" && tar --exclude=./.git --exclude=./screenshots --exclude=./assets --exclude=./tests --exclude=./lint --exclude='*.zip' -cf - . ) \
    | tar -xf - -C "${edir}"
  python3 -I -c 'import json,sys; m=json.load(open(sys.argv[1])); sys.exit(0 if m["uuid"] == sys.argv[2] and sys.argv[3] in m["shell-version"] else 1)' \
    "${edir}/metadata.json" "${euuid}" "${shell_major}" || die "${euuid} does not list GNOME Shell ${shell_major}"
  if ls "${edir}"/schemas/*.gschema.xml > /dev/null 2>&1; then
    cp "${edir}"/schemas/*.gschema.xml "${ROOT}/usr/share/glib-2.0/schemas/"
    rm -f "${edir}/schemas/gschemas.compiled"
    in_chroot glib-compile-schemas --strict "/usr/share/gnome-shell/extensions/${euuid}/schemas"
  fi
  chown -R root:root "${edir}"; chmod -R a+rX,go-w "${edir}"
  mkdir -p "${ROOT}/usr/share/doc/${OS_ID}-${eid}"
  if [ -f "${CACHE}/${eid}/LICENSE" ]; then cp "${CACHE}/${eid}/LICENSE" "${ROOT}/usr/share/doc/${OS_ID}-${eid}/"; fi
  printf '%s, pinned commit %s (tag %s), see the component manifest for its source.\n' "${euuid}" \
    "$(git -C "${CACHE}/${eid}" rev-parse HEAD)" "${etag}" > "${ROOT}/usr/share/doc/${OS_ID}-${eid}/README"
  addon_n=$((addon_n + 1))
done < <(t addon_extensions)
[ "${addon_n}" -eq 0 ] || progress running "${addon_n} add-on extensions installed"

progress running "theme-defaults"
ov="/usr/share/glib-2.0/schemas/99_${OS_ID}.gschema.override"
install -D -m 0644 "${INPUT_DIR}/overlay/root${ov}" "${ROOT}${ov}"
mapfile -t extra < <(t extra_extensions)
enabled=$(python3 -I "${ENGINE_DIR}/lib/enabled_extensions.py" "${ROOT}${ov}" "${ROOT}" "${extra[@]}")
in_chroot glib-compile-schemas --strict /usr/share/glib-2.0/schemas || die "glib-compile-schemas rejected the override"

progress running "theme-licences"
for id in whitesur-theme whitesur-icons whitesur-cursors; do
  mkdir -p "${ROOT}/usr/share/doc/${OS_ID}-${id}"
  for f in LICENSE COPYING; do
    if [ -f "${CACHE}/${id}/${f}" ]; then cp "${CACHE}/${id}/${f}" "${ROOT}/usr/share/doc/${OS_ID}-${id}/"; fi
  done
done
if [ "$(t blur_installed)" = true ]; then
  mkdir -p "${ROOT}/usr/share/doc/${OS_ID}-blur-my-shell"
  printf 'Blur my Shell %s, GPL-3.0-or-later. Source: https://github.com/aunetx/blur-my-shell\n' "$(t blur_tag)" \
    > "${ROOT}/usr/share/doc/${OS_ID}-blur-my-shell/README"
fi
python3 -I - "${REPORT}/theme.json" "${shell_major}" "${gtk_name}" "${enabled}" <<'PY'
import json, sys
json.dump({"shell_major": sys.argv[2], "gtk_theme": sys.argv[3], "enabled_extensions": sys.argv[4]}, open(sys.argv[1], "w"), indent=2)
PY
rm -rf "${stage}"
progress passed "WhiteSur ${gtk_name}, extensions ${enabled}"
