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
# The installers below run as nobody, and nobody cannot enter a work folder under a user's home
# (Ubuntu creates home folders 750). There WhiteSur could not even resolve its own path, took its
# source folder to be "." and refused every destination with a dot in it ("Can't install in the
# source directory"). So they build in a folder of their own under /var/tmp.
rm -rf "${WORK}/theme-stage"
stage=$(mktemp -d /var/tmp/isobuilder-theme.XXXXXX)
trap 'rm -rf "${stage}"' EXIT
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
# internal/build names <work>/theme-stage as the destination; use the folder made above.
gtk_args=("${gtk_args[@]//"${WORK}/theme-stage"/"${stage}"}")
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
icon_args=("${icon_args[@]//"${WORK}/theme-stage"/"${stage}"}")
progress running "whitesur-icons: install.sh ${icon_args[*]}"
( cd "${stage}/whitesur-icons" && as_builder "${stage}/home" ./install.sh "${icon_args[@]}" ) > "${REPORT}/whitesur-icons.log" 2>&1 \
  || { tail -20 "${REPORT}/whitesur-icons.log"; die "WhiteSur icon install.sh failed"; }
[ -d "${stage}/out/usr/share/icons/$(t icon_name)" ] || die "icon theme $(t icon_name) missing"
# WhiteSur's start-here icons draw another vendor's logo, and Logo Menu and other menus show
# start-here in the top bar. Every start-here and start-here-symbolic icon of the WhiteSur themes
# is replaced with a neutral grid drawn here (no trademarked artwork). Distribution-specific
# variants (start-here-kde, start-here-manjaro, ...) keep their own logos.
neutral='<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><!-- isobuilder-neutral-start-here --><g fill="#2e3436"><rect x="1" y="1" width="4" height="4" rx="1"/><rect x="6" y="1" width="4" height="4" rx="1"/><rect x="11" y="1" width="4" height="4" rx="1"/><rect x="1" y="6" width="4" height="4" rx="1"/><rect x="6" y="6" width="4" height="4" rx="1"/><rect x="11" y="6" width="4" height="4" rx="1"/><rect x="1" y="11" width="4" height="4" rx="1"/><rect x="6" y="11" width="4" height="4" rx="1"/><rect x="11" y="11" width="4" height="4" rx="1"/></g></svg>'
n=0
while IFS= read -r -d '' f; do
  rm -f "${f}"; printf '%s\n' "${neutral}" > "${f}"; n=$((n + 1))
done < <(find "${stage}/out/usr/share/icons" -path '*/WhiteSur*' \( -name start-here.svg -o -name start-here-symbolic.svg \) -print0)
progress running "whitesur-icons: ${n} start-here icons replaced with a neutral grid"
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
  read -r eid euuid etag ecommit esub < <(printf '%s' "${ext}" | python3 -I -c 'import json,sys; e=json.load(sys.stdin); print(e["id"], e["uuid"], e.get("tag") or "-", e.get("commit") or "-", e.get("subdir") or ".")')
  [ -e "${CACHE}/${eid}" ] || die "${eid} is not fetched; run 15-fetch.sh"
  esrc="${CACHE}/${eid}/${esub}"
  [ -f "${esrc}/metadata.json" ] || die "${eid}: no metadata.json in ${esub}"
  progress running "theme-addon-extensions: ${euuid}"
  edir="${ROOT}/usr/share/gnome-shell/extensions/${euuid}"
  rm -rf "${edir}"; mkdir -p "${edir}"
  ( cd "${esrc}/" && tar --exclude=./.git --exclude=./.vendored-sha256 --exclude=./screenshots --exclude=./assets --exclude=./tests --exclude=./lint --exclude='*.zip' -cf - . ) \
    | tar -xf - -C "${edir}"
  python3 -I -c 'import json,sys; m=json.load(open(sys.argv[1])); sys.exit(0 if m["uuid"] == sys.argv[2] and sys.argv[3] in m["shell-version"] else 1)' \
    "${edir}/metadata.json" "${euuid}" "${shell_major}" || die "${euuid} does not list GNOME Shell ${shell_major}"
  if ls "${edir}"/schemas/*.gschema.xml > /dev/null 2>&1; then
    cp "${edir}"/schemas/*.gschema.xml "${ROOT}/usr/share/glib-2.0/schemas/"
    rm -f "${edir}/schemas/gschemas.compiled"
    # The Shell reads an extension's settings from its own schemas/ folder, so this image's
    # defaults for it have to be compiled in here as well.
    eov="/usr/share/gnome-shell/extensions/${euuid}/schemas/99_${OS_ID}.gschema.override"
    if [ -f "${INPUT_DIR}/overlay/root${eov}" ]; then install -m 0644 "${INPUT_DIR}/overlay/root${eov}" "${ROOT}${eov}"; fi
    in_chroot glib-compile-schemas --strict "/usr/share/gnome-shell/extensions/${euuid}/schemas"
  fi
  chown -R root:root "${edir}"; chmod -R a+rX,go-w "${edir}"
  mkdir -p "${ROOT}/usr/share/doc/${OS_ID}-${eid}"
  for f in LICENSE LICENSE.txt COPYING; do
    if [ -f "${CACHE}/${eid}/${f}" ]; then cp "${CACHE}/${eid}/${f}" "${ROOT}/usr/share/doc/${OS_ID}-${eid}/"; fi
  done
  printf '%s, pinned commit %s (tag %s), see the component manifest for its source.\n' "${euuid}" "${ecommit}" "${etag}" \
    > "${ROOT}/usr/share/doc/${OS_ID}-${eid}/README"
  addon_n=$((addon_n + 1))
done < <(t addon_extensions)
[ "${addon_n}" -eq 0 ] || progress running "${addon_n} add-on extensions installed"

# "Theme addon" page (docs/whitesur-addons-report.md section 1b).
if [ "$(t login_screen)" = true ]; then
  # GDM reads /usr/share/gnome-shell/gdm-theme.gresource, an alternative Yaru registers at
  # priority 15. A WhiteSur resource at 100 wins and survives Yaru updates; removing it falls back.
  progress running "theme-login-screen"
  shelldir="${stage}/out/usr/share/themes/${gtk_name}/gnome-shell"
  [ -f "${shelldir}/gnome-shell.css" ] || die "login screen: WhiteSur Shell theme was not built"
  gres="${stage}/gdm"
  rm -rf "${gres}"; cp -a "${shelldir}" "${gres}"
  sed -i 's|url("assets/|url("resource:///org/gnome/shell/theme/assets/|g' "${gres}"/*.css
  gdst="/usr/share/gnome-shell/theme/${OS_ID}-whitesur/gnome-shell-theme.gresource"
  mkdir -p "$(dirname "${ROOT}${gdst}")"
  glib-compile-resources --sourcedir="${gres}" --target="${ROOT}${gdst}" \
    "${stage}/whitesur-theme/src/main/gnome-shell/gnome-shell-theme.gresource.xml" || die "login screen: glib-compile-resources failed"
  chmod 0644 "${ROOT}${gdst}"
  in_chroot update-alternatives --install /usr/share/gnome-shell/gdm-theme.gresource gdm-theme.gresource "${gdst}" 100 \
    || die "login screen: update-alternatives failed"
fi
icon_theme=$(t icon_theme)
if [ "$(t icon_pack)" = macos27 ]; then
  # An icon theme of the pack's pictures over WhiteSur: the folder the user named, or the
  # pinned commit (15-fetch.sh).
  pack=$(t icon_folder)
  [ -n "${pack}" ] || pack="${CACHE}/iconpack-macos27"
  [ -d "${pack}/" ] || die "icon pack folder not found: ${pack}"
  progress running "theme-icon-pack: ${pack}"
  work_icons="/var/tmp/isobuilder-icons"
  rm -rf "${ROOT}${work_icons}"
  python3 -I "${ENGINE_DIR}/lib/iconpack.py" pick "${pack}/" "${INPUT}" "${ROOT}${work_icons}" \
    || die "icon pack: could not read ${pack}"
  install -m 0644 "${ENGINE_DIR}/lib/iconpack.py" "${ROOT}${work_icons}/iconpack.py"
  in_chroot python3 -I "${work_icons}/iconpack.py" render "${work_icons}" "/usr/share/icons/${icon_theme}" \
    "${icon_theme}" "$(t icon_name),Adwaita,hicolor" || die "icon pack: could not make the icon theme"
  rm -rf "${ROOT}${work_icons}"
  chown -R root:root "${ROOT}/usr/share/icons/${icon_theme}"; chmod -R a+rX,go-w "${ROOT}/usr/share/icons/${icon_theme}"
  mkdir -p "${ROOT}/usr/share/doc/${OS_ID}-icons27"
  printf 'Application icons exported from another vendor'"'"'s system (https://github.com/zagnut531/macOS-27-Icons).\nThe source states no licence: do not publish or sell an image that holds them.\n' \
    > "${ROOT}/usr/share/doc/${OS_ID}-icons27/README"
fi
case "$(t icon_pack)" in
  daw-os-glass | daw-os | custom)
    # Whole icon themes from a zip (D-048): a pinned download, or the user's own file.
    zip=$(t icon_zip)
    [ "$(t icon_pack)" = custom ] || zip="${CACHE}/icons-$(t icon_pack).zip"
    [ -f "${zip}" ] || die "icon zip not found: ${zip:-none chosen on page 6}"
    msg=$(python3 -I "${ENGINE_DIR}/lib/iconzip.py" "${zip}" "${ROOT}/usr/share/icons" "${icon_theme}" \
      "$(t icon_name),Adwaita" "$(t color)" 2>&1) || die "icon pack: ${msg}"
    progress running "theme-icon-pack: ${msg}"
    ;;
esac
[ -f "${ROOT}/usr/share/icons/${icon_theme}/index.theme" ] || die "icon theme ${icon_theme} is not in the image"
if [ "$(t wallpaper)" = true ]; then
  progress running "theme-wallpaper"
  case "$(t background)" in
    daw-gtk) light="${ENGINE_DIR}/vendor/background-daw-gtk.jpg"; dark="${light}" ;;
    daw-name) light="${ENGINE_DIR}/vendor/background-daw-name.jpg"; dark="${light}" ;;
    custom)
      light=$(t background_file)
      [ -f "${light}" ] || die "background picture not found: ${light}"
      case "$(head -c 4 "${light}" | od -An -tx1 | tr -d ' \n')" in
        ffd8ff*|89504e47) ;;
        *) die "background picture is not a JPEG or PNG: ${light}" ;;
      esac
      dark="${light}" ;;
    *) light="${ENGINE_DIR}/vendor/wallpaper-light.jpg"; dark="${ENGINE_DIR}/vendor/wallpaper-dark.jpg" ;;
  esac
  install -D -m 0644 "${light}" "${ROOT}$(t wallpaper_light)"
  install -D -m 0644 "${dark}" "${ROOT}$(t wallpaper_dark)"
fi
if [ "$(t firefox_theme)" = true ]; then
  # Staged here; the first-login script copies it into each Firefox profile's chrome/ folder.
  progress running "theme-firefox"
  ff="${CACHE}/whitesur-theme/other/firefox"
  fv=$(t firefox_variant)
  fdst="${ROOT}$(t firefox_dir)"
  rm -rf "${fdst}"; mkdir -p "${fdst}/WhiteSur/parts"
  cp -r "${ff}/WhiteSur/." "${fdst}/WhiteSur/"
  cp "${ff}/customChrome.css" "${fdst}/"
  cp -r "${ff}/common/icons" "${ff}/common/pages" "${ff}/common/titlebuttons" "${fdst}/WhiteSur/"
  cp "${ff}"/common/*.css "${fdst}/WhiteSur/"
  cp "${ff}"/common/parts/*.css "${fdst}/WhiteSur/parts/"
  cp "${ff}/userChrome-${fv}.css" "${fdst}/userChrome.css"
  cp "${ff}/userContent-${fv}.css" "${fdst}/userContent.css"
  chown -R root:root "${fdst}"; chmod -R a+rX,go-w "${fdst}"
fi
if [ "$(t grub_theme)" = true ]; then
  # grub2-themes' layout (its install.sh, 1080p, white icons) with the builder's own background.
  # Icons of other vendors' systems are left out (rule 10).
  progress running "theme-grub"
  [ -d "${CACHE}/grub2-themes/.git" ] || die "grub2-themes is not fetched; run 15-fetch.sh"
  g2="${CACHE}/grub2-themes"
  gdir="${ROOT}$(t grub_dir)"
  rm -rf "${gdir}"; mkdir -p "${gdir}"
  cp "${g2}"/common/*.pf2 "${gdir}/"
  cp "${g2}/config/theme-1080p.txt" "${gdir}/theme.txt"
  picture=$(t grub_background)
  if [ -n "${picture}" ]; then
    # GRUB reads plain JPEGs only, so the picture is made one here, filling 1920x1080.
    [ -f "${picture}" ] || die "boot menu picture not found: ${picture}"
    install -m 0644 "${picture}" "${ROOT}/var/tmp/isobuilder-boot-picture"
    in_chroot python3 -I -c 'import sys, gi
gi.require_version("GdkPixbuf", "2.0")
from gi.repository import GdkPixbuf
p = GdkPixbuf.Pixbuf.new_from_file(sys.argv[1])
w, h = p.get_width(), p.get_height()
s = max(1920 / w, 1080 / h)
p = p.scale_simple(max(1920, round(w * s)), max(1080, round(h * s)), GdkPixbuf.InterpType.HYPER)
p = p.new_subpixbuf((p.get_width() - 1920) // 2, (p.get_height() - 1080) // 2, 1920, 1080)
p.savev(sys.argv[2], "jpeg", ["quality"], ["90"])' /var/tmp/isobuilder-boot-picture "$(t grub_dir)/background.jpg" \
      || die "the boot menu picture cannot be read: ${picture}"
    rm -f "${ROOT}/var/tmp/isobuilder-boot-picture"
  else
    cp "${ENGINE_DIR}/vendor/grub-background.jpg" "${gdir}/background.jpg"
  fi
  cp -r "${g2}/assets/assets-white/icons-1080p" "${gdir}/icons"
  rm -f "${gdir}/icons/macosx.png" "${gdir}/icons/windows.png"
  cp "${g2}"/assets/assets-select/select-1080p/*.png "${gdir}/"
  cp "${g2}/assets/info-1080p.png" "${gdir}/info.png"
  chown -R root:root "${gdir}"; chmod -R a+rX,go-w "${gdir}"
  mkdir -p "${ROOT}/usr/share/doc/${OS_ID}-grub2-themes"
  cp "${g2}/LICENSE" "${ROOT}/usr/share/doc/${OS_ID}-grub2-themes/" 2> /dev/null || :
fi

[ -d "${ROOT}/usr/share/icons/$(t cursor_name)/cursors" ] || die "cursor theme $(t cursor_name) is not in the image"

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
