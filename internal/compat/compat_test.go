package compat

import (
	"strings"
	"testing"
	"time"

	"isobuilder/internal/project"
	"isobuilder/internal/recipe"
	"isobuilder/internal/windows"
	"isobuilder/internal/wine"
)

type idx map[string]PackageInfo

func (i idx) Lookup(n string) (PackageInfo, bool) { p, ok := i[n]; return p, ok }

func proj() project.Project {
	p := project.New("T", "t-os", "24.04", time.Unix(0, 0))
	p.ISOLabel = "T"
	p.Source = project.Source{SHA256: strings.Repeat("a", 64), Release: "24.04", Suite: "noble", ShellMajor: "46", PreemptDynamic: true}
	return p
}

func ids(fs []Finding) string {
	var s []string
	for _, f := range fs {
		s = append(s, string(f.Severity)+":"+f.ID)
		if len(f.Fixes) == 0 {
			panic("finding without fix: " + f.ID)
		}
	}
	return strings.Join(s, " ")
}

func run(p project.Project, i Index) string {
	res, _ := recipe.Generate(p)
	return ids(Static(p, res, Options{Index: i}))
}

func installers() []windows.Item {
	return []windows.Item{{Name: "Synth", File: "synth.exe", Source: "/x/synth.exe", SHA256: strings.Repeat("a", 64), Size: 2_000_000_000, Kind: "other", FirstStart: true}}
}

func TestWindowsFilesCountInTheEstimate(t *testing.T) {
	p := proj()
	before := Estimate(p, nil)
	p.Windows.Installers = installers()
	if after := Estimate(p, nil); after == before {
		t.Errorf("2 GB of installers do not change %q", before)
	}
}

func TestScenarios(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*project.Project)
		idx  Index
		want string
	}{
		{"defaults are clean", nil, idx{}, ""},
		{"missing package", func(p *project.Project) { p.UbuntuApps = []project.UbuntuApp{{Name: "nope"}} }, idx{}, "error:CMP-PKG-MISSING"},
		{"multiverse flagged", func(p *project.Project) { p.UbuntuApps = []project.UbuntuApp{{Name: "x"}} }, idx{"x": {Component: "multiverse"}}, "warning:CMP-PKG-REDIST"},
		{"dkms", func(p *project.Project) { p.UbuntuApps = []project.UbuntuApp{{Name: "v4l2loopback-dkms"}} }, idx{"v4l2loopback-dkms": {Component: "universe"}}, "warning:CMP-DKMS"},
		{"suite mismatch", func(p *project.Project) {
			p.CustomSources = []project.AptSource{{URI: "http://x/", Suite: "jammy", KeyFingerprint: "F"}}
		}, idx{}, "warning:CMP-SUITE-MISMATCH"},
		{"installer removal", func(p *project.Project) { p.RemovePackages = []string{"casper"} }, idx{}, "error:CMP-INSTALLER-REMOVE"},
		{"seed snap", func(p *project.Project) { p.RemoveSnaps = []string{"snapd"} }, idx{}, "error:CMP-SNAP-SEED"},
		{"blur unsupported shell", func(p *project.Project) { p.Source.ShellMajor = "45" }, idx{}, "error:CMP-THM-BLUR-SHELL"},
		{"wine 5.8", func(p *project.Project) { p.Wine.Version = "5.8"; p.Wine.Yabridge = false }, idx{}, "error:CMP-WINE"},
		{"eggs", func(p *project.Project) { p.PenguinsEggs = true }, idx{}, "error:CMP-EGGS"},
		{"interplay quantum", func(p *project.Project) { p.Legacy.Lean = true }, idx{}, "warning:CMP-INTERPLAY-QUANTUM"},
		{"mitigations", func(p *project.Project) { p.Audio.MitigationsOff = true }, idx{}, "warning:CMP-MITIGATIONS"},
		{"no preempt dynamic", func(p *project.Project) { p.Source.PreemptDynamic = false }, idx{}, "warning:CMP-PREEMPT"},
		{"idle poll", func(p *project.Project) { p.Audio.IdlePoll = true }, idx{}, "warning:CMP-IDLEPOLL"},
		{"tickless", func(p *project.Project) { p.Audio.Tickless = true }, idx{}, "info:CMP-TICKLESS"},
		{"small quantum", func(p *project.Project) { p.Audio.Quantum = 32 }, idx{}, "info:CMP-SMALL-QUANTUM"},
		{"icon pack without zip", func(p *project.Project) { p.Theme.IconPack = "custom" }, idx{}, "error:CMP-ICON-ZIP"},
		{"unknown language", func(p *project.Project) { p.System.Language = "xx" }, idx{}, "error:CMP-SYSTEM-OPTION"},
		{"windows files without wine", func(p *project.Project) { p.Wine.Enabled = false; p.Windows.Installers = installers() }, idx{}, "error:CMP-WINDOWS-NOWINE"},
		{"installer that asks", func(p *project.Project) { p.Windows.Installers = installers() }, idx{}, "warning:CMP-WINDOWS-QUESTIONS"},
		{"windows files shared", func(p *project.Project) { p.Windows.Programs = installers() }, idx{}, "warning:CMP-WINDOWS-REDIST"},
		{"windows parts", func(p *project.Project) { p.Windows.Parts = []string{"vcrun2022"} }, idx{}, "info:CMP-WINDOWS-PARTS"},
	}
	for _, c := range cases {
		p := proj()
		if c.mut != nil {
			c.mut(&p)
		}
		got := run(p, c.idx)
		if c.want == "" {
			if strings.Contains(got, "error:") || strings.Contains(got, "warning:") {
				t.Errorf("%s: %s", c.name, got)
			}
			continue
		}
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: %s lacks %s", c.name, got, c.want)
		}
	}
}

func TestOneClickFixesClearErrors(t *testing.T) {
	p := proj()
	p.PenguinsEggs, p.Audio.MitigationsOff, p.Legacy.Lean = true, true, true
	p.Wine.Version = "5.8"
	p.RemovePackages = []string{"casper"}
	p.Theme.IconPack, p.Audio.IdlePoll, p.Windows.Installers = "custom", true, installers()
	res, _ := recipe.Generate(p)
	for _, f := range Static(p, res) {
		if f.FixAction != "" {
			if err := Apply(&p, f.FixAction); err != nil {
				t.Fatal(err)
			}
		}
	}
	res, _ = recipe.Generate(p)
	if fs := Static(p, res); HasErrors(fs) {
		t.Fatalf("errors remain after one-click fixes: %s", ids(fs))
	}
}

func TestAptSimulation(t *testing.T) {
	out := `Reading package lists...
The following packages have unmet dependencies:
 foo : Depends: libbar (>= 2) but 1 is to be installed
       Conflicts: baz
E: Unable to correct problems, you have held broken packages.`
	fs := ParseAptSimulation(out, false)
	if !HasErrors(fs) || !strings.Contains(fs[0].Message, "libbar") || !strings.Contains(fs[0].Message, "Conflicts: baz") {
		t.Fatalf("%+v", fs)
	}
	fs = ParseAptSimulation("Inst foo (1 noble)\nRemv casper [1]\n", true)
	if !HasErrors(fs) {
		t.Fatal("removing casper must be an error")
	}
	if f := VirtualPackage("x-terminal-emulator", []string{"xterm", "gnome-terminal"}); f.Severity != Warning {
		t.Fatal(f)
	}
}

// The experimental and end-of-life findings (D-027).
func TestReleaseFindings(t *testing.T) {
	saved := Now
	defer func() { Now = saved }()
	Now = func() time.Time { return time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC) }
	cases := []struct {
		rel, suite, shell string
		experimental, eol bool
	}{
		{"24.04", "noble", "46", false, false},
		{"24.10", "oracular", "47", true, true},
		{"25.04", "plucky", "48", true, true},
		{"25.10", "questing", "49", true, true},
		{"26.04", "resolute", "50", false, false},
		{"26.10", "stonking", "51", true, false},
	}
	for _, c := range cases {
		p := proj()
		p.Source.Release, p.Source.Suite, p.Source.ShellMajor = c.rel, c.suite, c.shell
		got := run(p, idx{})
		if strings.Contains(got, "CMP-RELEASE-EXPERIMENTAL") != c.experimental {
			t.Errorf("%s: %s (experimental want %v)", c.rel, got, c.experimental)
		}
		if strings.Contains(got, "CMP-RELEASE-EOL") != c.eol {
			t.Errorf("%s: %s (EOL want %v)", c.rel, got, c.eol)
		}
		if strings.Contains(got, "CMP-OFFLINE-KERNEL") != (c.rel >= "26.04") {
			t.Errorf("%s: offline-kernel note: %s", c.rel, got)
		}
	}
}

// winehq-stable Conflicts: wine, so the pair can never be installed; say so before the build.
func TestUbuntuWineNextToWineHQ(t *testing.T) {
	p := proj()
	p.UbuntuApps = []project.UbuntuApp{{Name: "wine"}, {Name: "winetricks"}}
	p.Wine = wine.Defaults("24.04")
	var got []Finding
	for _, f := range Static(p, recipe.Result{}) {
		if f.ID == "CMP-WINE-UBUNTU" {
			got = append(got, f)
		}
	}
	if len(got) != 1 || got[0].Severity != Error || got[0].FixAction != "remove-app:wine" {
		t.Fatalf("findings: %+v", got)
	}
	if err := Apply(&p, got[0].FixAction); err != nil || len(p.UbuntuApps) != 1 || p.UbuntuApps[0].Name != "winetricks" {
		t.Fatalf("after the fix: %v %+v", err, p.UbuntuApps)
	}
	p.UbuntuApps = append(p.UbuntuApps, project.UbuntuApp{Name: "wine"})
	p.Wine.Enabled = false
	for _, f := range Static(p, recipe.Result{}) {
		if f.ID == "CMP-WINE-UBUNTU" {
			t.Fatal("reported with the Wine feature off")
		}
	}
}

func TestILokOnlyUpTo2504(t *testing.T) {
	for release, blocked := range map[string]bool{"24.04": false, "24.10": false, "25.04": false, "25.10": true, "26.04": true, "26.10": true} {
		p := proj()
		p.Source.Release = release
		p.Wine = wine.Defaults(release)
		p.Wine.ILok = true
		var got *Finding
		for _, f := range Static(p, recipe.Result{}) {
			if f.ID == "CMP-ILOK-RELEASE" {
				got = &f
			}
		}
		if (got != nil) != blocked {
			t.Fatalf("%s: finding %+v", release, got)
		}
		if got != nil {
			if got.Severity != Error || !strings.Contains(got.Message, "9.0~repack-4build3") {
				t.Fatalf("%s: %+v", release, got)
			}
			if err := Apply(&p, got.FixAction); err != nil || p.Wine.ILok {
				t.Fatalf("%s: fix %q: %v", release, got.FixAction, err)
			}
		}
	}
}

// The Win32 subsystem's kernel part (D-043) is explained when it will not be used; that never
// blocks a build.
func TestWin32NTSyncFinding(t *testing.T) {
	find := func(p project.Project) *Finding {
		for _, f := range Static(p, recipe.Result{}) {
			if f.ID == "CMP-WIN32-NTSYNC" {
				return &f
			}
		}
		return nil
	}
	p := proj()
	p.Wine = wine.Defaults("24.04")
	p.Source.NTSync = "yes"
	f := find(p)
	if f == nil || f.Severity != Info || f.FixAction != "" {
		t.Fatalf("24.04, Wine 9.21: nothing to switch to: %+v", f)
	}
	p.Wine.Branch, p.Wine.Version, p.Wine.Yabridge = "stable", "11.0.0.0", false
	if f := find(p); f == nil || f.FixAction != "" {
		t.Fatalf("24.04, Wine 11: WineHQ's build does not use the driver either: %+v", f)
	}
	p.Source.Release, p.Wine.Version = "25.04", "10.0.0.0"
	f = find(p)
	if f == nil || f.Severity != Info || f.FixAction != "win32-ntsync" {
		t.Fatalf("25.04, Wine 10.0: %+v", f)
	}
	if err := Apply(&p, f.FixAction); err != nil || p.Wine.Version != "11.0.0.0" || !p.Wine.Win32Subsystem || find(p) != nil {
		t.Fatalf("after the fix: %+v %v", p.Wine, err)
	}
	p.Source.NTSync = "no"
	if f := find(p); f == nil || f.Severity != Info || f.FixAction != "" {
		t.Fatalf("kernel without the driver: %+v", f)
	}
	p.Wine.Win32Subsystem = false
	if f := find(p); f != nil {
		t.Fatalf("option off: %+v", f)
	}
}
