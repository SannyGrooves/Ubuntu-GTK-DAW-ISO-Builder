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

func TestI386OnlyOnNoble(t *testing.T) {
	if r := Resolve("24.04", Defaults("24.04")); !r.I386 || !strings.Contains(strings.Join(r.Packages, " "), ":i386") {
		t.Fatal("24.04 must use i386 multiarch")
	}
	if r := Resolve("26.04", Defaults("26.04")); r.I386 || strings.Contains(strings.Join(r.Packages, " "), ":i386") {
		t.Fatal("26.04 has no i386 at WineHQ")
	}
}

func TestCmpVer(t *testing.T) {
	if cmpVer("9.21", "9.8") <= 0 || cmpVer("10.0", "9.22") <= 0 || cmpVer("12.0~rc2", "12.0") != 0 {
		t.Fatal("version order")
	}
}
