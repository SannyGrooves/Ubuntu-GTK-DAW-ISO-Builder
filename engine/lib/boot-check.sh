#!/bin/sh
# Installed ONLY in the boot-test copy of the ISO (97-boot-test.sh), never in the product ISO.
# Prints machine-readable lines to the serial console: ISOBUILDER-CHECK|<id>|<value>.
# GSETTINGS_BACKEND=memory reads the compiled defaults (overrides included) without a session;
# XDG_CURRENT_DESKTOP=ubuntu:GNOME selects the ':ubuntu' sections the way the Ubuntu session does.
c() { printf 'ISOBUILDER-CHECK|%s|%s\n' "$1" "$2"; }
c begin "$(date -u +%FT%TZ)"
# Readiness gate (U5, D-035): the checks run only once the live session is up, instead of after a
# fixed delay. A gate that times out reports "ready|not ready: <why>", which the verifier keeps
# apart from failed checks. isobuilder.ready_timeout=<s> on the kernel command line shortens the
# gate (used to test the not-ready path).
gate=$(sed -n 's/.*isobuilder\.ready_timeout=\([0-9]*\).*/\1/p' /proc/cmdline)
deadline=$(( $(date +%s) + ${gate:-900} ))
left() { l=$(( deadline - $(date +%s) )); [ "${l}" -gt 0 ] && echo "${l}" || echo 0; }
ready=""
until systemctl is-active -q graphical.target; do
  [ "$(left)" -gt 0 ] || { ready="not ready: graphical.target not reached"; break; }; sleep 2
done
live=$(getent passwd 1000 | cut -d: -f1)
uid=""; bus=""
if [ -z "${ready}" ]; then
  if [ -z "${live}" ]; then ready="not ready: no live user"; else uid=$(id -u "${live}"); bus="/run/user/${uid}/bus"; fi
fi
as_live() { su -s /bin/sh "${live}" -c "DBUS_SESSION_BUS_ADDRESS=unix:path=${bus} XDG_RUNTIME_DIR=/run/user/${uid} $1" 2>&1; }
if [ -z "${ready}" ]; then
  until [ -S "${bus}" ]; do [ "$(left)" -gt 0 ] || { ready="not ready: no session bus for ${live}"; break; }; sleep 2; done
fi
if [ -z "${ready}" ]; then
  t=$(left); [ "${t}" -gt 0 ] || t=1
  as_live "gdbus wait --session --timeout ${t} org.gnome.Shell" >/dev/null || ready="not ready: org.gnome.Shell did not appear on the session bus"
fi
# GNOME Shell's ExtensionState numbers (js/misc/extensionUtils.js, Shell 46 to 50).
list_py='import sys
from gi.repository import Gio, GLib
names = {1: "ACTIVE", 2: "INACTIVE", 3: "ERROR", 4: "OUT OF DATE", 5: "DOWNLOADING", 6: "INITIALIZED", 7: "DEACTIVATING", 8: "ACTIVATING", 99: "UNINSTALLED"}
mode = sys.argv[1] if len(sys.argv) > 1 else "details"
bus = Gio.bus_get_sync(Gio.BusType.SESSION, None)
r = bus.call_sync("org.gnome.Shell", "/org/gnome/Shell", "org.gnome.Shell.Extensions", "ListExtensions", None, GLib.VariantType("(a{sa{sv}})"), Gio.DBusCallFlags.NONE, 60000, None)
for uuid, info in sorted(r.unpack()[0].items()):
    state = int(info.get("state", 0))
    enabled = bool(info.get("enabled", state == 1))
    if mode == "states":
        print(uuid + "=" + str(state))
    elif mode == "all":
        print(uuid + "|" + ("Yes" if enabled else "No") + " " + names.get(state, str(state)))
    elif enabled:
        print(uuid)
        print("  State: " + names.get(state, str(state)))
        if info.get("error"):
            print("  Error: " + " ".join(str(info["error"]).split())[:300])'
if [ -z "${ready}" ]; then
  # The Shell loads its extensions one after another after it is on the bus; under TCG that takes
  # minutes. GNOME Shell 50 marks the extension being loaded as ERROR until it succeeds, and the
  # ones not reached yet have no state (U5). So the gate waits until every extension has a state,
  # one is ACTIVE, and two answers 5 s apart are the same.
  prev=""
  while :; do
    cur=$(as_live "python3 -I -c '${list_py}' states")
    case "${cur}" in *=1*) if ! printf '%s\n' "${cur}" | grep -q '=0$' && [ "${cur}" = "${prev}" ]; then break; fi ;; esac
    prev="${cur}"
    [ "$(left)" -gt 0 ] || { ready="not ready: GNOME Shell's extensions did not finish loading"; break; }; sleep 5
  done
fi
if [ -z "${ready}" ]; then
  # The session manager says the session is running once the autostart phase is over.
  until as_live "gdbus call --session --dest org.gnome.SessionManager --object-path /org/gnome/SessionManager --method org.gnome.SessionManager.IsSessionRunning" | grep -q true; do
    [ "$(left)" -gt 0 ] || { ready="not ready: the GNOME session did not reach the running phase"; break; }; sleep 2
  done
fi
if [ -z "${ready}" ]; then
  # The per-user adaptive-effects unit writes its stamp before the Shell starts.
  if ls /usr/lib/systemd/user/*adaptive-effects.service >/dev/null 2>&1; then
    until ls "/home/${live}/.config/"*/adaptive-effects.done >/dev/null 2>&1; do
      [ "$(left)" -gt 0 ] || { ready="not ready: the adaptive-effects unit wrote no stamp"; break; }; sleep 2
    done
  fi
fi
c ready "${ready:-yes}"
c ready-at "$(date -u +%FT%TZ)"
c gdm "$(systemctl is-active gdm 2>&1)"
c cmdline "$(cat /proc/cmdline)"
for kv in "org.gnome.desktop.interface gtk-theme" "org.gnome.desktop.interface icon-theme" \
          "org.gnome.desktop.interface cursor-theme" "org.gnome.desktop.interface color-scheme" \
          "org.gnome.shell enabled-extensions" "org.gnome.shell.extensions.user-theme name" \
          "org.gnome.shell.extensions.dash-to-dock dock-position" "org.gnome.shell.extensions.dash-to-dock dash-max-icon-size" \
          "org.gnome.desktop.wm.preferences button-layout"; do
  # shellcheck disable=SC2086 # schema and key are two words on purpose
  c "gsettings:$(echo $kv | tr ' ' ':')" "$(GSETTINGS_BACKEND=memory XDG_CURRENT_DESKTOP=ubuntu:GNOME gsettings get $kv 2>&1)"
done
for d in /usr/share/themes /usr/share/icons; do
  for t in "$d"/WhiteSur*; do [ -e "$t" ] && c exists "$t"; done
done
for e in /usr/share/gnome-shell/extensions/*/metadata.json; do
  u=$(basename "$(dirname "$e")")
  c "ext-shell:$u" "$(python3 -c 'import json,sys; print(",".join(json.load(open(sys.argv[1]))["shell-version"]))' "$e" 2>/dev/null)"
done
c gnome-shell "$(gnome-shell --version 2>/dev/null)"
c skel-gtk4 "$(test -f /etc/skel/.config/gtk-4.0/gtk.css && echo present || echo missing)"
c live-user "${live}"
if [ -n "${live}" ]; then
  c live-user-groups "$(id -nG "${live}")"
  c live-user-rtprio "$(su -s /bin/sh "${live}" -c 'ulimit -r' 2>&1)"
  c live-user-memlock "$(su -s /bin/sh "${live}" -c 'ulimit -l' 2>&1)"
  uid=$(id -u "${live}")
  if [ -S "/run/user/${uid}/bus" ]; then
    # One call gives the enabled extensions and their states (V7). The session is ready (gate), but
    # under software rendering the Shell can be too busy to answer one call in time, so a failed
    # call is repeated and the attempts are recorded. At the floor (2 vCPU, two boots side by side)
    # the call can also return nothing at all, so an answer without one extension is repeated too.
    # The list comes straight from the Shell's ListExtensions (the call the gate makes), printed in
    # the shape of "gnome-extensions list --enabled --details": on 26.04 at the floor, gnome-extensions
    # itself kept failing with "Failed to connect to GNOME Shell" while this call answered (U5).
    for try in 1 2 3 4 5; do
      details=$(su -s /bin/sh "${live}" -c "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/${uid}/bus python3 -I -c '${list_py}'" 2>&1)
      # Retry while an extension is still being switched on or has no state yet (26.04: state 0).
      case "${details}" in *"Failed to connect"*|*"State: 0"*|*ACTIVATING*) ;; *@*) break ;; esac
      sleep 10
    done
    c extension-list-attempts "${try}"
    case "${details}" in *@*) ;; *) c extension-list-error "$(printf '%s' "${details}" | head -c 300 | tr '\n' ' ')" ;; esac
    c user-enabled-extensions "$(printf '%s\n' "${details}" | grep -E '^[^[:space:]]+@[^[:space:]]+$' | tr '\n' ' ')"
    printf '%s\n' "${details}" | awk '/^[^[:space:]]+@[^[:space:]]+$/ {u=$1} /^[[:space:]]+State:/ {print u "|" $2}' | while IFS='|' read -r u st; do
      c "ext-state:${u}" "${st}"
    done
    printf '%s\n' "${details}" | awk '/^[^[:space:]]+@[^[:space:]]+$/ {u=$1} /^[[:space:]]+Error:/ {sub(/^[[:space:]]+Error: /, ""); print u "|" $0}' | while IFS='|' read -r u er; do
      c "ext-error:${u}" "${er}"
    done
    c user-disabled-extensions "$(su -s /bin/sh "${live}" -c "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/${uid}/bus gsettings get org.gnome.shell disabled-extensions" 2>&1)"
    # Extensions the settings enable that the Shell did not load (V7: the desktop icons).
    # Only with an answer from the Shell: an empty list would mark every extension as not loaded.
    case "${details}" in *@*) compiled=$(GSETTINGS_BACKEND=memory XDG_CURRENT_DESKTOP=ubuntu:GNOME gsettings get org.gnome.shell enabled-extensions 2>/dev/null | tr -d "[],'") ;; *) compiled="" ;; esac
    all=""
    [ -n "${compiled}" ] && all=$(su -s /bin/sh "${live}" -c "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/${uid}/bus python3 -I -c '${list_py}' all" 2>&1)
    for u in ${compiled}; do
      case " $(printf '%s\n' "${details}" | grep -E '^[^[:space:]]+@[^[:space:]]+$' | tr '\n' ' ') " in *" ${u} "*) continue ;; esac
      info=$(printf '%s\n' "${all}" | sed -n "s/^${u}|//p")
      c "ext-not-loaded:${u}" "${info:-not known to the Shell}"
    done
    c user-extension-errors "$(printf '%s\n' "${details}" | grep -c 'State: ERROR')"
    c pipewire-quantum "$(su -s /bin/sh "${live}" -c "XDG_RUNTIME_DIR=/run/user/${uid} pw-metadata -n settings 0 clock.quantum" 2>&1 | sed -n "s/.*value:'\([0-9]*\)'.*/\1/p" | head -1)"
    c pipewire-rate "$(su -s /bin/sh "${live}" -c "XDG_RUNTIME_DIR=/run/user/${uid} pw-metadata -n settings 0 clock.rate" 2>&1 | sed -n "s/.*value:'\([0-9]*\)'.*/\1/p" | head -1)"
    c pipewire-force-quantum-floor "$(su -s /bin/sh "${live}" -c "XDG_RUNTIME_DIR=/run/user/${uid} pw-metadata -n settings 0 clock.min-quantum" 2>&1 | sed -n "s/.*value:'\([0-9]*\)'.*/\1/p" | head -1)"
    c adaptive-effects "$(cat "/home/${live}/.config/"*/adaptive-effects.done 2>/dev/null || echo 'not run yet')"
    c animations "$(su -s /bin/sh "${live}" -c "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/${uid}/bus gsettings get org.gnome.desktop.interface enable-animations" 2>&1)"
  else
    c user-session "no session bus for ${live}"
  fi
fi
# Diagnostics for the floor observations (U5): who holds the package lock, and whether the
# desktop portals that tell apps the colour scheme are up. Recorded, not judged.
c package-lock-holders "$(pgrep -a -x 'apt|apt-get|dpkg|unattended-upgr|packagekitd|aptd|update-notifier' | cut -c1-160 | tr '\n' ';')"
if [ -n "${uid}" ]; then
  c portals "$(su -s /bin/sh "${live}" -c "XDG_RUNTIME_DIR=/run/user/${uid} DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/${uid}/bus systemctl --user is-active xdg-desktop-portal.service xdg-desktop-portal-gnome.service" 2>&1 | tr '\n' ' ')"
fi
c swappiness "$(cat /proc/sys/vm/swappiness)"
c governor "$(cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor 2>/dev/null || echo 'no cpufreq')"
c zram "$(grep -c zram /proc/swaps)"
c limits-file "$(cat /etc/security/limits.d/95-*-audio.conf 2>/dev/null | grep -v '^#' | tr '\n' ';')"
c grub-d "$(cat /etc/default/grub.d/95-*-audio.cfg 2>/dev/null | grep -v '^#')"
for u in /etc/systemd/system/*-audio-group.service; do [ -e "$u" ] && c audio-group-unit "$(systemctl is-enabled "$(basename "$u")" 2>&1)"; done
c rtcqs "$(command -v rtcqs >/dev/null && su -s /bin/sh "${live}" -c rtcqs 2>&1 | tr '\n' ' ' | cut -c1-1500 || echo absent)"
c wine "$(command -v wine >/dev/null && wine --version 2>&1 || echo absent)"
c yabridgectl "$(command -v yabridgectl >/dev/null && echo present || echo absent)"
# Before any Wine check: nothing at login may start Wine in the default prefix (D-037).
[ -n "${live}" ] && c login-wine-prefix "$(if [ -e "$(getent passwd "${live}" | cut -d: -f6)/.wine" ]; then echo created; else echo absent; fi)"
# Wine checks (U4, D-032) run as the live user in one throw-away prefix, shared by the sample run,
# the binfmt run and msix-install: under TCG each new prefix costs minutes of wineboot (U5). The
# sample .exe exists only in the test copy. mscoree and mshtml are switched off so wineboot does
# not ask for Mono or Gecko.
sample=/usr/local/share/isobuilder-boot-check/sample.exe
wine_t0=$(date +%s)
wdir=""
[ -n "${live}" ] && command -v wine >/dev/null && wdir=$(su -s /bin/sh "${live}" -c 'mktemp -d' 2>/dev/null)
# shellcheck disable=SC2016 # expanded by the live user's shell
# "--" keeps su from reading the options of the command as its own.
wine_as_live() {
  su -s /bin/sh "${live}" -c 'export WINEPREFIX="$0/prefix" WINEDEBUG=-all WINEDLLOVERRIDES="mscoree,mshtml=";
    timeout 900 "$@" </dev/null 2>&1; echo "exit=$?"' -- "${wdir}" "$@" | tr -d '\r'
}
if [ -n "${wdir}" ] && [ -f "${sample}" ]; then
  out=$(wine_as_live wine "${sample}" i)
  c wine-sample "$(printf '%s\n' "${out}" | grep -m1 '7-Zip') $(printf '%s\n' "${out}" | grep -m1 '^exit=')"
fi
if [ -n "${live}" ] && command -v yabridgectl >/dev/null; then
  # shellcheck disable=SC2016 # expanded by the live user's shell
  c yabridgectl-status "$(su -s /bin/sh "${live}" -c 'yabridgectl status 2>&1; echo "exit=$?"' 2>&1 | tr '\n' ' ' | cut -c1-1500)"
fi
[ -x /opt/wine-9.4/bin/wine ] && c wine-ilok "$(/opt/wine-9.4/bin/wine --version 2>&1)"
# Windows apps (D-032): the .exe default handler, binfmt_misc, and msix-install on a small
# package made around the sample program (test copy only), in the shared prefix.
if [ -n "${wdir}" ] && command -v wine-run >/dev/null; then
  c exe-default-app "$(su -s /bin/sh "${live}" -c 'XDG_CURRENT_DESKTOP=GNOME xdg-mime query default application/x-msdownload' 2>&1)"
  c binfmt-windows-exe "$(head -n 1 /proc/sys/fs/binfmt_misc/windows-exe 2>&1)"
  if [ -f "${sample}" ]; then
    # shellcheck disable=SC2016 # expanded by the live user's shell
    out=$(su -s /bin/sh "${live}" -c 'mkdir -p "$0/bin" && cp "$1" "$0/bin/7zr.exe" && chmod +x "$0/bin/7zr.exe" && cd "$0/bin" || exit 1
      export WINEPREFIX="$0/prefix" WINEDEBUG=-all WINEDLLOVERRIDES="mscoree,mshtml="
      timeout 900 ./7zr.exe i </dev/null 2>&1; echo "exit=$?"' "${wdir}" "${sample}" | tr -d '\r')
    c exe-binfmt "$(printf '%s\n' "${out}" | grep -m1 '7-Zip') $(printf '%s\n' "${out}" | grep -m1 '^exit=')"
  fi
  if [ -f "${sample%.exe}.msix" ]; then
    # shellcheck disable=SC2016 # expanded by the live user's shell
    out=$(su -s /bin/sh "${live}" -c 'export WINEPREFIX="$0/prefix" WINEDEBUG=-all WINEDLLOVERRIDES="mscoree,mshtml="
      timeout 900 wineboot -i </dev/null >/dev/null 2>&1
      msix-install "$1" </dev/null 2>&1; echo "install-exit=$?"
      timeout 600 wine "$WINEPREFIX/drive_c/Program Files/WindowsApps/ISOBuilder.BootCheck_1.0.0.0_x86/VFS/ProgramFilesX86/BootCheck/7zr.exe" i </dev/null 2>&1; echo "exit=$?"
      msix-install --remove ISOBuilder.BootCheck >/dev/null 2>&1' "${wdir}" "${sample%.exe}.msix" | tr -d '\r')
    c msix-install "$(printf '%s\n' "${out}" | grep -m1 '^install-exit=') $(printf '%s\n' "${out}" | grep -m1 '7-Zip') $(printf '%s\n' "${out}" | grep -m1 '^exit=')"
  fi
fi
# Win32 subsystem (D-043): the state of each layer, and whether the running wineserver holds the
# kernel's NT sync device while a Windows program runs.
if [ -n "${wdir}" ] && command -v win32-subsystem >/dev/null; then
  win32=$(su -s /bin/sh "${live}" -c 'win32-subsystem status; echo "exit=$?"' 2>&1)
  for k in kernel-ntsync object-manager native-api win32-dlls sdk-functions exit; do
    c "win32-${k}" "$(printf '%s\n' "${win32}" | sed -n "s/^${k}[:=] *//p" | head -n 1)"
  done
  out=$(wine_as_live win32-subsystem test --prefix "${wdir}/prefix")
  c win32-test "$(printf '%s\n' "${out}" | tr -s '\n ' ' ')"
  c win32-ntsync-used "$(printf '%s\n' "${out}" | sed -n 's/^kernel-sync: *\([a-z]*\).*/\1/p' | head -n 1)"
fi
# WineASIO (D-047): a new Windows folder has the 64-bit ASIO driver registered ("wine" starts the
# 32-bit reg, which looks in the 32-bit part unless told otherwise).
if [ -n "${wdir}" ] && [ -f /usr/share/doc/wineasio/copyright ]; then
  out=$(wine_as_live wine reg query 'HKLM\Software\ASIO\WineASIO' /reg:64)
  c wineasio "$(printf '%s\n' "${out}" | grep -i 'clsid' | tr -s ' \t' ' ') $(printf '%s\n' "${out}" | grep -m1 '^exit=')"
fi
[ -n "${wdir}" ] && rm -rf "${wdir}"
if [ -n "${live}" ] && command -v windows-plugins >/dev/null; then
  c windows-plugins "$(su -s /bin/sh "${live}" -c 'windows-plugins list 2>&1; echo "exit=$?"' | tr '\n' ' ' | cut -c1-1500)"
fi
c wine-checks-seconds "$(( $(date +%s) - wine_t0 ))"
# yabridge with iLok: the session has yabridge's WINELOADER, and it picks Wine by prefix.
for sel in /usr/libexec/*/wine-select; do
  if [ ! -x "${sel}" ] || [ -z "${live}" ]; then continue; fi
  uid=$(id -u "${live}")
  c wineloader-session "$(su -s /bin/sh "${live}" -c "XDG_RUNTIME_DIR=/run/user/${uid} systemctl --user show-environment" 2>&1 | sed -n 's/^WINELOADER=//p')"
  # shellcheck disable=SC2016 # expanded by the live user's shell
  c wine-select-ilok "$(su -s /bin/sh "${live}" -c 'WINEPREFIX="$HOME/.wine-ilok" "$1" --version' sh "${sel}" 2>&1)"
  # shellcheck disable=SC2016 # expanded by the live user's shell
  c wine-select-default "$(su -s /bin/sh "${live}" -c '"$1" --version' sh "${sel}" 2>&1)"
done
c pipewire-jack "$(dpkg-query -W -f '${Version}' pipewire-jack 2>/dev/null)"
# DAW mode and the Latency Checker (D-046): the live user switches DAW mode on by hand, the
# service says it is on, and a short measurement gives figures.
if [ -n "${live}" ] && command -v daw-mode >/dev/null; then
  c daw-mode-unit "$(systemctl is-active daw-mode.service 2>&1)"
  su -s /bin/sh "${live}" -c 'daw-mode on' >/dev/null 2>&1; sleep 8
  c daw-mode-on "$(daw-mode status 2>&1 | tr -s '\n ' ' ' | cut -c1-1500)"
  su -s /bin/sh "${live}" -c 'daw-mode auto' >/dev/null 2>&1; sleep 8
  c daw-mode-auto "$(daw-mode status 2>&1 | tr -s '\n ' ' ' | cut -c1-1500)"
fi
if [ -n "${live}" ] && command -v latency-check >/dev/null; then
  out=$(su -s /bin/sh "${live}" -c 'timeout 300 latency-check --seconds 3 --json - 2>&1; echo "exit=$?"' | tr -s '\n ' ' ')
  out=${out% }
  c latency-check "$(printf '%s' "${out}" | cut -c1-1200) exit=${out##*exit=}"
fi
# Name, language, time zone and keyboard (D-049).
c pretty-name "$(sed -n 's/^PRETTY_NAME=//p' /etc/os-release | tr -d '"')"
c os-id "$(sed -n 's/^ID=//p' /etc/os-release)"
c timezone "$(readlink -f /etc/localtime | sed 's|.*/zoneinfo/||')"
if [ -n "${live}" ]; then
  c session-lang "$(tr '\0' '\n' < "/proc/$(pgrep -o -u "${live}" -x gnome-shell)/environ" 2>/dev/null | sed -n 's/^LANG=//p')"
fi
c keyboard "$(sed -n 's/^XKB\(LAYOUT\|VARIANT\)=//p' /etc/default/keyboard | tr -d '"' | paste -sd :)"
c shell-crashes "$(journalctl -b --no-pager 2>/dev/null | grep -ciE 'gnome-shell.*(segfault|core dump)|Process .*gnome-shell.* dumped core')"
c js-errors "$(journalctl -b --no-pager 2>/dev/null | grep -c 'JS ERROR')"
journalctl -b --no-pager -o short-monotonic 2>/dev/null | grep -iE 'JS ERROR|segfault|dumped core|extension.*error' | tail -n 30 | sed 's/^/ISOBUILDER-CHECK|journal|/'
journalctl -b --no-pager -o short-monotonic 2>/dev/null | grep -iE 'ding@|desktop-icons|rastersoft' | tail -n 20 | sed 's/^/ISOBUILDER-CHECK|journal|/'
c end "$(date -u +%FT%TZ)"
