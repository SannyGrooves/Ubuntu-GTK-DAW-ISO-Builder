package errcat

import (
	"os"
	"strings"
	"testing"

	"isobuilder/internal/exitcode"
)

func TestCatalogueComplete(t *testing.T) {
	seen := map[string]bool{}
	valid := map[int]bool{}
	for _, c := range exitcode.All() {
		valid[c] = true
	}
	for _, e := range Catalogue {
		if seen[e.Code] {
			t.Fatalf("duplicate %s", e.Code)
		}
		seen[e.Code] = true
		if e.Message == "" || len(e.Fix) == 0 || e.Retry == "" || !valid[e.Exit] {
			t.Fatalf("incomplete entry %+v", e)
		}
	}
	for _, r := range rules {
		if _, ok := Lookup(r.code); !ok {
			t.Fatalf("rule points at unknown code %s", r.code)
		}
	}
}

// TestFaultScenarios covers the Phase 12 fault list: each injected failure text, as the engine
// or a tool prints it, maps to the right entry, plain message and exit code.
func TestFaultScenarios(t *testing.T) {
	cases := []struct {
		name, stage, log, code string
	}{
		{"network loss", "fetch-pinned", "curl: (28) Connection timed out after 30000 milliseconds", "THM-FETCH"},
		{"dns failure", "chroot-up", "Temporary failure resolving 'archive.ubuntu.com'", "NET-DNS"},
		{"5xx", "apps", "E: Failed to fetch http://x  503  Service Unavailable error", "NET-5XX"},
		{"rate limit", "apps", "GitHub: 429 rate limit", "NET-RATE"},
		{"bad hash", "fetch-pinned", "blur-my-shell: sha256 mismatch", "SRC-HASH"},
		{"bad signature", "verify-source", "gpgv: BAD signature from \"Ubuntu CD Image Automatic Signing Key\"", "SRC-SIG"},
		{"wrong source iso", "verify-source", "ubuntu.iso is not listed in SHA256SUMS", "SRC-ISO"},
		{"partial iso", "extract", "missing layer minimal.standard.squashfs", "SRC-LAYOUT"},
		{"unknown layout", "analyze", "unknown ISO layout: the casper layers (filesystem) match no known shape", "SRC-LAYOUT"},
		{"disk full", "squash", "Write failed because No space left on device", "ENV-DISK"},
		{"killed chroot step", "audio", "Killed", "BLD-STAGE"},
		{"leftover mounts", "extract", "binds are still mounted under /w/root; run 59-chroot-down.sh first", "BLD-MOUNTS"},
		{"theme fetch failure", "fetch-pinned", "fatal: unable to access 'https://github.com/x': Could not resolve host: github.com", "NET-DNS"},
		{"pinned ref missing", "fetch-pinned", "fatal: remote error: upload-pack: not our ref 99247ecd; couldn't find remote ref", "THM-REF"},
		{"wine unavailable", "wine", "winehq-staging=9.21~noble-1 is not available in the WineHQ index", "WIN-VERSION"},
		{"wine key", "wine", "WineHQ key fingerprint does not match", "WIN-KEY"},
		{"held package", "apps", "apt wants to change held packages (SC11): gnome-shell", "APT-HELD"},
		{"theme installer", "theme", "WhiteSur install.sh exited 1", "THM-INSTALL"},
		{"no root", "chroot-up", "sudo: a password is required", "ENV-PERM"},
	}
	for _, c := range cases {
		e := Classify(c.stage, strings.Split(c.log, "\n"))
		if e.Code != c.code {
			t.Errorf("%s: got %s want %s", c.name, e.Code, c.code)
		}
	}
}

func TestDocsMatch(t *testing.T) {
	b, err := os.ReadFile("../../docs/errors.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != Markdown() {
		if os.Getenv("UPDATE_DOCS") == "1" {
			os.WriteFile("../../docs/errors.md", []byte(Markdown()), 0o644)
			return
		}
		t.Fatal("docs/errors.md is out of date; run UPDATE_DOCS=1 go test ./internal/errcat")
	}
}

func TestUnknownLayoutExitCode(t *testing.T) {
	e := Classify("analyze", []string{"unknown ISO layout: layers no known shape has: minimal.standard.nvidia"})
	if e.Code != "SRC-LAYOUT" || e.Exit != exitcode.UnknownLayout {
		t.Fatalf("got %s exit %d", e.Code, e.Exit)
	}
}
