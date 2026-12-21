package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const featuresDoc = `# Features

Intro.

## Hosts (HOST)
| ID | Feature | Pri | Phase | Status |
|---|---|---|---|---|
| HOST-01 | Adapter | P0 | 1 | done (carried over) |
| HOST-08 | Antivirus warnings | P1 | 1 | planned |
| HOST-09 | Old thing | P2 | 1 | retired |
| VER-03 | Installer test | P0 | 11 | not run (manual checklist) |
| AUD-11 | RT kernel | P2 | 5 | not offered on 24.04 |
`

func repo(t *testing.T, features string) string {
	t.Helper()
	root := t.TempDir()
	write := func(p, s string) {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(Features, features)
	write(TestReport, "# Test report\n\nHand-written part.\n")
	write("docs/evidence/b/verify.json", `{"checks":[{"id":"a","status":"passed"},{"id":"b","status":"failed"},{"id":"c","status":"not run"},{"id":"d","status":"info"}]}`)
	write("docs/evidence/a/x/verify.json", `{"checks":[{"id":"a","status":"passed"},{"id":"e","status":"passed"}]}`)
	write("docs/evidence/a/x/other.json", `not json, not read`)
	return root
}

func TestGenerateAppendsBlocksThenIsStable(t *testing.T) {
	root := repo(t, featuresDoc)
	stale, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(stale, ",") != TestReport+","+Features {
		t.Fatalf("stale = %v", stale)
	}
	if _, err := Write(root); err != nil {
		t.Fatal(err)
	}
	if stale, err := Check(root); err != nil || len(stale) != 0 {
		t.Fatalf("after write: stale %v, err %v", stale, err)
	}

	tr, _ := os.ReadFile(filepath.Join(root, TestReport))
	s := string(tr)
	for _, want := range []string{
		"Hand-written part.",
		"| `a/x` | 2 | 0 | 0 | 0 | — | — |",
		"| `b` | 1 | 1 | 1 | 1 | `b` | `c` |",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("test report lacks %q:\n%s", want, s)
		}
	}
	if strings.Index(s, "`a/x`") > strings.Index(s, "`b`") {
		t.Error("rows not sorted by path")
	}

	ft, _ := os.ReadFile(filepath.Join(root, Features))
	f := string(ft)
	for _, want := range []string{
		"5 features",
		"| done | 1 |", "| planned | 1 |", "| not run | 1 |", "| not offered | 1 |", "| retired | 1 |",
		"- HOST-08 Antivirus warnings: planned",
		"- VER-03 Installer test: not run (manual checklist)",
	} {
		if !strings.Contains(f, want) {
			t.Errorf("features lacks %q:\n%s", want, f)
		}
	}
	if strings.Contains(f, "- HOST-09") || strings.Contains(f, "- HOST-01") {
		t.Error("closed features listed as open")
	}
}

func TestCheckSeesNewEvidenceAndKeepsBlockInPlace(t *testing.T) {
	root := repo(t, featuresDoc)
	if _, err := Write(root); err != nil {
		t.Fatal(err)
	}
	// Text after the block must survive a regeneration.
	p := filepath.Join(root, TestReport)
	b, _ := os.ReadFile(p)
	os.WriteFile(p, append(b, []byte("\nTrailing notes.\n")...), 0o644)
	os.MkdirAll(filepath.Join(root, "docs/evidence/c"), 0o755)
	os.WriteFile(filepath.Join(root, "docs/evidence/c/verify.json"), []byte(`{"checks":[]}`), 0o644)

	stale, err := Check(root)
	if err != nil || strings.Join(stale, ",") != TestReport {
		t.Fatalf("stale %v, err %v", stale, err)
	}
	if _, err := Write(root); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(p)
	s := string(b)
	if !strings.HasSuffix(s, "Trailing notes.\n") || !strings.Contains(s, "| `c` | 0 | 0 | 0 | 0 |") {
		t.Fatalf("regenerated report:\n%s", s)
	}
	if strings.Count(s, buildsBegin) != 1 {
		t.Fatal("block duplicated")
	}
}

func TestUnknownFeatureStatusFails(t *testing.T) {
	root := repo(t, featuresDoc+"| HOST-10 | New | P1 | 1 | mostly working |\n")
	_, err := Check(root)
	if err == nil || !strings.Contains(err.Error(), "HOST-10") {
		t.Fatalf("err = %v", err)
	}
}

func TestCRLFIsNotDrift(t *testing.T) {
	root := repo(t, featuresDoc)
	if _, err := Write(root); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, Features)
	b, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.ReplaceAll(string(b), "\n", "\r\n")), 0o644)
	if stale, err := Check(root); err != nil || len(stale) != 0 {
		t.Fatalf("stale %v, err %v", stale, err)
	}
}

func TestClassOf(t *testing.T) {
	for in, want := range map[string]string{
		"done":                         "done",
		"done, unverified (E-001)":     "done, unverified",
		"done; quantum not observable": "done",
		"done: version, exit-codes":    "done",
		"planned (option only)":        "planned",
		"not run (manual checklist)":   "not run",
		"donee":                        "",
		"":                             "",
	} {
		if got := classOf(in); got != want {
			t.Errorf("classOf(%q) = %q, want %q", in, got, want)
		}
	}
}
