#!/usr/bin/env bash
# Phase 0 spike: boot the ISO headless with UEFI firmware and wait for the boot marker on serial.
# Sources: S29 (QEMU). The marker unit is added by the `live` stage of the recipe.
set -euo pipefail
WORK="${WORK:-$HOME/.cache/isobuilder/spike}"
REPORT="${REPORT:-$PWD/spike-report.txt}"
ISO="${ISO:-$WORK/spike-desktop.iso}"
TIMEOUT="${BOOT_TIMEOUT:-}"
MARKER="ISOBUILDER-BOOT-OK"

code=""; vars=""
for c in /usr/share/OVMF/OVMF_CODE_4M.fd /usr/share/OVMF/OVMF_CODE.fd /usr/share/ovmf/OVMF.fd; do
  [ -f "$c" ] && { code="$c"; break; }
done
for v in /usr/share/OVMF/OVMF_VARS_4M.fd /usr/share/OVMF/OVMF_VARS.fd; do
  [ -f "$v" ] && { vars="$v"; break; }
done
[ -n "$code" ] || { echo "boot test: NOT RUN (no UEFI firmware found)" | tee -a "$REPORT"; exit 0; }

accel=tcg
if [ -w /dev/kvm ]; then accel=kvm; fi
if [ -z "$TIMEOUT" ]; then
  if [ "$accel" = kvm ]; then TIMEOUT=600; else TIMEOUT=2700; fi
fi

serial="$WORK/serial.log"; : > "$serial"
fw_vars="$WORK/ovmf-vars.fd"
pflash_vars=()
if [ -n "$vars" ]; then cp "$vars" "$fw_vars"; pflash_vars=(-drive "if=pflash,format=raw,file=$fw_vars"); fi

qemu-system-x86_64 -machine "q35,accel=$accel" -m 4096 -smp 2 \
  -drive "if=pflash,format=raw,readonly=on,file=$code" "${pflash_vars[@]}" \
  -cdrom "$ISO" -boot d -display none -serial "file:$serial" -no-reboot &
qpid=$!
trap 'kill "$qpid" 2>/dev/null || true' EXIT

result="failed (timeout ${TIMEOUT}s)"
for ((i = 0; i < TIMEOUT; i += 5)); do
  if grep -q "$MARKER" "$serial"; then result="passed after ${i}s"; break; fi
  if ! kill -0 "$qpid" 2>/dev/null; then result="failed (qemu exited)"; break; fi
  sleep 5
done
kill "$qpid" 2>/dev/null || true

{
  echo "== boot test =="
  echo "accelerator: $accel"
  echo "result: $result"
  echo "serial tail:"; tail -n 15 "$serial"
} | tee -a "$REPORT"
