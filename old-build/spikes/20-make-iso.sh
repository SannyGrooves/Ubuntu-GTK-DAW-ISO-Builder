#!/usr/bin/env bash
# Phase 0 spike: turn the `live` stage into a UEFI hybrid ISO without root and without loop mounts.
# Sources: S27 (xorriso), S28 (squashfs-tools: sqfstar reads a tar stream and keeps ownership),
#          S6 installer-image (dracut dmsquash-live, root=live:LABEL=...).
set -euo pipefail
WORK="${WORK:-$HOME/.cache/isobuilder/spike}"
REPORT="${REPORT:-$PWD/spike-report.txt}"
IMAGE="${IMAGE:-localhost/spike-desktop}"
LABEL="${LABEL:-SPIKE_DESKTOP}"
OUT="${OUT:-$WORK/spike-desktop.iso}"

root="$WORK/iso-root"
rm -rf "$root" "$WORK/efiboot.img" "$OUT"
mkdir -p "$root/LiveOS" "$root/EFI/BOOT"

cid="$(podman create "$IMAGE-live:latest" /bin/true)"
trap 'podman rm -f "$cid" >/dev/null 2>&1 || true' EXIT

start="$(date +%s)"
podman cp "$cid:/live-efi/BOOTX64.EFI" "$root/EFI/BOOT/BOOTX64.EFI"
# Rootless export keeps uid/gid/mode in the tar headers; sqfstar writes them into the image as-is.
podman export "$cid" | sqfstar -comp xz -b 1M -no-progress "$root/LiveOS/squashfs.img" live-efi

efi_kib=$(( ($(stat -c %s "$root/EFI/BOOT/BOOTX64.EFI") / 1024) + 4096 ))
mkfs.vfat -C -n EFIBOOT "$WORK/efiboot.img" "$efi_kib" >/dev/null
mmd -i "$WORK/efiboot.img" ::/EFI ::/EFI/BOOT
mcopy -i "$WORK/efiboot.img" "$root/EFI/BOOT/BOOTX64.EFI" ::/EFI/BOOT/BOOTX64.EFI

xorriso -as mkisofs \
  -iso-level 3 -full-iso9660-filenames -joliet -joliet-long -rational-rock \
  -volid "$LABEL" \
  -appended_part_as_gpt \
  -append_partition 2 C12A7328-F81F-11D2-BA4B-00A0C93EC93B "$WORK/efiboot.img" \
  -e --interval:appended_partition_2:all:: -no-emul-boot \
  -output "$OUT" "$root"
end="$(date +%s)"

{
  echo "== iso =="
  echo "seconds: $((end - start))"
  echo "size bytes: $(stat -c %s "$OUT")"
  echo "sha256: $(sha256sum "$OUT" | cut -d' ' -f1)"
  xorriso -indev "$OUT" -find / -maxdepth 2 2>/dev/null | head -n 20
} | tee -a "$REPORT"
