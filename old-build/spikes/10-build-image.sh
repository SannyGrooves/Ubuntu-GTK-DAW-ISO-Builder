#!/usr/bin/env bash
# Phase 0 spike: generate the Containerfile with Vib and build both stages with Podman.
# Sources: S1/S2 (vib test, vib build -o), S6 (custom-image image-info pattern), S23.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
REPO="$(cd "$HERE/.." && pwd)"
WORK="${WORK:-$HOME/.cache/isobuilder/spike}"
REPORT="${REPORT:-$PWD/spike-report.txt}"
IMAGE="${IMAGE:-localhost/spike-desktop}"

case "$WORK" in /mnt/*) echo "WORK must be on the Linux file system, not $WORK" >&2; exit 2;; esac
mkdir -p "$WORK"
rsync -a --delete "$HERE/recipe/" "$WORK/project/"

inc="$WORK/project/includes.container"
mkdir -p "$inc/image-info" "$inc/usr/share/isobuilder/build"
printf '%s' "$IMAGE" > "$inc/image-info/image-name"
printf '%s' "ghcr.io/vanilla-os/gnome:latest" > "$inc/image-info/base-image-name"
cp "$REPO/internal/theme/assets/theme-defaults.py" "$inc/usr/share/isobuilder/build/theme-defaults.py"
cat > "$inc/usr/share/isobuilder/build/debian-stable.list" <<'EOF'
deb http://deb.debian.org/debian/ trixie main non-free contrib non-free-firmware
deb http://security.debian.org/debian-security trixie-security main non-free contrib non-free-firmware
deb http://deb.debian.org/debian/ trixie-updates main non-free contrib non-free-firmware
EOF
cat > "$inc/usr/share/isobuilder/build/debian-stable.pref" <<'EOF'
Package: *
Pin: release n=trixie
Pin-Priority: 100

Package: *
Pin: release n=trixie-security
Pin-Priority: 100

Package: *
Pin: release n=trixie-updates
Pin-Priority: 100
EOF

cd "$WORK/project"
vib test recipe.yml
vib build -o Containerfile recipe.yml
echo "== generated Containerfile: $(wc -l < Containerfile) lines ==" | tee -a "$REPORT"

before_kb="$(df --output=used -k "$HOME" | tail -n1)"
start="$(date +%s)"
/usr/bin/time -v podman build --target build -t "$IMAGE:latest" -f Containerfile . 2> "$WORK/time-build.txt"
/usr/bin/time -v podman build --target live -t "$IMAGE-live:latest" -f Containerfile . 2> "$WORK/time-live.txt"
end="$(date +%s)"
after_kb="$(df --output=used -k "$HOME" | tail -n1)"

{
  echo "== image build =="
  echo "seconds: $((end - start))"
  echo "disk used by build (KiB, approx): $((after_kb - before_kb))"
  grep -h "Maximum resident set size" "$WORK/time-build.txt" "$WORK/time-live.txt" | sed 's/^/peak RSS of podman client: /'
  echo "gnome-shell in image: $(podman run --rm "$IMAGE:latest" gnome-shell --version 2>&1 || echo 'not found')"
  echo "debian suite in image: $(podman run --rm "$IMAGE:latest" sh -c 'grep -h ^deb /etc/apt/sources.list /etc/apt/sources.list.d/*.list 2>/dev/null' | tr '\n' ';')"
  echo "kernel modules dirs: $(podman run --rm "$IMAGE:latest" ls /usr/lib/modules | tr '\n' ' ')"
} | tee -a "$REPORT"
