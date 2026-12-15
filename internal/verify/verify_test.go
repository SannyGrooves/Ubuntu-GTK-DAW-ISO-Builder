package verify

import (
	"strings"
	"testing"
	"time"

	"isobuilder/internal/project"
	"isobuilder/internal/recipe"
)

func rec(t *testing.T) recipe.Recipe {
	p := project.New("T", "t-os", "24.04", time.Unix(0, 0))
	p.ISOLabel = "T"
	p.Source = project.Source{SHA256: strings.Repeat("a", 64), Release: "24.04", Suite: "noble", ShellMajor: "46", PreemptDynamic: true}
	res, err := recipe.Generate(p)
	if err != nil {
		t.Fatal(err)
	}
	return res.Recipe
}

const goodSerial = `noise
ISOBUILDER-CHECK|gdm|active
ISOBUILDER-CHECK|cmdline|BOOT_IMAGE=/casper/vmlinuz threadirqs preempt=full usbcore.autosuspend=-1 --- console=ttyS0
ISOBUILDER-CHECK|gsettings:org.gnome.desktop.interface:gtk-theme|'WhiteSur-Dark'
ISOBUILDER-CHECK|gsettings:org.gnome.desktop.interface:icon-theme|'t-os-icons27'
ISOBUILDER-CHECK|gsettings:org.gnome.desktop.interface:cursor-theme|'WhiteSur-cursors'
ISOBUILDER-CHECK|gsettings:org.gnome.shell.extensions.user-theme:name|'WhiteSur-Dark'
ISOBUILDER-CHECK|gsettings:org.gnome.shell.extensions.dash-to-dock:dock-position|'BOTTOM'
ISOBUILDER-CHECK|gsettings:org.gnome.shell:enabled-extensions|['ding@rastersoft.com', 'ubuntu-dock@ubuntu.com', 'user-theme@gnome-shell-extensions.gcampax.github.com', 'blur-my-shell@aunetx']
ISOBUILDER-CHECK|ext-shell:user-theme@gnome-shell-extensions.gcampax.github.com|46
ISOBUILDER-CHECK|ext-shell:blur-my-shell@aunetx|46,47,48
ISOBUILDER-CHECK|skel-gtk4|present
ISOBUILDER-CHECK|live-user-groups|ubuntu adm sudo audio
ISOBUILDER-CHECK|live-user-rtprio|95
ISOBUILDER-CHECK|live-user-memlock|unlimited
ISOBUILDER-CHECK|user-enabled-extensions|ding@rastersoft.com ubuntu-dock@ubuntu.com user-theme@gnome-shell-extensions.gcampax.github.com blur-my-shell@aunetx
ISOBUILDER-CHECK|swappiness|10
ISOBUILDER-CHECK|zram|0
ISOBUILDER-CHECK|governor|no cpufreq
ISOBUILDER-CHECK|pipewire-quantum|128
ISOBUILDER-CHECK|audio-group-unit|enabled
ISOBUILDER-CHECK|rtcqs|Root User [ OK ]
ISOBUILDER-CHECK|adaptive-effects|reduced: no GPU render node (software rendering)
ISOBUILDER-CHECK|shell-crashes|0
ISOBUILDER-CHECK|js-errors|0
ISOBUILDER-CHECK|wine|wine-9.21 (Staging)
ISOBUILDER-CHECK|yabridgectl|present
ISOBUILDER-CHECK|end|now
`

func TestEvaluateGood(t *testing.T) {
	r := rec(t)
	cs := Evaluate("bios", &BootResult{Result: "finished", Seconds: 500, Accel: "tcg", MemoryMiB: 6144}, ParseSerial(goodSerial), r)
	for _, c := range cs {
		if c.Status == Failed {
			t.Errorf("%s failed: %s", c.ID, c.Detail)
		}
	}
	var notRun []string
	for _, c := range cs {
		if c.Status == NotRun {
			notRun = append(notRun, c.ID)
		}
	}
	if !strings.Contains(strings.Join(notRun, " "), "governor") || !strings.Contains(strings.Join(notRun, " "), "latency") {
		t.Errorf("governor and latency must be not run in a VM: %v", notRun)
	}
}

func TestEvaluateDetectsProblems(t *testing.T) {
	r := rec(t)
	bad := strings.Replace(goodSerial, "'WhiteSur-Dark'\n", "'Yaru'\n", 1)
	bad = strings.Replace(bad, "ubuntu adm sudo audio", "ubuntu adm sudo", 1)
	bad = strings.Replace(bad, "shell-crashes|0", "shell-crashes|2", 1)
	cs := Evaluate("uefi", &BootResult{Result: "finished"}, ParseSerial(bad), r)
	failed := map[string]bool{}
	for _, c := range cs {
		if c.Status == Failed {
			failed[c.ID] = true
		}
	}
	for _, id := range []string{"uefi:gtk-theme", "uefi:audio-group", "uefi:no-shell-crash"} {
		if !failed[id] {
			t.Errorf("%s not failed", id)
		}
	}
	if cs := Evaluate("bios", nil, Serial{}, r); len(cs) != 1 || cs[0].Status != NotRun {
		t.Fatal("missing boot result must be not run")
	}
	if cs := Evaluate("bios", &BootResult{Result: "timeout", Seconds: 1500}, Serial{}, r); cs[0].Status != Failed {
		t.Fatal("timeout must fail")
	}
}

func TestParseStructure(t *testing.T) {
	cs := ParseStructure([]byte("iso-sha256|passed|ok\nboot-structure|failed|differs\nsize|info|6 GB\n"))
	if len(cs) != 3 || cs[1].Status != Failed || cs[2].Status != Info {
		t.Fatalf("%+v", cs)
	}
}

// TestEvaluateFloor: at the legacy floor zram must be active (swappiness 100) and effects reduced.
func TestEvaluateFloor(t *testing.T) {
	r := rec(t)
	floor := &BootResult{Result: "finished", Seconds: 900, Accel: "tcg", MemoryMiB: 4096}
	good := strings.Replace(strings.Replace(goodSerial, "zram|0", "zram|1", 1), "swappiness|10", "swappiness|100", 1)
	status := map[string]Status{}
	for _, c := range Evaluate("bios-floor", floor, ParseSerial(good), r) {
		status[c.ID] = c.Status
	}
	if status["bios-floor:zram"] != Passed || status["bios-floor:swappiness"] != Passed || status["bios-floor:adaptive-effects"] != Passed {
		t.Fatalf("%v", status)
	}
	// zram missing at the floor, or effects not reduced, must fail.
	bad := strings.Replace(goodSerial, "reduced: no GPU render node (software rendering)", "full effects", 1)
	status = map[string]Status{}
	for _, c := range Evaluate("bios-floor", floor, ParseSerial(bad), r) {
		status[c.ID] = c.Status
	}
	if status["bios-floor:zram"] != Failed || status["bios-floor:adaptive-effects"] != Failed {
		t.Fatalf("%v", status)
	}
}

// TestOneDock: exactly one dock, whether it is Ubuntu Dock or, with dock magnification, Dash2Dock Lite.
func TestOneDock(t *testing.T) {
	r := rec(t)
	for _, c := range []struct {
		docks string
		want  Status
	}{
		{"ubuntu-dock@ubuntu.com", Passed},
		{"dash2dock-lite@icedman.github.com", Passed},
		{"dash2dock-lite@icedman.github.com ubuntu-dock@ubuntu.com", Failed},
		{"", Failed},
	} {
		serial := strings.Replace(goodSerial, "|ding@rastersoft.com ubuntu-dock@ubuntu.com ", "|ding@rastersoft.com "+c.docks+" ", 1)
		for _, got := range Evaluate("bios", &BootResult{Result: "finished"}, ParseSerial(serial), r) {
			if got.ID == "bios:one-dock" && got.Status != c.want {
				t.Errorf("docks %q: %s, want %s", c.docks, got.Status, c.want)
			}
		}
	}
}
