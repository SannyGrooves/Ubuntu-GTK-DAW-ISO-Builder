package release

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestTableIsSixReleasesOldestFirst(t *testing.T) {
	var got []string
	for _, r := range All() {
		got = append(got, r.Version)
	}
	if strings.Join(got, " ") != "24.04 24.10 25.04 25.10 26.04 26.10" {
		t.Fatalf("releases: %v", got)
	}
}

func TestFacts(t *testing.T) {
	want := map[string]struct {
		suite, shell string
		lts          bool
		tier         int
	}{
		"24.04": {"noble", "46", true, 1},
		"24.10": {"oracular", "47", false, 3},
		"25.04": {"plucky", "48", false, 3},
		"25.10": {"questing", "49", false, 3},
		"26.04": {"resolute", "50", true, 2},
		"26.10": {"stonking", "51", false, 3},
	}
	for v, w := range want {
		r, ok := Get(v)
		if !ok || r.Suite != w.suite || r.Shell != w.shell || r.LTS != w.lts || r.Tier != w.tier {
			t.Errorf("%s: %+v", v, r)
		}
		if r.LTS && r.EOL != "" {
			t.Errorf("%s: an LTS carries no EOL month here", v)
		}
		if !r.LTS && r.EOL == "" {
			t.Errorf("%s: an interim release needs its EOL month", v)
		}
		if r.Experimental() != (w.tier == 3) {
			t.Errorf("%s: Experimental() = %v", v, r.Experimental())
		}
	}
}

func TestGetAcceptsPointReleases(t *testing.T) {
	if r, ok := Get("24.04.5"); !ok || r.Version != "24.04" {
		t.Fatalf("24.04.5 -> %+v %v", r, ok)
	}
	if _, ok := Get("23.10"); ok {
		t.Fatal("23.10 accepted")
	}
}

func TestLabels(t *testing.T) {
	a, _ := Get("26.04")
	b, _ := Get("26.10")
	if a.Label() != "26.04 LTS" || b.Label() != "26.10 (interim)" || a.Kind() != "LTS" || b.Kind() != "interim" {
		t.Fatalf("%q %q", a.Label(), b.Label())
	}
}

func TestEOL(t *testing.T) {
	r, _ := Get("24.10")
	if r.EOLReached(time.Date(2025, 6, 30, 0, 0, 0, 0, time.UTC)) || !r.EOLReached(time.Date(2025, 7, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("24.10 EOL is 2025-07")
	}
	lts, _ := Get("24.04")
	if lts.EOLReached(time.Date(2040, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("an LTS never reports EOL from this table")
	}
	// Nine months of support for each interim release after its release month.
	for _, v := range []string{"24.10", "25.04", "25.10", "26.10"} {
		r, _ := Get(v)
		y, m := int(v[0]-'0')*10+int(v[1]-'0'), int(v[3]-'0')*10+int(v[4]-'0')
		m += 9
		if m > 12 {
			m -= 12
			y++
		}
		want := time.Date(2000+y, time.Month(m), 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
		if r.EOL != want {
			t.Errorf("%s: EOL %s, want %s (release month + 9)", v, r.EOL, want)
		}
	}
}

// engine/lib/analyze.py keeps its own list (SUPPORTED, D-030); it must name exactly the table's releases.
func TestEngineListMatches(t *testing.T) {
	b, err := os.ReadFile("../../engine/lib/analyze.py")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^SUPPORTED = \[(.*)\]$`).FindSubmatch(b)
	if m == nil {
		t.Fatal("no SUPPORTED list in engine/lib/analyze.py")
	}
	var got []string
	for _, v := range regexp.MustCompile(`"(\d\d\.\d\d)"`).FindAllSubmatch(m[1], -1) {
		got = append(got, string(v[1]))
	}
	var want []string
	for _, r := range All() {
		want = append(want, r.Version)
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("engine/lib/analyze.py accepts %v; internal/release has %v", got, want)
	}
}

func TestUnsupportedErrorNamesAll(t *testing.T) {
	err := UnsupportedError("22.04")
	for _, v := range []string{"24.04 LTS", "24.10", "25.04", "25.10", "26.04 LTS", "26.10"} {
		if !strings.Contains(err.Error(), v) {
			t.Errorf("error lacks %s: %v", v, err)
		}
	}
}
