package audio

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestKernelParams(t *testing.T) {
	o := Defaults()
	if o.MitigationsOff {
		t.Fatal("mitigations=off must be off by default (rule 11)")
	}
	if got := fmt.Sprint(o.KernelParams(true)); got != "[threadirqs preempt=full rcu_nocbs=all usbcore.autosuspend=-1]" {
		t.Fatalf("dynamic: %s", got)
	}
	if got := fmt.Sprint(o.KernelParams(false)); strings.Contains(got, "preempt=full") || strings.Contains(got, "rcu_nocbs") {
		t.Fatalf("preempt=full or rcu_nocbs offered without PREEMPT_DYNAMIC: %s", got)
	}
	o.MitigationsOff = true
	if !strings.Contains(fmt.Sprint(o.KernelParams(true)), "mitigations=off") {
		t.Fatal("opt-in mitigations=off missing")
	}
	o.MitigationsOff = false
	if o.CStateLimit {
		t.Fatal("the C-state limit must be off by default (power and heat)")
	}
	o.CStateLimit = true
	if got := fmt.Sprint(o.KernelParams(true)); !strings.HasSuffix(got, "processor.max_cstate=1 intel_idle.max_cstate=1]") {
		t.Fatalf("cstate: %s", got)
	}
	if o.SMTOff {
		t.Fatal("nosmt must be off by default")
	}
	o.CStateLimit, o.SMTOff = false, true
	if !strings.HasSuffix(fmt.Sprint(o.KernelParams(true)), " nosmt]") {
		t.Fatalf("nosmt: %v", o.KernelParams(true))
	}
	o.Enabled = false
	if len(o.KernelParams(true)) != 0 || len(o.Packages()) != 0 || len(o.Files("x", true, 10)) != 0 {
		t.Fatal("disabled profile still adds things")
	}
}

func TestValidateAndFiles(t *testing.T) {
	o := Defaults()
	o.Quantum = 100
	if o.Validate() == nil {
		t.Fatal("quantum 100 accepted")
	}
	o = Defaults()
	fs := o.Files("studio", true, 10)
	if err := fs.Validate(); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range fs {
		paths = append(paths, f.Path)
		if f.Path == "/etc/security/limits.d/95-studio-audio.conf" && (!strings.Contains(f.Content, "@audio - rtprio 95") || !strings.Contains(f.Content, "@audio - nice -19")) {
			t.Fatalf("limits: %q", f.Content)
		}
		if strings.HasSuffix(f.Path, "-rtcqs.desktop") && (strings.Contains(f.Content, "rtcqs_gui") || !strings.Contains(f.Content, "Terminal=true")) {
			t.Fatalf("rtcqs launcher must run the CLI in a terminal: %q", f.Content)
		}
	}
	if !strings.Contains(strings.Join(o.Packages(), " "), "rt-tests") {
		t.Fatalf("rt-tests (cyclictest) missing: %v", o.Packages())
	}
	for _, f := range fs {
		if strings.HasSuffix(f.Path, "-cpu-dma-latency.rules") && !strings.Contains(f.Content, `GROUP="audio", MODE="0660"`) {
			t.Fatalf("dma latency rule: %q", f.Content)
		}
		if f.Path == "/etc/modprobe.d/95-studio-audio.conf" && !strings.Contains(f.Content, "options snd_hda_intel power_save=0 power_save_controller=N") {
			t.Fatalf("hda: %q", f.Content)
		}
	}
	for _, want := range []string{"/etc/udev/rules.d/99-studio-cpu-dma-latency.rules", "/etc/modprobe.d/95-studio-audio.conf", "/etc/default/grub.d/95-studio-audio.cfg", "/etc/pipewire/pipewire.conf.d/95-studio-lowlatency.conf", "/usr/share/applications/studio-cyclictest.desktop"} {
		if !strings.Contains(strings.Join(paths, " "), want) {
			t.Fatalf("missing %s in %v", want, paths)
		}
	}
}

// The tools and settings from Nix-DAW-OS (D-046).
func TestTuning(t *testing.T) {
	o := Defaults()
	if got := fmt.Sprint(o.Tools()); got != "[daw-mode latency-check latency-report latency-tray]" {
		t.Fatalf("tools: %s", got)
	}
	if !slices.Contains(o.Units("studio"), "daw-mode.service") {
		t.Fatalf("units: %v", o.Units("studio"))
	}
	o.DAWModePrograms, o.DAWModeAlways = []string{"bitwig-studio"}, true
	o.RateSwitch, o.PowerParams, o.Tickless, o.IdlePoll = true, true, true, true
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range o.Files("studio", true, 10) {
		files[f.Path] = f.Content
	}
	for path, want := range map[string]string{
		"/etc/daw-mode.json": `"bitwig-studio"`,
		"/etc/pipewire/pipewire.conf.d/95-studio-lowlatency.conf": "default.clock.allowed-rates = [ 48000 44100 88200 96000 176400 192000 ]",
		"/etc/sysctl.d/95-studio-audio.conf":                      "vm.compaction_proactiveness = 0",
		"/etc/modprobe.d/95-studio-audio.conf":                    "options snd_ac97_codec power_save=0",
		"/etc/default/grub.d/95-studio-audio.cfg":                 "nohz_full=all idle=poll pcie_aspm.policy=performance",
		"/etc/systemd/system/daw-mode.service":                    "CapabilityBoundingSet=CAP_SYS_NICE",
		"/usr/share/applications/latency-checker.desktop":         "Exec=/usr/bin/latency-report",
		"/etc/xdg/autostart/studio-latency-tray.desktop":          "Exec=/usr/bin/latency-tray",
	} {
		if !strings.Contains(files[path], want) {
			t.Errorf("%s: %q not in %q", path, want, files[path])
		}
	}
	for _, bad := range []string{"", "a b", "../x", "x;y", strings.Repeat("a", 65)} {
		o.DAWModePrograms = []string{bad}
		if o.Validate() == nil {
			t.Errorf("program %q accepted", bad)
		}
	}
	// The options of a project saved before these existed: nothing is added.
	old := Options{Enabled: true, Quantum: 128, Rate: 48000}
	if len(old.Tools()) != 0 {
		t.Fatalf("old project got tools: %v", old.Tools())
	}
	old.LatencyTray = true
	if old.Validate() == nil {
		t.Fatal("status icon accepted with nothing to show")
	}
}
