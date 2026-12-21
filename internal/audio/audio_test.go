package audio

import (
	"fmt"
	"strings"
	"testing"
)

func TestKernelParams(t *testing.T) {
	o := Defaults()
	if o.MitigationsOff {
		t.Fatal("mitigations=off must be off by default (rule 11)")
	}
	if got := fmt.Sprint(o.KernelParams(true)); got != "[threadirqs preempt=full usbcore.autosuspend=-1]" {
		t.Fatalf("dynamic: %s", got)
	}
	if strings.Contains(fmt.Sprint(o.KernelParams(false)), "preempt=full") {
		t.Fatal("preempt=full offered without PREEMPT_DYNAMIC")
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
	for _, want := range []string{"/etc/default/grub.d/95-studio-audio.cfg", "/etc/pipewire/pipewire.conf.d/95-studio-lowlatency.conf", "/usr/share/applications/studio-cyclictest.desktop"} {
		if !strings.Contains(strings.Join(paths, " "), want) {
			t.Fatalf("missing %s in %v", want, paths)
		}
	}
}
