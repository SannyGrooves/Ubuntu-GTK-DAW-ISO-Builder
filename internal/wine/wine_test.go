package wine

import (
	"strings"
	"testing"
)

func TestResolveTable(t *testing.T) {
	cases := []struct {
		name, release string
		o             Options
		ok            bool
		want          string
	}{
		{"24.04 default", "24.04", Defaults("24.04"), true, "winehq-staging=9.21~noble-1"},
		{"26.04 default", "26.04", Defaults("26.04"), true, "winehq-stable=11.0.0.0~resolute-1"},
		{"5.8 requested", "24.04", Options{Enabled: true, Branch: "staging", Version: "5.8", Source: "winehq"}, false, "not in WineHQ's noble"},
		{"5.8 source build", "24.04", Options{Enabled: true, Branch: "staging", Version: "5.8", Source: "source-build"}, false, "source build"},
		{"yabridge on 26.04", "26.04", Options{Enabled: true, Branch: "staging", Version: "11.7", Source: "winehq", Yabridge: true}, false, "only on 24.04"},
		{"yabridge with 9.22", "24.04", Options{Enabled: true, Branch: "staging", Version: "9.22", Source: "winehq", Yabridge: true}, false, "tested with Wine Staging 9.21"},
		{"9.22 without yabridge", "24.04", Options{Enabled: true, Branch: "staging", Version: "9.22", Source: "winehq"}, true, "winehq-staging=9.22~noble-1"},
		{"staging 9.21 on 26.04", "26.04", Options{Enabled: true, Branch: "staging", Version: "9.21", Source: "winehq"}, false, "resolute"},
		{"off with yabridge", "24.04", Options{Yabridge: true}, false, "need the Wine feature"},
	}
	for _, c := range cases {
		r := Resolve(c.release, c.o)
		if r.OK != c.ok {
			t.Errorf("%s: ok=%v problem=%q", c.name, r.OK, r.Problem)
			continue
		}
		hay := r.Problem + strings.Join(r.Packages, " ")
		if !strings.Contains(hay, c.want) {
			t.Errorf("%s: %q lacks %q", c.name, hay, c.want)
		}
		if !c.ok && c.name != "off with yabridge" && len(r.Choices) == 0 {
			t.Errorf("%s: no choices offered (rule 7)", c.name)
		}
	}
}

// WineHQ publishes i386 for noble, oracular and plucky only (read 2026-12-15).
func TestI386PerSuite(t *testing.T) {
	want := map[string]bool{"24.04": true, "24.10": true, "25.04": true, "25.10": false, "26.04": false, "26.10": false}
	for rel, i386 := range want {
		r := Resolve(rel, Defaults(rel))
		if !r.OK {
			t.Errorf("%s: default does not resolve: %s", rel, r.Problem)
			continue
		}
		has := strings.Contains(strings.Join(r.Packages, " "), ":i386")
		if r.I386 != i386 || has != i386 {
			t.Errorf("%s: I386=%v, i386 package=%v; want %v", rel, r.I386, has, i386)
		}
	}
}

// Every release from 24.04 to 26.10 has a WineHQ suite, a default that resolves, and the
// package version WineHQ writes (<version>~<codename>-1).
func TestEveryReleaseHasASuite(t *testing.T) {
	codenames := map[string]string{"24.04": "noble", "24.10": "oracular", "25.04": "plucky", "25.10": "questing", "26.04": "resolute", "26.10": "stonking"}
	for rel, code := range codenames {
		s, ok := Suites[rel]
		if !ok || s.Codename != code {
			t.Errorf("%s: suite %+v, want codename %s", rel, s, code)
			continue
		}
		d := Defaults(rel)
		r := Resolve(rel, d)
		if !r.OK || !strings.Contains(strings.Join(r.Packages, " "), "="+d.Version+"~"+code+"-1") {
			t.Errorf("%s: default %+v -> ok=%v %q %v", rel, d, r.OK, r.Problem, r.Packages)
		}
		if rel != "24.04" && (d.Yabridge || d.Branch != "stable") {
			t.Errorf("%s: default must be winehq-stable without yabridge: %+v", rel, d)
		}
		if !Available(rel, "staging", s.StagingMax) || Available(rel, "staging", "5.8") {
			t.Errorf("%s: staging range %s..%s", rel, s.StagingMin, s.StagingMax)
		}
		if rel != "24.04" {
			y := Resolve(rel, Options{Enabled: true, Branch: "stable", Version: d.Version, Source: "winehq", Yabridge: true})
			if y.OK || !strings.Contains(y.Problem, rel) {
				t.Errorf("%s: yabridge must be refused and name the release: %+v", rel, y)
			}
		}
	}
	if Resolve("22.04", Defaults("22.04")).OK {
		t.Error("22.04 resolved")
	}
}

// Package names as WineHQ publishes them (read from each suite's Packages index, 2026-12-15):
// only the suites that carry i386 have per-architecture packages.
func TestPackageNamesPerSuite(t *testing.T) {
	for release, s := range Suites {
		for _, o := range []Options{
			{Enabled: true, Branch: "stable", Version: s.Stable[len(s.Stable)-1], Source: "winehq"},
			{Enabled: true, Branch: "staging", Version: s.StagingMin, Source: "winehq"},
		} {
			name := "wine-" + o.Branch
			want := []string{"winehq-" + o.Branch, name}
			if s.I386 {
				want = append(want, name+"-amd64", name+"-i386:i386")
			}
			r := Resolve(release, o)
			if !r.OK || strings.Join(r.Hold, " ") != strings.Join(want, " ") {
				t.Errorf("%s %s: ok=%v %q holds %v, want %v", release, o.Branch, r.OK, r.Problem, r.Hold, want)
			}
		}
	}
}

// The dropdown only offers versions the release accepts, and every listed one resolves.
func TestVersionsForEveryRelease(t *testing.T) {
	for release := range Suites {
		v := Versions(release)
		for branch, list := range map[string][]string{"stable": v.Stable, "staging": v.Staging, "devel": v.Devel} {
			for _, ver := range list {
				if r := Resolve(release, Options{Enabled: true, Branch: branch, Version: ver, Source: "winehq"}); !r.OK {
					t.Errorf("%s offers %s %s but refuses it: %s", release, branch, ver, r.Problem)
				}
			}
		}
		if len(v.Stable) == 0 || len(v.Staging) < 2 {
			t.Errorf("%s: %+v", release, v)
		}
		if v.ILok != (release == "24.04" || release == "24.10" || release == "25.04") {
			t.Errorf("%s: iLok offered = %v", release, v.ILok)
		}
	}
	for release, s := range Suites {
		if len(s.Staging) == 0 || s.Staging[0] != s.StagingMin || s.Staging[len(s.Staging)-1] != s.StagingMax || len(s.Devel) < len(s.Staging) {
			t.Errorf("%s: published list %d/%d does not match the range %s..%s", release, len(s.Staging), len(s.Devel), s.StagingMin, s.StagingMax)
		}
	}
	got := Versions("26.04")
	if got.Staging[0] != "12.0~rc2" || Available("26.04", "staging", "11.17") || Available("26.04", "staging", "12.0") {
		t.Errorf("26.04 lists what the suite publishes and nothing else: %+v", got.Staging)
	}
}

// Windows apps (D-032) are on by default on every release, and a proposal offered for a version
// the release lacks keeps the user's choice.
func TestWindowsAppsDefault(t *testing.T) {
	for rel := range Suites {
		if !Defaults(rel).WindowsApps {
			t.Errorf("%s: Windows apps off by default", rel)
		}
	}
	o := Options{Enabled: true, Branch: "staging", Version: "5.8", Source: "winehq", WindowsApps: false}
	r := Resolve("24.04", o)
	if r.OK || len(r.Choices) == 0 || r.Choices[0].Options.WindowsApps {
		t.Errorf("proposal turned Windows apps back on: %+v", r.Choices)
	}
}

// Only Wine 10.16 and later uses the kernel's NT sync driver, and WineHQ builds it into none of
// its Ubuntu 24.04 packages (D-043).
func TestUsesNTSync(t *testing.T) {
	for v, want := range map[string]bool{"9.21": false, "10.0.0.0": false, "10.15": false, "10.16": true, "10.20": true,
		"11.0.0.0": true, "11.0~rc1": true, "11.1": true, "": false, "newest": false} {
		if UsesNTSync("25.04", v) != want {
			t.Errorf("UsesNTSync(25.04, %q) = %v", v, !want)
		}
		if UsesNTSync("24.04", v) || UsesNTSync("30.04", v) {
			t.Errorf("%q: 24.04 and unknown releases have no build with NT sync", v)
		}
	}
}

// The Win32 subsystem is on by default, a version proposal keeps the user's choice, and the
// proposal for the NT sync driver is a buildable version without yabridge.
func TestWin32Subsystem(t *testing.T) {
	for rel := range Suites {
		d := Defaults(rel)
		if !d.Win32Subsystem {
			t.Errorf("%s: Win32 subsystem off by default", rel)
		}
		if o, ok := NTSyncProposal(rel, d); ok && (!Resolve(rel, o).OK || !UsesNTSync(rel, o.Version) || o.Yabridge || o.WindowsApps != d.WindowsApps) {
			t.Errorf("%s: proposal %+v: %+v", rel, o, Resolve(rel, o))
		}
	}
	for rel, want := range map[string]bool{"24.04": false, "24.10": false, "25.04": true, "26.04": true} {
		if o, ok := NTSyncProposal(rel, Defaults(rel)); ok != want {
			t.Errorf("%s: proposal with NT sync %v %+v", rel, ok, o)
		}
	}
	r := Resolve("24.04", Options{Enabled: true, Branch: "staging", Version: "5.8", Source: "winehq"})
	if r.OK || len(r.Choices) == 0 || r.Choices[0].Options.Win32Subsystem {
		t.Errorf("proposal turned the Win32 subsystem on: %+v", r.Choices)
	}
}
