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
ISOBUILDER-CHECK|begin|2026-12-21T12:00:00Z
ISOBUILDER-CHECK|ready|yes
ISOBUILDER-CHECK|ready-at|2026-12-21T12:01:10Z
ISOBUILDER-CHECK|gdm|active
ISOBUILDER-CHECK|cmdline|BOOT_IMAGE=/casper/vmlinuz threadirqs preempt=full rcu_nocbs=all usbcore.autosuspend=-1 panic=30 --- console=ttyS0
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
ISOBUILDER-CHECK|wine-sample|7-Zip (r) 26.00 (x86) : Copyright (c) 1999-2026 Igor Pavlov : 2026-02-12 exit=0
ISOBUILDER-CHECK|yabridgectl-status|yabridge path: <auto>  libyabridge-vst2.so: /usr/lib/libyabridge-vst2.so (64-bit) exit=0
ISOBUILDER-CHECK|login-wine-prefix|absent
ISOBUILDER-CHECK|ext-state:ubuntu-dock@ubuntu.com|ACTIVE
ISOBUILDER-CHECK|ext-state:user-theme@gnome-shell-extensions.gcampax.github.com|ACTIVE
ISOBUILDER-CHECK|exe-default-app|wine-run.desktop
ISOBUILDER-CHECK|binfmt-windows-exe|enabled
ISOBUILDER-CHECK|exe-binfmt|7-Zip (r) 26.00 (x86) : Igor Pavlov exit=0
ISOBUILDER-CHECK|msix-install|install-exit=0 7-Zip (r) 26.00 (x86) : Igor Pavlov exit=0
ISOBUILDER-CHECK|win32-kernel-ntsync|ready (this Wine build does not use it)
ISOBUILDER-CHECK|win32-object-manager|/opt/wine-staging/bin/wineserver
ISOBUILDER-CHECK|win32-native-api|ntdll.so=present win32u.so=present
ISOBUILDER-CHECK|win32-win32-dlls|ntdll=2400 kernel32=1600 kernelbase=1900 user32=1000 gdi32=600 win32u=900 advapi32=800
ISOBUILDER-CHECK|win32-sdk-functions|231 of 234
ISOBUILDER-CHECK|win32-exit|0
ISOBUILDER-CHECK|win32-test|windows-program: ran, Microsoft Windows 10.0.19043 system32: found registry: read files: saved kernel-sync: no exit=0
ISOBUILDER-CHECK|win32-ntsync-used|no
ISOBUILDER-CHECK|wineasio| CLSID REG_SZ {48D0C522-BFCC-45CC-8B84-17F25F33E6E8} exit=0
ISOBUILDER-CHECK|windows-plugins|exit=0
ISOBUILDER-CHECK|daw-mode-unit|active
ISOBUILDER-CHECK|daw-mode-on|{ "active": true, "mode": "on", "daws": [] }
ISOBUILDER-CHECK|daw-mode-auto|{ "active": false, "mode": "auto", "daws": [] }
ISOBUILDER-CHECK|latency-check|{ "seconds": 3 } exit=0
ISOBUILDER-CHECK|pretty-name|T 1970.01.01
ISOBUILDER-CHECK|os-id|ubuntu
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

// TestWineChecks (U4): the sample .exe and yabridgectl status rest on what the booted image did.
func TestWineChecks(t *testing.T) {
	r := rec(t)
	if !r.Wine.Options.Enabled || !r.Wine.Options.Yabridge {
		t.Fatal("the test recipe must have Wine and yabridge on")
	}
	status := func(serial string) map[string]Status {
		m := map[string]Status{}
		for _, c := range Evaluate("bios", &BootResult{Result: "finished"}, ParseSerial(serial), r) {
			m[c.ID] = c.Status
		}
		return m
	}
	if s := status(goodSerial); s["bios:sample-exe"] != Passed || s["bios:yabridgectl-status"] != Passed {
		t.Fatalf("%v", s)
	}
	bad := strings.Replace(goodSerial, "2026-02-12 exit=0", "exit=124", 1)
	bad = strings.Replace(bad, "(64-bit) exit=0", "exit=1", 1)
	if s := status(bad); s["bios:sample-exe"] != Failed || s["bios:yabridgectl-status"] != Failed {
		t.Fatalf("%v", s)
	}
	gone := strings.Replace(goodSerial, "ISOBUILDER-CHECK|wine-sample|", "x|", 1)
	if s := status(gone); s["bios:sample-exe"] != NotRun {
		t.Fatalf("a missing sample run must be not run: %v", s)
	}
	r.Wine.Options.ILok = true
	if s := status(goodSerial); s["bios:ilok-wine"] != Failed || s["bios:ilok"] != NotRun {
		t.Fatalf("iLok without /opt/wine-9.4 must fail, and the licence manager stays not run: %v", s)
	}
}

// TestPolicy (U5): hardware-only and manual checks may stay not run; a required one may not.
func TestPolicy(t *testing.T) {
	for id, want := range map[string]Policy{
		"bios:governor": HardwareOnly, "uefi-floor:pipewire-quantum": HardwareOnly, "bios:latency": HardwareOnly,
		"install": Manual, "uefi:ilok": Manual, "bios:ilok-yabridge-loader": Required, "bios:boot": Required, "bios:ready": Required, "iso-structure": Required, "bios:wine-version": Required,
	} {
		if got := PolicyOf(id); got != want {
			t.Errorf("%s: %s, want %s", id, got, want)
		}
	}
	var r Report
	r.Add(Check{ID: "bios:governor", Status: NotRun})
	r.Add(Check{ID: "install", Status: NotRun})
	r.Add(Check{ID: "bios:gtk-theme", Status: Passed})
	if r.Incomplete() != 0 || r.Checks[0].Policy != HardwareOnly {
		t.Fatalf("only hardware-only and manual checks not run must be complete: %+v", r)
	}
	r.Add(Check{ID: "uefi:ready", Status: NotReady})
	if r.Incomplete() != 1 {
		t.Fatal("a required check that is not ready leaves the verification incomplete")
	}
	r.Add(Check{ID: "uefi:boot", Status: NotRun})
	if r.Incomplete() != 2 {
		t.Fatal("a required check that did not run leaves the verification incomplete")
	}
}

// TestNotReady (U5): a readiness gate that timed out gives "not ready", never "failed", for the
// checks that need the session; checks that do not need it are still judged.
func TestNotReady(t *testing.T) {
	r := rec(t)
	slow := strings.Replace(goodSerial, "ready|yes", "ready|not ready: org.gnome.Shell did not appear on the session bus", 1)
	slow = strings.Replace(slow, "2026-02-12 exit=0", "exit=124", 1)
	slow = strings.Replace(slow, "'WhiteSur-Dark'\n", "'Yaru'\n", 1)
	status := map[string]Status{}
	for _, c := range Evaluate("bios", &BootResult{Result: "finished"}, ParseSerial(slow), r) {
		status[c.ID] = c.Status
	}
	if status["bios:ready"] != NotReady || status["bios:sample-exe"] != NotReady {
		t.Fatalf("%v", status)
	}
	if status["bios:gtk-theme"] != Failed {
		t.Fatalf("a check that does not need the session is still judged: %v", status)
	}
	good := map[string]Status{}
	for _, c := range Evaluate("bios", &BootResult{Result: "finished"}, ParseSerial(goodSerial), r) {
		good[c.ID] = c.Status
	}
	if good["bios:ready"] != Passed {
		t.Fatalf("%v", good)
	}
	none := strings.Replace(goodSerial, "ISOBUILDER-CHECK|ready|yes\n", "", 1)
	for _, c := range Evaluate("bios", &BootResult{Result: "finished"}, ParseSerial(none), r) {
		if c.ID == "bios:ready" && c.Status != NotRun {
			t.Fatalf("no gate result must be not run: %v", c)
		}
	}
}

// TestILokYabridgeChecks: the session's WINELOADER is the selector, and it runs Wine 9.4 only in
// the iLok prefix.
func TestILokYabridgeChecks(t *testing.T) {
	r := rec(t)
	r.Wine.Options.ILok = true
	good := strings.Replace(goodSerial, "(64-bit) exit=0", "(64-bit) /home/ubuntu/.wine-ilok/drive_c/Program Files/Common Files/VST3 exit=0", 1) + "ISOBUILDER-CHECK|wine-ilok|wine-9.4\nISOBUILDER-CHECK|wineloader-session|/usr/libexec/studio-desk/wine-select\n" +
		"ISOBUILDER-CHECK|wine-select-ilok|wine-9.4\nISOBUILDER-CHECK|wine-select-default|wine-9.21 (Staging)\n"
	status := func(serial string) map[string]Status {
		m := map[string]Status{}
		for _, c := range Evaluate("bios", &BootResult{Result: "finished"}, ParseSerial(serial), r) {
			m[c.ID] = c.Status
		}
		return m
	}
	if s := status(good); s["bios:ilok-wine"] != Passed || s["bios:ilok-yabridge-loader"] != Passed || s["bios:ilok-yabridge-wine"] != Passed || s["bios:ilok-yabridge-folders"] != Passed || s["bios:ilok"] != NotRun {
		t.Fatalf("%v", s)
	}
	bad := strings.Replace(good, "wine-select-ilok|wine-9.4", "wine-select-ilok|wine-9.21 (Staging)", 1)
	bad = strings.Replace(bad, "wineloader-session|/usr/libexec/studio-desk/wine-select", "wineloader-session|", 1)
	if s := status(bad); s["bios:ilok-yabridge-loader"] != Failed || s["bios:ilok-yabridge-wine"] != Failed {
		t.Fatalf("%v", s)
	}
}

// TestWindowsAppsChecks (D-032 booted): default handler, binfmt_misc and msix-install.
func TestWindowsAppsChecks(t *testing.T) {
	r := rec(t)
	if !r.Wine.Options.WindowsApps {
		t.Skip("the test recipe has Windows apps off")
	}
	status := func(serial string) map[string]Status {
		m := map[string]Status{}
		for _, c := range Evaluate("bios", &BootResult{Result: "finished"}, ParseSerial(serial), r) {
			m[c.ID] = c.Status
		}
		return m
	}
	if s := status(goodSerial); s["bios:exe-default-app"] != Passed || s["bios:binfmt-windows-exe"] != Passed || s["bios:exe-binfmt"] != Passed || s["bios:msix-install"] != Passed {
		t.Fatalf("%v", s)
	}
	bad := strings.Replace(goodSerial, "exe-default-app|wine-run.desktop", "exe-default-app|org.gnome.FileRoller.desktop", 1)
	bad = strings.Replace(bad, "msix-install|install-exit=0", "msix-install|install-exit=1", 1)
	if s := status(bad); s["bios:exe-default-app"] != Failed || s["bios:msix-install"] != Failed {
		t.Fatalf("%v", s)
	}
}

// TestRtcqsSwappinessNote: with zram, rtcqs's swappiness warning is explained, not hidden.
func TestRtcqsSwappinessNote(t *testing.T) {
	r := rec(t)
	serial := strings.Replace(strings.Replace(goodSerial, "zram|0", "zram|1", 1), "rtcqs|Root User [ OK ]",
		"rtcqs|Swappiness ========== [ \x1b[31mWARNING\x1b[00m ] vm.swappiness is set to 100 which is too high.", 1)
	for _, c := range Evaluate("bios-floor", &BootResult{Result: "finished", MemoryMiB: 4096}, ParseSerial(serial), r) {
		if c.ID == "bios-floor:rtcqs" {
			if c.Status != Passed || !strings.Contains(c.Detail, "expected with zram") || strings.Contains(c.Detail, "\x1b") {
				t.Fatalf("%+v", c)
			}
			return
		}
	}
	t.Fatal("no rtcqs check")
}

// TestExtensionStates (V7): an extension in ERROR fails the check.
func TestExtensionStates(t *testing.T) {
	r := rec(t)
	for serial, want := range map[string]Status{
		goodSerial: Passed,
		strings.Replace(goodSerial, "ubuntu-dock@ubuntu.com|ACTIVE", "ubuntu-dock@ubuntu.com|ERROR", 1): Failed,
	} {
		for _, c := range Evaluate("bios", &BootResult{Result: "finished"}, ParseSerial(serial), r) {
			if c.ID == "bios:extensions-active" && c.Status != want {
				t.Errorf("%s: %s (%s)", want, c.Status, c.Detail)
			}
		}
	}
}

// TestExtensionsLoaded: an enabled extension that is not loaded passes only when the live user
// disabled it on purpose (ding in Ubuntu's installer session, V7).
func TestExtensionsLoaded(t *testing.T) {
	r := rec(t)
	base := goodSerial + "ISOBUILDER-CHECK|ext-not-loaded:ding@rastersoft.com|No INITIALIZED\n"
	for serial, want := range map[string]Status{
		base + "ISOBUILDER-CHECK|user-disabled-extensions|['ding@rastersoft.com']\n": Passed,
		base + "ISOBUILDER-CHECK|user-disabled-extensions|@as []\n":                  Failed,
	} {
		found := false
		for _, c := range Evaluate("bios", &BootResult{Result: "finished"}, ParseSerial(serial), r) {
			if c.ID == "bios:extensions-loaded" {
				found = true
				if c.Status != want {
					t.Errorf("want %s, got %s (%s)", want, c.Status, c.Detail)
				}
			}
		}
		if !found {
			t.Errorf("no extensions-loaded check")
		}
	}
}

// TestEmptyExtensionList: an empty answer from the Shell is not run, never a failed dock check.
func TestEmptyExtensionList(t *testing.T) {
	r := rec(t)
	serial := strings.Replace(goodSerial, "|user-enabled-extensions|ding@rastersoft.com ubuntu-dock@ubuntu.com user-theme@gnome-shell-extensions.gcampax.github.com blur-my-shell@aunetx", "|user-enabled-extensions|", 1)
	for _, c := range Evaluate("bios", &BootResult{Result: "finished"}, ParseSerial(serial), r) {
		if c.ID == "bios:one-dock" && c.Status != NotRun {
			t.Errorf("one-dock: %s (%s)", c.Status, c.Detail)
		}
	}
}

// TestNoWineAtLogin: a default Wine prefix created at login fails (D-037).
func TestNoWineAtLogin(t *testing.T) {
	r := rec(t)
	for serial, want := range map[string]Status{
		goodSerial: Passed,
		strings.Replace(goodSerial, "|login-wine-prefix|absent", "|login-wine-prefix|created", 1): Failed,
	} {
		found := false
		for _, c := range Evaluate("bios", &BootResult{Result: "finished"}, ParseSerial(serial), r) {
			if c.ID == "bios:no-wine-at-login" {
				found = true
				if c.Status != want {
					t.Errorf("want %s, got %s (%s)", want, c.Status, c.Detail)
				}
			}
		}
		if !found {
			t.Error("no no-wine-at-login check")
		}
	}
}

// TestWin32Checks (D-043): the DLLs and the driver are always judged, the use of the driver only
// where this Wine and this kernel can.
func TestWin32Checks(t *testing.T) {
	r := rec(t)
	if !r.Wine.Options.Win32Subsystem {
		t.Fatal("the test recipe must have the Win32 subsystem on")
	}
	for _, c := range []struct {
		name, release, wine, old, new string
		dlls, driver, program, used   Status // "" = no such check
	}{
		{"Wine 9.21", "24.04", "9.21", "", "", Passed, Passed, Passed, ""},
		{"24.04, Wine 11", "24.04", "11.0.0.0", "", "", Passed, Passed, Passed, ""},
		{"Wine 11, not used", "26.04", "11.0.0.0", "", "", Passed, Passed, Passed, Failed},
		{"Wine 11, used", "26.04", "11.0.0.0", "win32-ntsync-used|no", "win32-ntsync-used|yes", Passed, Passed, Passed, Passed},
		{"not loaded", "24.04", "9.21", "win32-kernel-ntsync|ready", "win32-kernel-ntsync|driver not loaded", Passed, Failed, Passed, ""},
		{"no driver in the kernel", "26.04", "11.0.0.0", "win32-kernel-ntsync|ready", "win32-kernel-ntsync|not in this kernel", Passed, Passed, Passed, ""},
		{"broken DLL", "24.04", "9.21", "win32-exit|0", "win32-exit|1", Failed, Passed, Passed, ""},
		{"program failed", "24.04", "9.21", "kernel-sync: no exit=0", "kernel-sync: no exit=1", Passed, Passed, Failed, ""},
		{"program not run", "24.04", "9.21", "win32-test|", "x|", Passed, Passed, NotRun, ""},
		{"tool did not run", "26.04", "11.0.0.0", "win32-kernel-ntsync|", "x|", NotRun, "", "", ""},
	} {
		r.Source.Release, r.Wine.Options.Version = c.release, c.wine
		m := map[string]Status{}
		for _, k := range Evaluate("bios", &BootResult{Result: "finished"}, ParseSerial(strings.Replace(goodSerial, c.old, c.new, 1)), r) {
			m[k.ID] = k.Status
		}
		if m["bios:win32-dlls"] != c.dlls || m["bios:win32-ntsync-driver"] != c.driver || m["bios:win32-program"] != c.program || m["bios:win32-ntsync-used"] != c.used {
			t.Errorf("%s: dlls=%q driver=%q program=%q used=%q", c.name, m["bios:win32-dlls"], m["bios:win32-ntsync-driver"], m["bios:win32-program"], m["bios:win32-ntsync-used"])
		}
	}
}

func TestEvaluateNewFeatures(t *testing.T) {
	r := rec(t)
	r.System.Options.Language, r.System.Options.Timezone, r.System.Options.Keyboard = "de_DE.UTF-8", "Europe/Berlin", "de"
	good := strings.Replace(goodSerial, "ISOBUILDER-CHECK|end|", "ISOBUILDER-CHECK|session-lang|de_DE.UTF-8\nISOBUILDER-CHECK|timezone|Europe/Berlin\nISOBUILDER-CHECK|keyboard|de:\nISOBUILDER-CHECK|end|", 1)
	ids := []string{"system:name", "system:language", "system:timezone", "system:keyboard", "system:cmdline:panic=30",
		"audio:daw-mode-unit", "audio:daw-mode-switch", "audio:latency-check", "wine:wineasio", "wine:windows-plugins"}
	status := func(serial string) map[string]Status {
		m := map[string]Status{}
		for _, c := range Evaluate("bios", &BootResult{Result: "finished"}, ParseSerial(serial), r) {
			m[c.Group+":"+strings.TrimPrefix(c.ID, "bios:")] = c.Status
		}
		return m
	}
	for m, i := status(good), 0; i < len(ids); i++ {
		if m[ids[i]] != Passed {
			t.Errorf("%s = %q, want passed", ids[i], m[ids[i]])
		}
	}
	bad := strings.NewReplacer("|pretty-name|T 1970", "|pretty-name|Ubuntu 24", "session-lang|de_DE", "session-lang|en_US", "Europe/Berlin", "Etc/UTC", "keyboard|de:", "keyboard|us:",
		"panic=30 ", "", "daw-mode-unit|active", "daw-mode-unit|failed", `"active": true`, `"active": false`, `"seconds": 3 } exit=0`, `boom exit=1`,
		"48D0C522", "00000000", "windows-plugins|exit=0", "windows-plugins|exit=1").Replace(good)
	for m, i := status(bad), 0; i < len(ids); i++ {
		if m[ids[i]] != Failed {
			t.Errorf("%s = %q, want failed", ids[i], m[ids[i]])
		}
	}
}
