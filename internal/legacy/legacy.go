// Package legacy is the legacy-hardware profile (brief section 9). The always-on items are
// boot parity (kept by the engine), the source ISO's own fallback entries, and the per-user
// adaptive-effects script. zram, compression, the lean build and the hardware floor are options.
package legacy

import (
	"fmt"
	"strings"

	"isobuilder/internal/overlay"
)

// Floor is the measured hardware floor (U9, docs/legacy-hardware.md). Values from the Phase 0
// and Phase 11 QEMU runs; see docs/test-report.md.
type Floor struct {
	CPUBaseline   string `json:"cpuBaseline" yaml:"cpu_baseline"`
	LiveRAMMiB    int    `json:"liveRamMiB" yaml:"live_ram_mib"`
	ReducedRAMMiB int    `json:"reducedRamMiB" yaml:"reduced_effects_below_mib"` // below this the adaptive script reduces effects
}

// MeasuredFloor is the current floor (updated from docs/test-report.md).
var MeasuredFloor = Floor{CPUBaseline: "x86-64-v2 (SSE4.2, POPCNT)", LiveRAMMiB: 4096, ReducedRAMMiB: 4096}

// Options of the legacy profile.
type Options struct {
	Zram            bool     `yaml:"zram" json:"zram"`
	ZramMemLimitMiB int      `yaml:"zram_host_memory_limit_mib" json:"zramHostMemoryLimitMiB"`
	Compression     string   `yaml:"compression" json:"compression"`
	BlockSize       string   `yaml:"block_size" json:"blockSize"`
	Lean            bool     `yaml:"lean" json:"lean"`
	RemoveSnaps     []string `yaml:"remove_snaps,omitempty" json:"removeSnaps"`
	RemovePackages  []string `yaml:"remove_packages,omitempty" json:"removePackages"`
}

// Defaults: zram on below the floor, zstd with mksquashfs's default block size.
func Defaults() Options {
	return Options{Zram: true, ZramMemLimitMiB: MeasuredFloor.ReducedRAMMiB, Compression: "zstd", BlockSize: "128K"}
}

// Compressions offered: mksquashfs's list (S28) that the 24.04 and 26.04 kernels can read.
var Compressions = []string{"zstd", "xz", "lz4", "gzip"}

// BlockSizes offered (mksquashfs -b).
var BlockSizes = []string{"128K", "256K", "512K", "1M"}

// Validate checks option values.
func (o Options) Validate() error {
	if !in(o.Compression, Compressions) {
		return fmt.Errorf("legacy.compression: %q is not one of %s", o.Compression, strings.Join(Compressions, ", "))
	}
	if !in(o.BlockSize, BlockSizes) {
		return fmt.Errorf("legacy.block_size: %q is not one of %s", o.BlockSize, strings.Join(BlockSizes, ", "))
	}
	if o.Zram && (o.ZramMemLimitMiB < 1024 || o.ZramMemLimitMiB > 65536) {
		return fmt.Errorf("legacy.zram_host_memory_limit_mib: %d is outside 1024–65536", o.ZramMemLimitMiB)
	}
	for _, s := range o.RemoveSnaps {
		if Protected(s) {
			return fmt.Errorf("legacy.remove_snaps: %q is needed by the installer and cannot be removed", s)
		}
	}
	return nil
}

func in(v string, l []string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

// installerCritical are never removed (section 11 check 4; U8). The installer is a snap on
// both releases (ubuntu-desktop-bootstrap / subiquity) and needs snapd, core22/core24 and bare.
var installerCritical = []string{"snapd", "core22", "core24", "bare", "ubuntu-desktop-bootstrap",
	"ubuntu-desktop-init", "subiquity", "casper", "grub-pc", "grub-efi-amd64-signed", "shim-signed",
	"linux-generic", "linux-generic-hwe-24.04", "linux-headers-generic", "ubuntu-desktop-minimal"}

// Protected reports whether a snap or package must stay.
func Protected(name string) bool { return in(name, installerCritical) }

// ZramSwappiness is used while a zram device is active. The kernel's vm documentation says
// in-memory swap such as zram is cheaper than file IO and values above 100 can be considered;
// 100 (equal cost) is the conservative end. The audio profile's 10 stays when zram is off.
const ZramSwappiness = 100

// Files returns the overlay files. The adaptive-effects script is always on.
func (o Options) Files(osID string, audioOn bool) overlay.Set {
	var s overlay.Set
	s.Add(overlay.File{Path: "/usr/libexec/" + osID + "/adaptive-effects", Mode: "0755", Feature: "LEG-ADAPTIVE", Source: "section 9",
		Content: AdaptiveScript(osID, MeasuredFloor.ReducedRAMMiB)})
	// A user unit before the graphical session (U5, D-035): it sets the keys before GNOME Shell
	// loads its extensions. As an autostart entry it ran after the Shell, and every
	// "gnome-extensions disable" made the Shell disable and re-enable the extensions after the
	// one disabled; Ubuntu's own extensions fail in that cycle (V7).
	s.Add(overlay.File{Path: "/usr/lib/systemd/user/" + osID + "-adaptive-effects.service", Feature: "LEG-ADAPTIVE", Source: "systemd.special(7) graphical-session-pre.target",
		Content: "[Unit]\nDescription=Adapt desktop effects to this computer (ISO Builder)\nBefore=graphical-session-pre.target\n\n" +
			"[Service]\nType=oneshot\nExecStart=/usr/libexec/" + osID + "/adaptive-effects\n\n[Install]\nWantedBy=graphical-session-pre.target\n"})
	if o.Zram {
		// Option names from zram-generator.conf.example (S57): host-memory-limit skips the device
		// on machines with more RAM; zram-size is the generator's documented default.
		s.Add(overlay.File{Path: "/etc/systemd/zram-generator.conf", Feature: "LEG-ZRAM", Source: "S57",
			Content: fmt.Sprintf("# ISO Builder legacy profile: zram swap only on machines with up to %d MiB RAM.\n[zram0]\nhost-memory-limit = %d\nzram-size = min(ram / 2, 4096)\ncompression-algorithm = zstd",
				o.ZramMemLimitMiB, o.ZramMemLimitMiB)})
		if audioOn {
			// Interplay (section 9): with zram active the audio profile's swappiness 10 is replaced.
			s.Add(overlay.File{Path: "/etc/systemd/system/" + osID + "-zram-swappiness.service", Feature: "LEG-ZRAM", Source: "S57, section 9 interplay",
				Content: fmt.Sprintf("[Unit]\nDescription=ISO Builder: swappiness for zram swap\nAfter=swap.target\nConditionPathExists=/sys/block/zram0\n\n"+
					"[Service]\nType=oneshot\nExecStart=/bin/sh -c 'grep -q zram0 /proc/swaps && sysctl -q vm.swappiness=%d || true'\n\n[Install]\nWantedBy=multi-user.target", ZramSwappiness)})
		}
	}
	return s
}

// Packages installed by the profile.
func (o Options) Packages() []string {
	if o.Zram {
		return []string{"systemd-zram-generator"}
	}
	return nil
}

// Units to enable.
func (o Options) Units(osID string, audioOn bool) []string {
	u := []string{"user:" + osID + "-adaptive-effects.service"} // "user:" units are enabled with systemctl --global
	if o.Zram && audioOn {
		u = append(u, osID+"-zram-swappiness.service")
	}
	return u
}

// AdaptiveScript runs once per user before the graphical session starts (a user unit): it detects software rendering or
// low RAM and switches that user to reduced effects. It changes nothing on capable machines.
// Keys from the installed schemas (24.04 root, 2026-12-13): org.gnome.desktop.interface
// enable-animations (b), org.gnome.shell.extensions.dash-to-dock animation-time (d).
func AdaptiveScript(osID string, ramMiB int) string {
	return `#!/bin/sh
# ISO Builder: adapt desktop effects to this computer, once per user.
set -u
stamp="${XDG_CONFIG_HOME:-$HOME/.config}/` + osID + `/adaptive-effects.done"
[ -e "$stamp" ] && exit 0
mkdir -p "$(dirname "$stamp")"
reason=""
mem_kib=$(awk '/^MemTotal:/ {print $2}' /proc/meminfo)
if [ "${mem_kib:-0}" -lt $((` + fmt.Sprint(ramMiB) + ` * 1024)) ]; then reason="RAM below ` + fmt.Sprint(ramMiB) + ` MiB"; fi
# No DRM render node means no GPU acceleration: the desktop runs on software rendering.
if ! ls /dev/dri/renderD* >/dev/null 2>&1; then reason="${reason:+$reason, }no GPU render node (software rendering)"; fi
if [ -n "$reason" ]; then
  gsettings set org.gnome.desktop.interface enable-animations false
  gsettings set org.gnome.shell.extensions.dash-to-dock animation-time 0.0 2>/dev/null || true
  # disabled-extensions wins over enabled-extensions; set before the Shell starts, so no
  # extension is disabled and re-enabled at runtime.
  cur=$(gsettings get org.gnome.shell disabled-extensions 2>/dev/null || echo "@as []")
  new=$(python3 -I -c 'import ast, sys
cur = sys.argv[1].replace("@as ", "")
have = ast.literal_eval(cur) if cur.strip() else []
for u in sys.argv[2:]:
    if u not in have:
        have.append(u)
print(str(have))' "$cur" blur-my-shell@aunetx compiz-alike-magic-lamp-effect@hermes83.github.com rounded-window-corners@fxgn liquid-glass@thinkingcoding1231.gmail.com)
  gsettings set org.gnome.shell disabled-extensions "$new"
  echo "reduced: $reason" > "$stamp"
else
  echo "full effects" > "$stamp"
fi
`
}
