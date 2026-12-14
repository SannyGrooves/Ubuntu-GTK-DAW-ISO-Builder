package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanFindsAndAllows(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Fixture strings are assembled so this test file itself stays clean.
	plat := "Dar" + "win"
	write("ok.go", "package ok // linux and windows only\n")
	write("bad.md", "Build on "+plat+" too\n")
	write("theme/notes.md", "upstream theme option "+plat+"-ish value\n")
	write("bin/skipped.txt", plat+"\n")
	write("img.bin", "\x00"+plat)
	write(plat+"-folder/x.txt", "clean\n")

	pats, err := compile(patternsFile)
	if err != nil {
		t.Fatal(err)
	}
	allow := parseAllow("theme/*.md\tupstream theme option\n")
	finds, err := scan(dir, pats, allow)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, f := range finds {
		got[f.file] = true
	}
	if !got["bad.md"] || !got[plat+"-folder/x.txt"] {
		t.Errorf("missing findings: %+v", finds)
	}
	for _, f := range []string{"ok.go", "theme/notes.md", "bin/skipped.txt", "img.bin"} {
		if got[f] {
			t.Errorf("unexpected finding in %s", f)
		}
	}
}
