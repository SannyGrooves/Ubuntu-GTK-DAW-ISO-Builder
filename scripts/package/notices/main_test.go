package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const listOutput = `{"ImportPath":"fmt","Standard":true}
{"ImportPath":"isobuilder/internal/x","Module":{"Path":"isobuilder","Main":true,"Dir":"/repo"}}
{"ImportPath":"example.com/b/sub","Module":{"Path":"example.com/b","Version":"v1.0.0","Dir":"/m/b"}}
{"ImportPath":"example.com/a","Module":{"Path":"example.com/a","Version":"v0.1.0","Dir":"/m/a"}}
{"ImportPath":"example.com/b","Module":{"Path":"example.com/b","Version":"v1.0.0","Dir":"/m/b"}}
{"ImportPath":"example.com/r","Module":{"Path":"example.com/r","Version":"v1.0.0","Dir":"/m/r-old","Replace":{"Path":"example.com/r","Version":"v1.0.1","Dir":"/m/r"}}}
`

func TestCollectSkipsStdAndMainDedupsAndSorts(t *testing.T) {
	mods, err := collect(strings.NewReader(listOutput))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range mods {
		got = append(got, m.Path+"@"+m.Version+":"+m.Dir)
	}
	want := "example.com/a@v0.1.0:/m/a example.com/b@v1.0.0:/m/b example.com/r@v1.0.1:/m/r"
	if strings.Join(got, " ") != want {
		t.Fatalf("got %v, want %s", got, want)
	}
}

func TestWriteIncludesLicenceTextAndFailsOnMissing(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	for _, d := range []string{a, b} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(a, "LICENSE"), []byte("MIT licence text\n"), 0o644)
	os.WriteFile(filepath.Join(a, "NOTICE.md"), []byte("notice text\n"), 0o644)
	os.WriteFile(filepath.Join(a, "README.md"), []byte("not a licence"), 0o644)
	os.WriteFile(filepath.Join(b, "main.go"), []byte("package b"), 0o644)

	var buf bytes.Buffer
	err := write(&buf, []module{{Path: "example.com/a", Version: "v1", Dir: a}}, os.ReadDir, os.ReadFile)
	if err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	for _, want := range []string{"example.com/a v1", "--- LICENSE ---", "MIT licence text", "--- NOTICE.md ---", "notice text"} {
		if !strings.Contains(s, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	if strings.Contains(s, "not a licence") {
		t.Error("README was included")
	}

	err = write(&bytes.Buffer{}, []module{{Path: "example.com/b", Version: "v1", Dir: b}}, os.ReadDir, os.ReadFile)
	if err == nil || !strings.Contains(err.Error(), "example.com/b") {
		t.Fatalf("missing licence not reported: %v", err)
	}
}

func TestWriteReportsUnreadableModule(t *testing.T) {
	boom := errors.New("boom")
	err := write(&bytes.Buffer{}, []module{{Path: "x", Dir: "/nope"}},
		func(string) ([]os.DirEntry, error) { return nil, boom }, os.ReadFile)
	if !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
}
