package exitcode

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// The documented table and the code must agree.
func TestDocsTableMatches(t *testing.T) {
	b, err := os.ReadFile("../../docs/exit-codes.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(b)
	for _, c := range All() {
		row := fmt.Sprintf("| %d | %s |", c, Describe(c))
		if !strings.Contains(doc, row) {
			t.Errorf("docs/exit-codes.md is missing row %q", row)
		}
	}
	if n := strings.Count(doc, "\n| ") - 1; n != len(All()) { // minus the header row
		t.Errorf("docs table has %d rows, code has %d", n, len(All()))
	}
}

func TestCodesUnique(t *testing.T) {
	seen := map[int]bool{}
	for _, c := range All() {
		if seen[c] {
			t.Fatalf("duplicate code %d", c)
		}
		seen[c] = true
		if Describe(c) == "unknown" {
			t.Fatalf("code %d has no description", c)
		}
	}
}
