#!/bin/sh
# Test ISO only: print the effective theme defaults and the display-manager state to the
# serial console (read by 30-boot-test.sh). GSETTINGS_BACKEND=memory reads the compiled
# schema defaults, overrides included, without a user session; XDG_CURRENT_DESKTOP=ubuntu:GNOME
# selects the ':ubuntu' override sections the same way the Ubuntu session does.
sleep 120   # give the live user session time to start (software rendering is slow)
echo "ISOBUILDER-SPIKE begin"
echo "ISOBUILDER-SPIKE gdm=$(systemctl is-active gdm)"
echo "ISOBUILDER-SPIKE display-manager=$(systemctl is-active display-manager)"
echo "ISOBUILDER-SPIKE cmdline=$(cat /proc/cmdline)"
for kv in "org.gnome.desktop.interface gtk-theme" "org.gnome.desktop.interface icon-theme" \
          "org.gnome.desktop.interface cursor-theme" "org.gnome.desktop.interface color-scheme" \
          "org.gnome.shell enabled-extensions" "org.gnome.shell.extensions.user-theme name" \
          "org.gnome.shell.extensions.dash-to-dock dock-position" \
          "org.gnome.desktop.wm.preferences button-layout"; do
  # shellcheck disable=SC2086 # schema and key are two words on purpose
  v=$(GSETTINGS_BACKEND=memory XDG_CURRENT_DESKTOP=ubuntu:GNOME gsettings get $kv 2>&1)
  echo "ISOBUILDER-SPIKE gsettings ${kv} = ${v}"
done
for d in /usr/share/themes/WhiteSur-Dark /usr/share/icons/WhiteSur-dark /usr/share/icons/WhiteSur-cursors \
         /usr/share/gnome-shell/extensions/user-theme@gnome-shell-extensions.gcampax.github.com \
         /usr/share/gnome-shell/extensions/blur-my-shell@aunetx /etc/skel/.config/gtk-4.0/gtk.css; do
  if [ -e "$d" ]; then echo "ISOBUILDER-SPIKE exists ${d}"; else echo "ISOBUILDER-SPIKE missing ${d}"; fi
done
echo "ISOBUILDER-SPIKE gnome-shell=$(gnome-shell --version 2>/dev/null)"
echo "ISOBUILDER-SPIKE pipewire-jack=$(dpkg-query -W -f '${Version}' pipewire-jack 2>/dev/null)"
# GNOME Shell and extension errors from this boot, so a failed session is visible in the log.
journalctl -b --no-pager -o short-monotonic 2>/dev/null \
  | grep -iE "gnome-shell|JS ERROR|extension|segfault|core dump|gnome-session" \
  | grep -viE "isobuilder-spike" | tail -n 80 | sed 's/^/ISOBUILDER-SPIKE journal /'
echo "ISOBUILDER-SPIKE end"
