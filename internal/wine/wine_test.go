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

func TestCmpVer(t *testing.T) {
	if cmpVer("9.21", "9.8") <= 0 || cmpVer("10.0", "9.22") <= 0 || cmpVer("12.0~rc2", "12.0") != 0 {
		t.Fatal("version order")
	}
}
