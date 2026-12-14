package recipe

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestBundleFallbackScript runs the first-login fallback with a localized desktop folder:
// zips are copied once, existing files are kept, and a second run does nothing.
func TestBundleFallbackScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell script; runs on Linux CI")
	}
	tmp := t.TempDir()
	src := filepath.Join(tmp, "bundles")
	home := filepath.Join(tmp, "home")
	desk := filepath.Join(home, "Bureaublad")
	bin := filepath.Join(tmp, "bin")
	for _, d := range []string{src, desk, bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(src, "a-b-111111111111.zip"), []byte("new"), 0o644)
	os.WriteFile(filepath.Join(src, "c-d-222222222222.zip"), []byte("new"), 0o644)
	os.WriteFile(filepath.Join(desk, "c-d-222222222222.zip"), []byte("user edited"), 0o644)
	os.WriteFile(filepath.Join(bin, "xdg-user-dir"), []byte("#!/bin/sh\necho \""+desk+"\"\n"), 0o755)

	script := strings.Replace(BundleScript("studio"), "src=/usr/share/studio/desktop-bundles", "src="+src, 1)
	sp := filepath.Join(tmp, "desktop-bundles")
	os.WriteFile(sp, []byte(script), 0o755)
	run := func() {
		cmd := exec.Command("/bin/sh", sp)
		cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	run()
	if b, _ := os.ReadFile(filepath.Join(desk, "a-b-111111111111.zip")); string(b) != "new" {
		t.Fatal("zip not copied to the localized desktop")
	}
	if b, _ := os.ReadFile(filepath.Join(desk, "c-d-222222222222.zip")); string(b) != "user edited" {
		t.Fatal("existing desktop file overwritten")
	}
	if _, err := os.Stat(filepath.Join(home, ".config/studio/desktop-bundles.done")); err != nil {
		t.Fatal("stamp missing")
	}
	os.Remove(filepath.Join(desk, "a-b-111111111111.zip"))
	run()
	if _, err := os.Stat(filepath.Join(desk, "a-b-111111111111.zip")); !os.IsNotExist(err) {
		t.Fatal("second run copied again")
	}
}
