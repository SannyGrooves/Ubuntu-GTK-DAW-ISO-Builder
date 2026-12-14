package diag

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRedaction seeds a project with a fake token in every file and checks none survive.
func TestRedaction(t *testing.T) {
	const tok = "ghp_FAKEtoken0123456789abcdefABCDEF0123"
	const fine = "github_pat_11AAAAAAA0abcdefghijklmnop_qrstuvwxyz0123456789"
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "studio"), 0o755)
	seed := "token=" + tok + "\nAuthorization: Bearer sekret-value-123\nfine " + fine +
		"\nmail someone@example.org\nhome /home/sander/isos/u.iso and C:\\Users\\Sander\\Downloads\n"
	os.WriteFile(filepath.Join(dir, "project.json"), []byte(seed), 0o644)
	os.WriteFile(filepath.Join(dir, "studio", "build.log"), []byte(strings.Repeat("x", MaxFileBytes)+seed), 0o644)
	var buf bytes.Buffer
	names, err := Write(&buf, Options{ProjectDir: dir, OSID: "studio", Secrets: []string{tok},
		Extra: map[string][]byte{"preflight.json": []byte(seed)}, Now: time.Unix(0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 4 {
		t.Fatalf("entries %v", names)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		s := string(b)
		for _, bad := range []string{tok, fine, "sekret-value-123", "someone@example.org", "sander", "Sander"} {
			if strings.Contains(s, bad) {
				t.Fatalf("%s leaks %q", f.Name, bad)
			}
		}
		if f.Name == "studio/build.log" && !strings.HasPrefix(s, "[... ") {
			t.Fatalf("long log not cut")
		}
	}
	// The raw zip bytes never carry the token either (deflate could hide it, so check both).
	if bytes.Contains(buf.Bytes(), []byte(tok)) {
		t.Fatal("token in zip bytes")
	}
}
