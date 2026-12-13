package search

import (
	"fmt"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/ulikunitz/xz"

	"isobuilder/internal/archive"
)

func realPackages(t *testing.T) []archive.Package {
	t.Helper()
	f, err := os.Open("../../testdata/archive/noble-updates-multiverse-amd64-Packages.xz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := xz.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := archive.ParsePackages(r, "noble-updates", "multiverse")
	if err != nil || len(pk) == 0 {
		t.Fatalf("parse: %d %v", len(pk), err)
	}
	return pk
}

func TestRanking(t *testing.T) {
	pk := []archive.Package{
		{Name: "qjackctl", Version: "0.9.12-1", Component: "universe", Description: "User interface for controlling the JACK sound server"},
		{Name: "qjackctl", Version: "0.9.13-1", Component: "universe", Description: "User interface for controlling the JACK sound server"},
		{Name: "jackd2", Version: "1.9.21", Component: "main", Description: "JACK Audio Connection Kit (server and example clients)"},
		{Name: "pipewire-jack", Version: "1.0.5", Component: "main", Description: "PipeWire JACK plugin"},
		{Name: "jack", Version: "1", Component: "universe", Description: "something else"},
		{Name: "ardour", Version: "1:8.4", Component: "universe", Description: "digital audio workstation"},
	}
	for _, tri := range []bool{false, true} {
		ix := New(pk, Options{Trigram: tri})
		if ix.Len() != 5 {
			t.Fatalf("len %d", ix.Len())
		}
		got := names(ix.Search("jack", 10))
		want := []string{"jack", "jackd2", "qjackctl", "pipewire-jack"}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("trigram=%v: %v want %v", tri, got, want)
		}
		r := ix.Search("qjackctl", 1)[0]
		if r.Version != "0.9.13-1" || r.Origin != OriginOfficial {
			t.Fatalf("newest version not kept: %+v", r)
		}
		if n := names(ix.Search("workstation", 5)); len(n) != 1 || n[0] != "ardour" {
			t.Fatalf("summary search: %v", n)
		}
		if n := names(ix.Search("ardr", 5)); len(n) != 1 || n[0] != "ardour" {
			t.Fatalf("fuzzy: %v", n)
		}
		if ix.Search("", 5) != nil || len(ix.Search("zzzz", 5)) != 0 {
			t.Fatal("empty/none")
		}
		if info, ok := ix.Lookup("jackd2"); !ok || info.Component != "main" {
			t.Fatal("lookup")
		}
		if _, ok := ix.Lookup("nope"); ok {
			t.Fatal("lookup nope")
		}
	}
}

func TestRealIndexOffline(t *testing.T) {
	ix := New(realPackages(t), Options{})
	res := ix.Search("nvidia", 5)
	if len(res) == 0 {
		t.Fatal("no nvidia packages in noble-updates multiverse excerpt")
	}
	for _, r := range res {
		if r.Component != "multiverse" || r.Suite != "noble-updates" || r.Version == "" {
			t.Fatalf("bad result %+v", r)
		}
	}
}

// TestLatencyBudget checks decision D-SEARCH-LATENCY: p95 under 50 ms per query on a
// 100 000-package index, without the trigram index.
func TestLatencyBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	base := realPackages(t)
	var pk []archive.Package
	for i := 0; len(pk) < 100000; i++ {
		p := base[i%len(base)]
		p.Name = fmt.Sprintf("%s-%d", p.Name, i)
		pk = append(pk, p)
	}
	for _, tri := range []bool{false, true} {
		ix := New(pk, Options{Trigram: tri})
		queries := []string{"nvidia", "lib", "a", "firmware", "jack", "zzzzzz", "nvdia", "driver 5", "steam", "x"}
		var d []time.Duration
		for r := 0; r < 5; r++ {
			for _, q := range queries {
				s := time.Now()
				ix.Search(q, 50)
				d = append(d, time.Since(s))
			}
		}
		sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
		p95 := d[len(d)*95/100]
		t.Logf("trigram=%v p95=%v max=%v", tri, p95, d[len(d)-1])
		if budget := 50 * time.Millisecond * raceFactor; p95 > budget {
			t.Fatalf("trigram=%v: p95 %v over the %v budget (raceFactor %d)", tri, p95, budget, raceFactor)
		}
	}
}

func names(rs []Result) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Name)
	}
	return out
}
