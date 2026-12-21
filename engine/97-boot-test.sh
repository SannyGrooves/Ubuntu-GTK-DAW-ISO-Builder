#!/usr/bin/env bash
# Headless boot tests (section 11, S29, S56). They boot a TEST COPY of the built ISO that differs
# only by a check unit in the live layer and a serial console on the kernel command line; the
# product ISO is not changed. Usage: 97-boot-test.sh build.json BOOT... where BOOT is bios, uefi,
# bios-floor or uefi-floor. A "-floor" boot runs at the legacy hardware floor
# (legacy.floor_ram_mib, 2 vCPU; section 9: constrained QEMU machine under both firmwares).
# U5 (D-035): the test copy is built once, then the boots run side by side when the machine has
# free memory for all of them plus 2 GiB, otherwise one after another. KVM is used when /dev/kvm
# is writable (Linux, or WSL2 with nested virtualization).
STAGE=boot-test
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
[ "$#" -ge 2 ] || die "usage: $0 build.json BOOT..."
shift
boots=("$@")
for id in "${boots[@]}"; do
  case "${id}" in bios|uefi|bios-floor|uefi-floor) ;; *) die "unknown boot ${id}" ;; esac
done
# Results of an earlier boot test, with the same or other boots, never count for this one (U5).
for id in bios uefi bios-floor uefi-floor; do
  rm -f "${REPORT}/boot-${id}.json" "${REPORT}/serial-${id}.log" "${REPORT}/screen-${id}.ppm"
done
rm -f "${REPORT}/boot-matrix.json"
command -v qemu-system-x86_64 >/dev/null || { progress not-run "QEMU is not installed"; exit 0; }
test_iso="${WORK}/boot-test.iso"
# The test copy is rebuilt when the ISO, the check script, the Wine choice or the planted readiness
# timeout changed. ISOBUILDER_BOOT_READY_TIMEOUT=<s> puts isobuilder.ready_timeout=<s> on the test
# copy's kernel command line, to test the not-ready path (U5).
ready_timeout="${ISOBUILDER_BOOT_READY_TIMEOUT:-}"
case "${ready_timeout}" in ''|*[!0-9]*) ready_timeout="" ;; esac
# ISOBUILDER_BOOT_PLANT_SLOW_SHELL=<s> delays GNOME Shell's start by <s> seconds in the test copy
# only, to test that a slow session gives "not ready" and not "failed" (U5).
slow_shell="${ISOBUILDER_BOOT_PLANT_SLOW_SHELL:-}"
case "${slow_shell}" in ''|*[!0-9]*) slow_shell="" ;; esac
key="$(sha256_of "${ENGINE_DIR}/lib/boot-check.sh") $(sha256_of "$0") wine=$(jget wine.options.enabled) winapps=$(jget wine.options.windowsApps) win32=$(jget wine.options.win32Subsystem) ready_timeout=${ready_timeout} slow_shell=${slow_shell}"
if [ ! -f "${test_iso}" ] || [ "${test_iso}" -ot "$(jget output_iso)" ] || [ "$(cat "${WORK}/boot-test.key" 2>/dev/null)" != "${key}" ]; then
  progress running "build the test copy"
  C="${ISO_TREE}/casper"
  need_layout
  live=$(lget layers.live)
  t="${WORK}/boot-test"
  # The test copy is made by swapping files in the ISO tree and putting them back. restore_tree
  # puts back whatever was swapped; it runs before a new attempt (a stage that died half-way left
  # the product's files in ${t}) and on any exit until the swap is undone (U5: a full disk made
  # xorriso fail, and the retry deleted the saved product live layer).
  restore_tree() {
    [ -f "${t}/live.product" ] && mv -f "${t}/live.product" "${C}/${live}.squashfs"
    [ -f "${t}/md5sum.txt" ] && mv -f "${t}/md5sum.txt" "${ISO_TREE}/md5sum.txt"
    for f in grub.cfg loopback.cfg; do [ -f "${t}/${f}" ] && cp -p "${t}/${f}" "${ISO_TREE}/boot/grub/${f}"; done
    rm -f "${LIVE}/usr/local/sbin/isobuilder-boot-check" "${LIVE}/etc/systemd/system/isobuilder-boot-check.service" \
          "${LIVE}/etc/systemd/system/graphical.target.wants/isobuilder-boot-check.service"
    rm -rf "${LIVE}/usr/local/share/isobuilder-boot-check"
    rm -f "${LIVE}"/etc/systemd/user/org.gnome.Shell@*.service.d/isobuilder-planted-slow.conf
    rmdir "${LIVE}"/etc/systemd/user/org.gnome.Shell@*.service.d 2>/dev/null || true
    return 0
  }
  [ -d "${t}" ] && restore_tree
  rm -rf "${t}"; mkdir -p "${t}"
  trap 'restore_tree; rm -f "${test_iso}"' EXIT
  install -D -m 0755 "${ENGINE_DIR}/lib/boot-check.sh" "${LIVE}/usr/local/sbin/isobuilder-boot-check"
  sample="${LIVE}/usr/local/share/isobuilder-boot-check/sample.exe"
  if [ "$(jget wine.options.enabled)" = true ]; then
    [ -f "${CACHE}/wine-sample-exe.exe" ] || die "the Wine sample .exe is not fetched"
    install -D -m 0644 "${CACHE}/wine-sample-exe.exe" "${sample}"
    if [ "$(jget wine.options.windowsApps)" = true ]; then
      # A desktop (full-trust) MSIX made here around the same sample program, for msix-install.
      python3 -I - "${sample}" "${sample%.exe}.msix" <<'PY'
import sys, zipfile
exe, out = sys.argv[1], sys.argv[2]
manifest = """<?xml version="1.0" encoding="utf-8"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10"
         xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10"
         xmlns:rescap="http://schemas.microsoft.com/appx/manifest/foundation/windows10/restrictedcapabilities">
  <Identity Name="ISOBuilder.BootCheck" Version="1.0.0.0" Publisher="CN=ISO Builder boot check" ProcessorArchitecture="x86"/>
  <Properties><DisplayName>Boot check sample</DisplayName><PublisherDisplayName>ISO Builder</PublisherDisplayName><Logo>Assets\\Logo.png</Logo></Properties>
  <Capabilities><rescap:Capability Name="runFullTrust"/></Capabilities>
  <Applications>
    <Application Id="App" Executable="VFS\\ProgramFilesX86\\BootCheck\\7zr.exe" EntryPoint="Windows.FullTrustApplication">
      <uap:VisualElements DisplayName="Boot check sample" Description="7-Zip console" Square150x150Logo="Assets\\Logo.png" Square44x44Logo="Assets\\Logo.png" BackgroundColor="transparent"/>
    </Application>
  </Applications>
</Package>"""
with zipfile.ZipFile(out, "w") as z:
    z.writestr("AppxManifest.xml", manifest)
    z.write(exe, "VFS/ProgramFilesX86/BootCheck/7zr.exe")
PY
    fi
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
  if [ -n "${slow_shell}" ]; then
    for u in org.gnome.Shell@wayland.service org.gnome.Shell@x11.service; do
      d="${LIVE}/etc/systemd/user/${u}.d"; mkdir -p "${d}"
      printf '[Service]\nExecStartPre=/bin/sleep %s\nTimeoutStartSec=%s\n' "${slow_shell}" "$((slow_shell + 120))" > "${d}/isobuilder-planted-slow.conf"
    done
  fi
  mv "${C}/${live}.squashfs" "${t}/live.product"
  mksquashfs "${LIVE}" "${C}/${live}.squashfs" -comp zstd -xattrs -noappend -no-progress -quiet
  for f in grub.cfg loopback.cfg; do
    cp -p "${ISO_TREE}/boot/grub/${f}" "${t}/${f}"
    sed -i "s|^\\(\\s*linux\\s\\+/casper/vmlinuz\\b.*\\)--- quiet splash|\\1--- console=tty0 console=ttyS0,115200${ready_timeout:+ isobuilder.ready_timeout=${ready_timeout}}|" "${ISO_TREE}/boot/grub/${f}"
  done
  sed "s|-o '$(jget output_iso)'|-o '${test_iso}'|" "${WORK}/xorriso-cmd.sh" > "${t}/cmd.sh"
  mv "${ISO_TREE}/md5sum.txt" "${t}/md5sum.txt"
  bash "${t}/cmd.sh" 2> "${REPORT}/xorriso-test.log" || die "test-copy xorriso failed: $(grep -m1 FAILURE "${REPORT}/xorriso-test.log")"
  restore_tree
  trap - EXIT
  rm -f "${t}/grub.cfg" "${t}/loopback.cfg"
  printf '%s\n' "${key}" > "${WORK}/boot-test.key"
fi
accel=tcg; cpu="${ISOBUILDER_BOOT_CPU:-qemu64,+ssse3,+sse4.1,+sse4.2,+popcnt,+cx16}"
if [ -w /dev/kvm ]; then accel=kvm; cpu=host; fi
timeout="${ISOBUILDER_BOOT_TIMEOUT:-1500}"
floor_mem=$(jget legacy.floor_ram_mib --required)
mem_of() { case "$1" in *-floor) echo "${floor_mem}" ;; *) echo "${ISOBUILDER_BOOT_MEM:-6144}" ;; esac; }
smp_of() { case "$1" in *-floor) echo 2 ;; *) echo "${ISOBUILDER_BOOT_SMP:-4}" ;; esac; }

# boot_one ID: one QEMU run; writes report/boot-ID.json and report/serial-ID.log.
boot_one() {
  local id="$1" fw="${1%-floor}" STAGE="boot-$1" mem smp code vars_src log mon start qpid result secs
  mem=$(mem_of "${id}"); smp=$(smp_of "${id}")
  local fwargs=()
  if [ "${fw}" = uefi ]; then
    code=""
    for c in /usr/share/OVMF/OVMF_CODE_4M.fd /usr/share/OVMF/OVMF_CODE.fd /usr/share/ovmf/OVMF.fd; do [ -f "${c}" ] && { code="${c}"; break; }; done
    [ -n "${code}" ] || { progress not-run "OVMF firmware is not installed"; return 0; }
    vars_src="${code/CODE/VARS}"; [ -f "${vars_src}" ] || vars_src=""
    if [ -n "${vars_src}" ]; then
      cp "${vars_src}" "${WORK}/ovmf-vars-${id}.fd"
      fwargs=(-drive "if=pflash,format=raw,readonly=on,file=${code}" -drive "if=pflash,format=raw,file=${WORK}/ovmf-vars-${id}.fd")
    else
      fwargs=(-bios "${code}")
    fi
  fi
  log="${REPORT}/serial-${id}.log"; mon="${WORK}/qemu-${id}.sock"; : > "${log}"; rm -f "${mon}" "${REPORT}/boot-${id}.json"
  progress running "QEMU ${accel}, ${smp} vCPU, ${mem} MiB, timeout ${timeout}s, ${BOOT_SIDE:-1} running"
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
  printf '{"firmware":"%s","accel":"%s","cpu":"%s","memory_mib":%s,"vcpus":%s,"seconds":%s,"result":"%s","parallel":%s}\n' \
    "${id}" "${accel}" "${cpu}" "${mem}" "${smp}" "${secs}" "${result}" "${BOOT_SIDE:-1}" > "${REPORT}/boot-${id}.json"
  if [ "${result}" = finished ]; then
    progress passed "booted in ${secs}s (${accel})"
  else
    progress failed "no check output within ${timeout}s (see serial-${id}.log)"
    return 1
  fi
}

# Scheduling (U5): a boot starts while the running boots plus this one leave 2 GiB of the memory
# that was free at the start, and their vCPUs fit the host's CPUs (TCG boots that share cores only
# slow each other down). With nothing running, the next boot always starts.
avail=$(( $(sed -n 's/^MemAvailable:[[:space:]]*\([0-9]*\) kB/\1/p' /proc/meminfo) / 1024 ))
cpus=$(nproc)
[ "${ISOBUILDER_BOOT_PARALLEL:-auto}" != off ] || cpus=0
progress running "${#boots[@]} boots, ${accel}; ${avail} MiB free, ${cpus} CPUs for side-by-side boots"
start_all=$(date +%s)
failed=(); queue=("${boots[@]}"); declare -A running=()
mem_used=0; cpu_used=0; parallel=1
while [ "${#queue[@]}" -gt 0 ] || [ "${#running[@]}" -gt 0 ]; do
  while [ "${#queue[@]}" -gt 0 ]; do
    id="${queue[0]}"; m=$(mem_of "${id}"); n=$(smp_of "${id}")
    if [ "${#running[@]}" -gt 0 ] && { [ $(( mem_used + m + 2048 )) -gt "${avail}" ] || [ $(( cpu_used + n )) -gt "${cpus}" ]; }; then break; fi
    queue=("${queue[@]:1}")
    mem_used=$(( mem_used + m )); cpu_used=$(( cpu_used + n ))
    side=$(( ${#running[@]} + 1 )); [ "${side}" -le "${parallel}" ] || parallel="${side}"
    BOOT_SIDE="${side}" boot_one "${id}" & running[$!]="${id}"
  done
  done_pid=""
  rc=0; wait -n -p done_pid "${!running[@]}" || rc=$?
  id="${running[${done_pid}]}"; unset "running[${done_pid}]"
  [ "${rc}" -eq 0 ] || failed+=("${id}")
  mem_used=$(( mem_used - $(mem_of "${id}") )); cpu_used=$(( cpu_used - $(smp_of "${id}") ))
done
wall=$(( $(date +%s) - start_all ))
printf '{"boots":"%s","accel":"%s","max_side_by_side":%s,"free_mib":%s,"cpus":%s,"wall_seconds":%s}\n' \
  "${boots[*]}" "${accel}" "${parallel}" "${avail}" "$(nproc)" "${wall}" > "${REPORT}/boot-matrix.json"
[ "${#failed[@]}" -eq 0 ] || die "no check output from ${failed[*]} (see the serial logs)"
progress passed "${#boots[@]} boots in ${wall}s (at most ${parallel} side by side)"
