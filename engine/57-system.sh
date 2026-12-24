#!/usr/bin/env bash
# What the system calls itself, its language, keyboard and time zone (D-049). The text files are
# overlay files (58-apps.sh installs them); this step does what a text file cannot: language packs,
# the time zone link, the logo, and os-release through the same script that runs after updates.
STAGE=system
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
binds_up || die "chroot is not up"
mapfile -t pk < <(jget system.packages)
if [ "${#pk[@]}" -gt 0 ]; then
  progress running "language: ${pk[*]}"
  apt_safe_install --no-install-recommends -- "${pk[@]}"
  lang=$(jget system.language)
  in_chroot locale -a | tr -d - | grep -ix "$(printf '%s' "${lang}" | tr -d -)" > /dev/null || die "the language ${lang} is not in the image after installing its pack"
  # One file for both readers: login programs read /etc/default/locale, systemd reads /etc/locale.conf.
  # Ubuntu's live start writes the first through this link.
  ln -sfn ../locale.conf "${ROOT}/etc/default/locale"
fi
zone=$(jget system.timezone)
if [ -n "${zone}" ]; then
  [ -f "${ROOT}/usr/share/zoneinfo/${zone}" ] || die "Ubuntu does not know the time zone ${zone}; choose another on page 6"
  ln -sfn "/usr/share/zoneinfo/${zone}" "${ROOT}/etc/localtime"
fi
keyboard=$(jget system.keyboard)
if [ -n "${keyboard}" ]; then
  # evdev.lst lists layouts as "  de   German" and variants as "  nodeadkeys   de: German (...)".
  python3 -I - "${ROOT}/usr/share/X11/xkb/rules/evdev.lst" "${keyboard}" <<'PY' || die "Ubuntu does not know the keyboard ${keyboard}; choose another on page 6"
import sys
layout, _, variant = sys.argv[2].partition(":")
part, layouts, variants = "", set(), set()
for line in open(sys.argv[1], encoding="utf-8"):
    words = line.split()
    if line.startswith("!"):
        part = words[1]
    elif words and part == "layout":
        layouts.add(words[0])
    elif len(words) > 1 and part == "variant":
        variants.add((words[1].rstrip(":"), words[0]))
sys.exit(0 if layout in layouts and (not variant or (layout, variant) in variants) else 1)
PY
fi
logo=$(jget system.logo)
if [ -n "${logo}" ]; then
  [ -f "${logo}" ] || die "logo not found: ${logo}"
  ext=$(jget system.logo_ext)
  dir=scalable
  if [ "${ext}" = .png ]; then
    dir=512x512
    [ "$(head -c 4 "${logo}" | od -An -tx1 | tr -d ' \n')" = 89504e47 ] || die "the logo is not a PNG picture: ${logo}"
  else
    head -c 65536 "${logo}" | grep '<svg' > /dev/null || die "the logo is not an SVG picture: ${logo}"
  fi
  # Settings looks for the plain name and for versions with the text beside it.
  for name in logo logo-text logo-text-dark; do
    install -D -m 0644 "${logo}" "${ROOT}/usr/share/icons/hicolor/${dir}/apps/${OS_ID}-${name}${ext}"
  done
  if [ -f "${ROOT}/usr/share/icons/hicolor/icon-theme.cache" ]; then in_chroot gtk-update-icon-cache -q -f /usr/share/icons/hicolor || true; fi
fi
if [ "$(jget system.branding)" = true ]; then
  for f in "/usr/share/${OS_ID}/os-release:0644" "/usr/libexec/${OS_ID}/branding:0755"; do
    install -D -m "${f##*:}" "${INPUT_DIR}/overlay/root${f%:*}" "${ROOT}${f%:*}"
  done
  in_chroot "/usr/libexec/${OS_ID}/branding" || die "os-release could not be changed"
  progress running "$(grep '^PRETTY_NAME=' "${ROOT}/usr/lib/os-release")"
fi
progress passed "name, language and time zone"
