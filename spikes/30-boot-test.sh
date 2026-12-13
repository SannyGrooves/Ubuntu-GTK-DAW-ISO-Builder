#!/usr/bin/env bash
# Spike step 30 (adapted from the earlier spikes/30-boot-test.sh): boot the rebuilt ISO headless
# in QEMU (S29) under SeaBIOS or OVMF (S56) and wait for the test marker on the serial console.
# Usage: 30-boot-test.sh bios|uefi. A check that cannot run is reported as "not run" (rule 6).
set -euo pipefail
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
fw="${1:?bios or uefi}"
STAGE="boot-${fw}"
: "${SPIKE_OUT_ISO:=${OUT}/spike-24.04-whitesur.iso}"
: "${SPIKE_BOOT_RAM:=4096}"
: "${SPIKE_BOOT_CPUS:=4}"
# CPU model: an x86-64-v2 feature set. With '-cpu max' under software emulation, Mesa's llvmpipe
# segfaulted and GNOME Shell crashed, on the stock ISO too (control boot, 2026-12-13).
: "${SPIKE_BOOT_CPU:=qemu64,+ssse3,+sse4.1,+sse4.2,+popcnt,+cx16}"
MARKER="ISOBUILDER-SPIKE end"

accel=tcg
if [ -w /dev/kvm ]; then accel=kvm; fi
: "${SPIKE_BOOT_TIMEOUT:=$([ "${accel}" = kvm ] && echo 900 || echo 3600)}"

fwargs=()
if [ "${fw}" = uefi ]; then
  code=/usr/share/OVMF/OVMF_CODE_4M.fd; vars=/usr/share/OVMF/OVMF_VARS_4M.fd
  if [ ! -f "${code}" ] || [ ! -f "${vars}" ]; then
    echo "${STAGE}: not run (no OVMF firmware)" | tee -a "${REPORT}/boot.txt"; exit 0
  fi
  cp "${vars}" "${SPIKE_WORK}/ovmf-vars.fd"
  fwargs=(-drive "if=pflash,format=raw,readonly=on,file=${code}"
          -drive "if=pflash,format=raw,file=${SPIKE_WORK}/ovmf-vars.fd")
fi
# SeaBIOS is QEMU's default firmware for the pc/q35 machines.

serial="${REPORT}/serial-${fw}.log"; : > "${serial}"
mon="${SPIKE_WORK}/qemu-${fw}.mon"; rm -f "${mon}"
progress "${STAGE}" running "accel=${accel} cpu=${SPIKE_BOOT_CPU} ram=${SPIKE_BOOT_RAM}M cpus=${SPIKE_BOOT_CPUS} timeout=${SPIKE_BOOT_TIMEOUT}s"
qemu-system-x86_64 -machine "q35,accel=${accel}" -cpu "${SPIKE_BOOT_CPU}" -m "${SPIKE_BOOT_RAM}" -smp "${SPIKE_BOOT_CPUS}" \
  "${fwargs[@]}" -cdrom "${SPIKE_OUT_ISO}" -boot d -vga std -display none \
  -serial "file:${serial}" -monitor "unix:${mon},server,nowait" -no-reboot &
qpid=$!
trap 'kill "${qpid}" 2>/dev/null || true' EXIT

start=$(date +%s); result="failed (timeout ${SPIKE_BOOT_TIMEOUT}s)"
while :; do
  now=$(date +%s); el=$((now - start))
  if grep -q "${MARKER}" "${serial}"; then result="passed after ${el}s"; break; fi
  if ! kill -0 "${qpid}" 2>/dev/null; then result="failed (qemu exited after ${el}s)"; break; fi
  [ "${el}" -ge "${SPIKE_BOOT_TIMEOUT}" ] && break
  sleep 10
done
# Screenshot of the display as evidence (the GDM/live desktop, or wherever the boot stopped).
if [ -S "${mon}" ]; then
  python3 -I - "${mon}" "${REPORT}/screen-${fw}.ppm" <<'PY' || true
import socket, sys, time
s = socket.socket(socket.AF_UNIX); s.connect(sys.argv[1]); time.sleep(0.5); s.recv(4096)
s.sendall(("screendump %s\n" % sys.argv[2]).encode()); time.sleep(3); s.close()
PY
fi
kill "${qpid}" 2>/dev/null || true
{
  echo "== ${STAGE} =="
  echo "accelerator: ${accel}, cpu: ${SPIKE_BOOT_CPU}"
  echo "result: ${result}"
  grep "ISOBUILDER-SPIKE" "${serial}" || echo "(no marker lines)"
} | tee -a "${REPORT}/boot.txt"
case "${result}" in passed*) progress "${STAGE}" passed "${result}";; *) progress "${STAGE}" failed "${result}"; exit 1;; esac
