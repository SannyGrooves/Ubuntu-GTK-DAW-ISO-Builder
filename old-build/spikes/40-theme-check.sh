#!/usr/bin/env bash
# Phase 0 spike: read the effective theme defaults and extension metadata inside the built image.
# Sources: S19 (metadata.json shell-version), S20 (GSettings defaults), decisions H6.
set -euo pipefail
REPORT="${REPORT:-$PWD/spike-report.txt}"
IMAGE="${IMAGE:-localhost/spike-desktop}"

podman run --rm -e GSETTINGS_BACKEND=memory "$IMAGE:latest" sh -c '
  echo "== theme check =="
  echo "gnome-shell: $(gnome-shell --version 2>/dev/null || echo missing)"
  echo "gtk-theme: $(gsettings get org.gnome.desktop.interface gtk-theme)"
  echo "enabled-extensions: $(gsettings get org.gnome.shell enabled-extensions)"
  echo "user-theme name: $(gsettings get org.gnome.shell.extensions.user-theme name 2>&1)"
  echo "theme dirs: $(ls -d /usr/share/themes/WhiteSur* 2>/dev/null | tr "\n" " ")"
  echo "gtk4 skel: $(ls /etc/skel/.config/gtk-4.0 2>/dev/null | tr "\n" " ")"
  for u in user-theme@gnome-shell-extensions.gcampax.github.com blur-my-shell@aunetx; do
    f="/usr/share/gnome-shell/extensions/$u/metadata.json"
    if [ -f "$f" ]; then
      echo "$u shell-version: $(python3 -c "import json;print(json.load(open(\"$f\"))[\"shell-version\"])")"
    else
      echo "$u: metadata.json missing"
    fi
  done
  echo "overrides: $(ls /usr/share/glib-2.0/schemas/*.gschema.override 2>/dev/null | tr "\n" " ")"
' | tee -a "$REPORT"
