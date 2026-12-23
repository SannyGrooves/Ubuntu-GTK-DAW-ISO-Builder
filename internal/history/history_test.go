package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"isobuilder/internal/project"
)

func setup(t *testing.T) (string, project.Project, time.Time) {
	t.Helper()
	dir, now := t.TempDir(), time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC)
	p := project.New("Studio", "studio", "24.04", now)
	p.Packages.Snapshot = "20261223T200000Z"
	if err := project.Save(dir, p, now); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "studio"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "studio", "build-recipe.yml"), []byte("recipe\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, p, now
}

func TestAddListRestore(t *testing.T) {
	dir, p, now := setup(t)
	if l, err := List(dir); err != nil || l == nil || len(l) != 0 {
		t.Fatalf("empty history: %v %v", l, err)
	}
	iso := filepath.Join(dir, "a.iso")
	if err := os.WriteFile(iso, []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := Add(dir, p, Entry{Kind: Built, ISO: iso, Bytes: 5}, now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Add(dir, p, Entry{Kind: Built, ISO: iso, Bytes: 6}, now)
	if err != nil || second == first {
		t.Fatalf("two entries in one second: %q %q %v", first, second, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, Dir, first, "build-recipe.yml")); string(b) != "recipe\n" {
		t.Errorf("recipe not kept: %q", b)
	}
	if err := os.MkdirAll(filepath.Join(dir, Dir, "20260101-000000"), 0o755); err != nil { // never finished
		t.Fatal(err)
	}
	l, err := List(dir)
	if err != nil || len(l) != 2 || l[0].ID != second || l[0].Present || !l[1].Present || l[1].Snapshot != p.Packages.Snapshot {
		t.Fatalf("list: %+v %v", l, err)
	}

	p.Name, p.Audio.Quantum = "Other", 512
	if err := project.Save(dir, p, now); err != nil {
		t.Fatal(err)
	}
	got, err := Restore(dir, first, now.Add(time.Minute))
	if err != nil || got.Name != "Studio" || got.Audio.Quantum != 128 {
		t.Fatalf("restore: %+v %v", got, err)
	}
	if cur, _ := project.Load(dir); cur.Name != "Studio" {
		t.Errorf("project file has %q", cur.Name)
	}
	l, _ = List(dir)
	if len(l) != 3 || l[0].Kind != BeforeRestore || l[0].Name != "Other" {
		t.Errorf("the replaced settings are not first in the history: %+v", l)
	}
}

func TestRestoreRefusesOtherFolders(t *testing.T) {
	dir, _, now := setup(t)
	for _, id := range []string{"", "..", "../studio", "20261223-200000/..", "20200101-000000"} {
		if _, err := Restore(dir, id, now); err == nil {
			t.Errorf("%q was restored", id)
		}
	}
	if l, _ := List(dir); len(l) != 0 {
		t.Errorf("a refused restore left %+v", l)
	}
}
