#!/usr/bin/env bash
# Spike step 40 (adapted from the earlier spikes/40-theme-check.sh): static theme checks in the
# customized root (section 7 "Verify after build"), plus the values the booted live session
# printed on the serial console (30-boot-test.sh). Reports passed / failed / not run per check.
set -euo pipefail
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
out="${REPORT}/theme-check.txt"; : > "${out}"
fails=0
check() { # name status detail
  printf '%-48s %-8s %s\n' "$1" "$2" "$3" | tee -a "${out}"
  if [ "$2" = failed ]; then fails=$((fails + 1)); fi
}
for d in usr/share/themes/WhiteSur-Dark usr/share/themes/WhiteSur-Light usr/share/icons/WhiteSur-dark \
         usr/share/icons/WhiteSur-cursors etc/skel/.config/gtk-4.0/gtk.css; do
  if [ -e "${ROOT}/${d}" ]; then check "exists /${d}" passed ""; else check "exists /${d}" failed "missing"; fi
done
major=$(python3 -I -c 'import json,sys; print(json.load(open(sys.argv[1]))["gnome_shell_major"])' "${REPORT}/analysis.json")
for uuid in user-theme@gnome-shell-extensions.gcampax.github.com blur-my-shell@aunetx ubuntu-dock@ubuntu.com; do
  meta="${ROOT}/usr/share/gnome-shell/extensions/${uuid}/metadata.json"
  if [ ! -f "${meta}" ]; then check "extension ${uuid}" failed "not installed"; continue; fi
  if python3 -I -c 'import json,sys; sys.exit(0 if sys.argv[2] in json.load(open(sys.argv[1]))["shell-version"] else 1)' "${meta}" "${major}"; then
    check "extension ${uuid}" passed "lists Shell ${major}"
  else
    check "extension ${uuid}" failed "does not list Shell ${major}"
  fi
done
docks=$(find "${ROOT}/usr/share/gnome-shell/extensions" -maxdepth 1 -name '*dock*' | wc -l)
if [ "${docks}" -eq 1 ]; then check "exactly one dock" passed ""; else check "exactly one dock" failed "${docks} found"; fi

# Effective defaults read inside the booted live session (serial marker lines).
for fw in bios uefi; do
  s="${REPORT}/serial-${fw}.log"
  if ! grep -q "ISOBUILDER-SPIKE end" "${s}" 2>/dev/null; then
    check "live session defaults (${fw})" "not run" "no marker from a booted live session"; continue
  fi
  for want in "gtk-theme = 'WhiteSur-Dark'" "icon-theme = 'WhiteSur-dark'" "cursor-theme = 'WhiteSur-cursors'" \
              "color-scheme = 'prefer-dark'" "user-theme name = 'WhiteSur-Dark'" "dock-position = 'BOTTOM'" \
              "blur-my-shell@aunetx" "user-theme@gnome-shell-extensions.gcampax.github.com" "ubuntu-dock@ubuntu.com"; do
    if grep -F "ISOBUILDER-SPIKE gsettings" "${s}" | grep -qF "${want}"; then
      check "live ${fw}: ${want}" passed ""
    else
      check "live ${fw}: ${want}" failed "not in the effective defaults"
    fi
  done
  # Session health from the journal lines the marker unit copied (extension errors, shell crashes).
  ext_err=$(grep -a "ISOBUILDER-SPIKE journal" "${s}" | grep -aE "Extension [^ ]+: |JS ERROR" | head -3 || true)
  if [ -z "${ext_err}" ]; then check "live ${fw}: no extension errors" passed ""; else check "live ${fw}: no extension errors" failed "$(echo "${ext_err}" | head -1 | cut -c1-160)"; fi
  if grep -aq "GNOME Shell crashed" "${s}"; then
    check "live ${fw}: GNOME Shell session" failed "crashed (see the journal lines; compare the stock-ISO control in docs/test-report.md)"
  else
    check "live ${fw}: GNOME Shell session" passed "no crash in the journal"
  fi
  if grep -q "ISOBUILDER-SPIKE gdm=active" "${s}"; then check "live ${fw}: gdm active" passed ""; else check "live ${fw}: gdm active" failed "$(grep -o 'gdm=[a-z-]*' "${s}" | head -1)"; fi
done
check "installed system (after the installer)" "not run" "U14: installer automation is not part of the spike"
[ "${fails}" -eq 0 ] || exit 1
