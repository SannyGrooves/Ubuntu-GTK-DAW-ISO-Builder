#!/usr/bin/env bash
# Headless boot test (section 11, S29, S56). It boots a TEST COPY of the built ISO that differs
# only by a check unit in the live layer and a serial console on the kernel command line; the
# product ISO is not changed. Usage: 97-boot-test.sh build.json bios|uefi [floor]
# "floor" boots at the legacy hardware floor (legacy.floor_ram_mib, 2 vCPU) and writes its
# reports with a "-floor" suffix (section 9: constrained QEMU machine under both firmwares).
STAGE=boot-test
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
fw="${2:?bios or uefi}"
profile="${3:-full}"
case "${profile}" in full) id="${fw}" ;; floor) id="${fw}-floor" ;; *) die "unknown boot profile ${profile}" ;; esac
STAGE="boot-${id}"
command -v qemu-system-x86_64 >/dev/null || { progress not-run "QEMU is not installed"; exit 0; }
test_iso="${WORK}/boot-test.iso"
if [ ! -f "${test_iso}" ] || [ "${test_iso}" -ot "$(jget output_iso)" ]; then
  progress running "build the test copy"
  C="${ISO_TREE}/casper"
  need_layout
  live=$(lget layers.live)
  t="${WORK}/boot-test"; rm -rf "${t}"; mkdir -p "${t}"
  install -D -m 0755 "${ENGINE_DIR}/lib/boot-check.sh" "${LIVE}/usr/local/sbin/isobuilder-boot-check"
  sample="${LIVE}/usr/local/share/isobuilder-boot-check/sample.exe"
  if [ "$(jget wine.options.enabled)" = true ]; then
    [ -f "${CACHE}/wine-sample-exe.exe" ] || die "the Wine sample .exe is not fetched"
    install -D -m 0644 "${CACHE}/wine-sample-exe.exe" "${sample}"
  fi
  mkdir -p "${LIVE}/etc/systemd/system/graphical.target.wants"
  cat > "${LIVE}/etc/systemd/system/isobuilder-boot-check.service" <<'UNIT'
[Unit]
Description=ISO Builder boot check (test copy only)
After=graphical.target
[Service]
Type=oneshot
ExecStart=/usr/local/sbin/isobuilder-boot-check
StandardOutput=tty
TTYPath=/dev/ttyS0
[Install]
WantedBy=graphical.target
UNIT
  ln -sf ../isobuilder-boot-check.service "${LIVE}/etc/systemd/system/graphical.target.wants/isobuilder-boot-check.service"
  mv "${C}/${live}.squashfs" "${t}/live.product"
  mksquashfs "${LIVE}" "${C}/${live}.squashfs" -comp zstd -xattrs -noappend -no-progress -quiet
  rm -f "${LIVE}/usr/local/sbin/isobuilder-boot-check" "${LIVE}/etc/systemd/system/isobuilder-boot-check.service" \
        "${LIVE}/etc/systemd/system/graphical.target.wants/isobuilder-boot-check.service"
  rm -rf "${LIVE}/usr/local/share/isobuilder-boot-check"
  for f in grub.cfg loopback.cfg; do
    cp -p "${ISO_TREE}/boot/grub/${f}" "${t}/${f}"
    sed -i 's|^\(\s*linux\s\+/casper/vmlinuz\b.*\)--- quiet splash|\1--- console=tty0 console=ttyS0,115200|' "${ISO_TREE}/boot/grub/${f}"
  done
  sed "s|-o '$(jget output_iso)'|-o '${test_iso}'|" "${WORK}/xorriso-cmd.sh" > "${t}/cmd.sh"
  mv "${ISO_TREE}/md5sum.txt" "${t}/md5sum.txt"
  bash "${t}/cmd.sh" 2> "${REPORT}/xorriso-test.log" || die "test-copy xorriso failed"
  mv "${t}/live.product" "${C}/${live}.squashfs"
  mv "${t}/md5sum.txt" "${ISO_TREE}/md5sum.txt"
  for f in grub.cfg loopback.cfg; do cp -p "${t}/${f}" "${ISO_TREE}/boot/grub/${f}"; done
fi
accel=tcg; cpu="${ISOBUILDER_BOOT_CPU:-qemu64,+ssse3,+sse4.1,+sse4.2,+popcnt,+cx16}"
if [ -w /dev/kvm ]; then accel=kvm; cpu=host; fi
mem="${ISOBUILDER_BOOT_MEM:-6144}"; smp="${ISOBUILDER_BOOT_SMP:-4}"
if [ "${profile}" = floor ]; then mem=$(jget legacy.floor_ram_mib --required); smp=2; fi
timeout="${ISOBUILDER_BOOT_TIMEOUT:-1500}"
fwargs=()
if [ "${fw}" = uefi ]; then
  code=""
  for c in /usr/share/OVMF/OVMF_CODE_4M.fd /usr/share/OVMF/OVMF_CODE.fd /usr/share/ovmf/OVMF.fd; do [ -f "${c}" ] && { code="${c}"; break; }; done
  [ -n "${code}" ] || { progress not-run "OVMF firmware is not installed"; exit 0; }
  vars_src="${code/CODE/VARS}"; [ -f "${vars_src}" ] || vars_src=""
  if [ -n "${vars_src}" ]; then
    cp "${vars_src}" "${WORK}/ovmf-vars-${id}.fd"
    fwargs=(-drive "if=pflash,format=raw,readonly=on,file=${code}" -drive "if=pflash,format=raw,file=${WORK}/ovmf-vars-${id}.fd")
  else
    fwargs=(-bios "${code}")
  fi
fi
log="${REPORT}/serial-${id}.log"; mon="${WORK}/qemu-${id}.sock"; : > "${log}"; rm -f "${mon}"
progress running "QEMU ${accel}, ${smp} vCPU, ${mem} MiB, timeout ${timeout}s"
start=$(date +%s)
qemu-system-x86_64 -machine q35,accel="${accel}" -cpu "${cpu}" -smp "${smp}" -m "${mem}" "${fwargs[@]}" \
  -cdrom "${test_iso}" -boot d -display none -vga std -serial "file:${log}" \
  -monitor "unix:${mon},server,nowait" -no-reboot &
qpid=$!
result=timeout
while kill -0 "${qpid}" 2>/dev/null; do
  if grep -q 'ISOBUILDER-CHECK|end|' "${log}" 2>/dev/null; then result=finished; break; fi
  [ $(( $(date +%s) - start )) -lt "${timeout}" ] || break
  sleep 10
done
secs=$(( $(date +%s) - start ))
if [ -S "${mon}" ]; then
  printf 'screendump %s\n' "${REPORT}/screen-${id}.ppm" | python3 -I -c '
import socket, sys, time
s = socket.socket(socket.AF_UNIX); s.connect(sys.argv[1]); time.sleep(0.5); s.recv(4096)
s.sendall(sys.stdin.read().encode()); time.sleep(3); s.sendall(b"quit\n"); time.sleep(1)' "${mon}" 2>/dev/null || true
fi
kill "${qpid}" 2>/dev/null || true; wait "${qpid}" 2>/dev/null || true
tr -d '\r' < "${log}" > "${log}.tmp" && mv "${log}.tmp" "${log}"
printf '{"firmware":"%s","accel":"%s","cpu":"%s","memory_mib":%s,"seconds":%s,"result":"%s"}\n' \
  "${id}" "${accel}" "${cpu}" "${mem}" "${secs}" "${result}" > "${REPORT}/boot-${id}.json"
[ "${result}" = finished ] || die "no check output within ${timeout}s (see serial-${id}.log)"
progress passed "booted in ${secs}s (${accel})"
