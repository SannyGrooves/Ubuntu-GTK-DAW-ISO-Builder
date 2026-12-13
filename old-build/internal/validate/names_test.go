package validate

import (
	"strings"
	"testing"
)

func TestFileName(t *testing.T) {
	good := []string{"recipe.yml", "my-os", "Readme", "a.b.c", "connect.txt", "nul-check", "COM10", "été"}
	for _, n := range good {
		if err := FileName(n); err != nil {
			t.Errorf("FileName(%q) = %v, want ok", n, err)
		}
	}
	bad := []string{"", ".", "..", "CON", "con.txt", "Nul", "aux.tar.gz", "COM1", "lpt9.log", "COM¹",
		"trailing.", "trailing ", " lead", "a:b", "a|b", "a*b", "q?", `back\slash`, "x\x01y", strings.Repeat("a", 256)}
	for _, n := range bad {
		if err := FileName(n); err == nil {
			t.Errorf("FileName(%q) = nil, want error", n)
		}
	}
}

func TestPathsCaseCollisionAndLength(t *testing.T) {
	probs := Paths([]string{"docs/Readme.md", "docs/README.md", "Docs/other.md", "ok/file", "../escape", "a/CON/x"}, 10)
	want := map[string]bool{"docs/README.md": false, "Docs/other.md": false, "../escape": false, "a/CON/x": false}
	for _, p := range probs {
		if _, ok := want[p.Path]; ok {
			want[p.Path] = true
		}
		if p.Path == "ok/file" {
			t.Errorf("unexpected problem: %v", p)
		}
	}
	for k, found := range want {
		if !found {
			t.Errorf("expected a problem for %q; got %v", k, probs)
		}
	}
	long := Paths([]string{strings.Repeat("d/", 100) + "f"}, 100)
	if len(long) != 1 || !strings.Contains(long[0].Reason, "characters") {
		t.Errorf("long path not reported: %v", long)
	}
}
