package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"good.sh":     "#!/bin/sh\necho ok\n",
		"crlf.yml":    "a: 1\r\nb: 2\r\n",
		"bom.go":      "\xEF\xBB\xBFpackage x\n",
		"blob.bin":    "\x00\r\n",
		"aux.txt":     "reserved name\n",
		"bin/out.txt": "a\r\n",
	}
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	probs, err := check(dir)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(probs, "\n")
	for _, want := range []string{"crlf.yml:1: CRLF", "bom.go: starts with a UTF-8 byte order mark", "aux.txt: \"aux\" is a reserved"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in:\n%s", want, all)
		}
	}
	for _, not := range []string{"good.sh", "blob.bin", "bin/out.txt"} {
		if strings.Contains(all, not) {
			t.Errorf("unexpected problem for %s:\n%s", not, all)
		}
	}
}
