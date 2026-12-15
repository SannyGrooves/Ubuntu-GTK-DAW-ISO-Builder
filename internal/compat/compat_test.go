package compat

import (
	"strings"
	"testing"
	"time"

	"isobuilder/internal/project"
	"isobuilder/internal/recipe"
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
