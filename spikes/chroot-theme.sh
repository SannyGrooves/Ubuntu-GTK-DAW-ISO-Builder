#!/bin/bash
# Runs INSIDE the extracted root. POSIX tool options only (SC12: 26.04 ships rust-coreutils).
set -euo pipefail
SRC=/tmp/isobuilder
p() { printf 'theme|%s|%s\n' "$1" "$2"; }
if [ -s "${SRC}/host-ca.crt" ]; then
  export SSL_CERT_FILE="${SRC}/host-ca.crt"
  printf 'Acquire::https::CaInfo "%s";\n' "${SRC}/host-ca.crt" > /etc/apt/apt.conf.d/00isobuilder-ca
fi
if [ -n "${http_proxy:-}" ]; then
  printf 'Acquire::http::Proxy "%s";\nAcquire::https::Proxy "%s";\n' "${http_proxy}" "${https_proxy:-${http_proxy}}" > /etc/apt/apt.conf.d/00isobuilder-proxy
fi

apt-get update -q
shell_major=$(gnome-shell --version | awk '{print $3}' | cut -d. -f1)
p running "GNOME Shell major ${shell_major}"

# Build dependencies (S16 README): remember what is new so exactly that is purged later.
dpkg-query -W -f '${Package}\n' | sort > /tmp/pkgs.before
apt-get install -y -q --no-install-recommends sassc libglib2.0-dev-bin libxml2-utils
dpkg-query -W -f '${Package}\n' | sort > /tmp/pkgs.builddeps
comm -13 /tmp/pkgs.before /tmp/pkgs.builddeps > /tmp/builddeps.added

# User Themes from the Ubuntu package (SC4) and the one user-selected apt package.
apt-get install -y -q --no-install-recommends gnome-shell-extensions "${APT_PACKAGE}"

# WhiteSur GTK (+ Shell theme where the pinned installer has a native directory, SC3).
# Activities icon: the installer's default is a vendor logo, so pass the neutral 'simple' (rule 10).
# '--shell' consumes the arguments after it, so it goes last.
( cd "${SRC}/WhiteSur-gtk-theme" && ./install.sh -d /usr/share/themes -c light -c dark -o normal --silent-mode --shell -i simple )
# -l (libadwaita) refuses to run as root and writes to $HOME/.config/gtk-4.0 (per user), so run it
# as 'nobody' with a throwaway HOME and hand the result to new users through /etc/skel.
skelhome="${SRC}/skelhome"
mkdir -p "${skelhome}"
cp -a "${SRC}/WhiteSur-gtk-theme" "${SRC}/WhiteSur-gtk-theme-user"
chown -R nobody:nogroup "${skelhome}" "${SRC}/WhiteSur-gtk-theme-user"
( cd "${SRC}/WhiteSur-gtk-theme-user" && setpriv --reuid=nobody --regid=nogroup --clear-groups \
    env HOME="${skelhome}" USER=nobody LOGNAME=nobody ./install.sh -l -c dark -o normal ) \
  || p warning "libadwaita run as nobody exited non-zero; checking its output instead"
[ -f "${skelhome}/.config/gtk-4.0/gtk.css" ] || { p failed "libadwaita files were not written"; exit 1; }
mkdir -p /etc/skel/.config
rm -rf /etc/skel/.config/gtk-4.0
cp -r "${skelhome}/.config/gtk-4.0" /etc/skel/.config/gtk-4.0
# The installer links gtk.css and gtk-dark.css to absolute paths under its $HOME, which dangle
# once copied (found by the first booted check, 2026-12-13). Point them at the sibling file.
find /etc/skel/.config/gtk-4.0 -maxdepth 1 -type l | while read -r link; do
  target=$(readlink "${link}")
  case "${target}" in
    "${skelhome}"/.config/gtk-4.0/*) ln -sfn "$(basename "${target}")" "${link}" ;;
  esac
done
for f in gtk.css gtk-dark.css; do
  [ -f "/etc/skel/.config/gtk-4.0/${f}" ] || { p failed "/etc/skel/.config/gtk-4.0/${f} does not resolve"; exit 1; }
done
chown -R root:root /etc/skel/.config/gtk-4.0
( cd "${SRC}/WhiteSur-icon-theme" && ./install.sh -d /usr/share/icons )
( cd "${SRC}/WhiteSur-cursors" && ./install.sh )

# Blur my Shell system-wide (S19): /usr/share/gnome-shell/extensions/<uuid>, schema compiled globally.
ext=/usr/share/gnome-shell/extensions/blur-my-shell@aunetx
rm -rf "${ext}"; mkdir -p "${ext}"
python3 -c 'import sys, zipfile; zipfile.ZipFile(sys.argv[1]).extractall(sys.argv[2])' "${SRC}/blur-my-shell@aunetx.shell-extension.zip" "${ext}"
cp "${ext}"/schemas/*.gschema.xml /usr/share/glib-2.0/schemas/
# The extension loads its settings from its own schemas/ directory first; the release zip ships
# only the XML, so compile it there too (found by the booted check: "Failed to open
# .../blur-my-shell@aunetx/schemas/gschemas.compiled", 2026-12-13).
glib-compile-schemas --strict "${ext}/schemas"
chmod -R a+rX "${ext}"

# Which WhiteSur Shell theme directory the installer chose (SC3).
gtk_dark=$(find /usr/share/themes -maxdepth 1 -name 'WhiteSur-Dark' -printf '%f\n' | head -1)
icon_dark=$(find /usr/share/icons -maxdepth 1 -name 'WhiteSur-dark' -printf '%f\n' | head -1)
cursor=$(find /usr/share/icons -maxdepth 1 -name 'WhiteSur-cursors' -printf '%f\n' | head -1)
if [ -z "${gtk_dark}" ] || [ -z "${icon_dark}" ] || [ -z "${cursor}" ]; then p failed "theme folders missing"; exit 1; fi
shell_theme_ok=no
[ -f "/usr/share/themes/${gtk_dark}/gnome-shell/gnome-shell.css" ] && shell_theme_ok=yes

# enabled-extensions is computed, not hard-coded: keep Ubuntu's session-mode list, add ours.
ubuntu_exts=$(python3 -c 'import json; print(" ".join(json.load(open("/usr/share/gnome-shell/modes/ubuntu.json")).get("enabledExtensions", [])))')
exts="${ubuntu_exts} user-theme@gnome-shell-extensions.gcampax.github.com blur-my-shell@aunetx"
ext_list=$(echo "${exts}" | tr ' ' '\n' | awk 'NF' | awk 'BEGIN{ORS=""; print "["} !seen[$0]++ {if (n++) print ", "; print "'"'"'" $0 "'"'"'"} END{print "]"}')

ov=/usr/share/glib-2.0/schemas/99_${OS_ID}.gschema.override
{
  echo "# Generated by ISO Builder (spike). Ubuntu's own overrides use ':ubuntu' sections,"
  echo "# which win over plain sections in the ubuntu session, so every key is set in both."
  for sec in "" ":ubuntu"; do
    echo "[org.gnome.desktop.interface${sec}]"
    echo "gtk-theme='${gtk_dark}'"
    echo "icon-theme='${icon_dark}'"
    echo "cursor-theme='${cursor}'"
    echo "color-scheme='prefer-dark'"
    echo
    echo "[org.gnome.desktop.wm.preferences${sec}]"
    echo "button-layout='close,minimize,maximize:'"
    echo
    echo "[org.gnome.shell${sec}]"
    echo "enabled-extensions=${ext_list}"
    echo
    if [ "${shell_theme_ok}" = yes ]; then
      echo "[org.gnome.shell.extensions.user-theme${sec}]"
      echo "name='${gtk_dark}'"
      echo
    fi
    echo "[org.gnome.shell.extensions.dash-to-dock${sec}]"
    echo "dock-position='BOTTOM'"
    echo "extend-height=false"
    echo "dock-fixed=false"
    echo "intellihide=true"
    echo "dash-max-icon-size=48"
    echo "transparency-mode='DYNAMIC'"
    echo
  done
} > "${ov}"
glib-compile-schemas --strict /usr/share/glib-2.0/schemas
p passed "override ${ov}"

# Purge only what the build-deps step added (section 7: build time only).
if [ -s /tmp/builddeps.added ]; then
  xargs apt-get purge -y -q < /tmp/builddeps.added
fi
apt-get autoremove -y -q
apt-get clean
rm -f /etc/apt/apt.conf.d/00isobuilder-ca /etc/apt/apt.conf.d/00isobuilder-proxy
rm -rf /var/lib/apt/lists/* /root/.cache
# Licences in the image (THM licence step).
for d in WhiteSur-gtk-theme WhiteSur-icon-theme WhiteSur-cursors; do
  mkdir -p "/usr/share/doc/${d,,}"
  for f in COPYING LICENSE; do [ -f "${SRC}/${d}/${f}" ] && cp "${SRC}/${d}/${f}" "/usr/share/doc/${d,,}/"; done
done

python3 - "${shell_major}" "${shell_theme_ok}" "${ov}" <<'PY' > /var/log/isobuilder-theme.json
import json, sys
print(json.dumps({"shell_major": sys.argv[1], "whitesur_shell_theme": sys.argv[2] == "yes",
                  "override": sys.argv[3], "override_text": open(sys.argv[3]).read(),
                  "builddeps_purged": open("/tmp/builddeps.added").read().split()}, indent=2))
PY
rm -f /tmp/pkgs.before /tmp/pkgs.builddeps /tmp/builddeps.added
p passed "done"
