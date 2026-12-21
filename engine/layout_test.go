package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// python finds an interpreter for the engine helpers. The build environment always has
// python3; a developer machine without one skips these tests and says why.
func python(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"python3", "python"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	t.Skip("not run: no python3 on this machine (the build environment always has it)")
	return ""
}

func runLayout(t *testing.T, facts string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(python(t), "-I", filepath.Join("lib", "analyze.py"), "layout", facts)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		code = ee.ExitCode()
	default:
		t.Fatal(err)
	}
	return out.String(), errb.String(), code
}

// Each real ISO's facts (file names and a few header lines, made by `analyze.py facts`) must give
// the layout recorded next to it (v2 U3, D-030).
func TestLayoutFixtures(t *testing.T) {
	facts, _ := filepath.Glob(filepath.Join("..", "testdata", "layouts", "[0-9]*.facts.json"))
	if len(facts) < 2 {
		t.Fatalf("want the 24.04.5.1 and 26.04.1 fixtures, found %v", facts)
	}
	for _, f := range facts {
		want, err := os.ReadFile(strings.TrimSuffix(f, ".facts.json") + ".layout.json")
		if err != nil {
			t.Fatal(err)
		}
		out, stderr, code := runLayout(t, f)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", f, code, stderr)
		}
		var got, exp map[string]any
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(want, &exp); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, exp) {
			t.Errorf("%s: layout changed:\n%s", f, out)
		}
	}
}

func TestLayoutReleaseDifferences(t *testing.T) {
	read := func(v string) map[string]any {
		b, err := os.ReadFile(filepath.Join("..", "testdata", "layouts", v+".layout.json"))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	noble, resolute := read("24.04.5.1"), read("26.04.1")
	for _, c := range []struct {
		key        string
		noble, res any
	}{
		{"kernel_config_layer", "minimal.standard.live", "minimal"},
		{"install_sources_form", "list", "dict"},
		{"manifest_format", "diff", "diff"},
		{"manifest_full", false, true},
		{"gnome_shell_major", "46", "50"},
	} {
		if noble[c.key] != c.noble || resolute[c.key] != c.res {
			t.Errorf("%s: 24.04.5.1 %v (want %v), 26.04.1 %v (want %v)", c.key, noble[c.key], c.noble, resolute[c.key], c.res)
		}
	}
	if fams, _ := resolute["extra_layer_families"].([]any); len(fams) != 1 || fams[0] != "enhanced-secureboot" {
		t.Errorf("26.04.1 extra layer families: %v", resolute["extra_layer_families"])
	}
	drop, _ := resolute["drop_files"].([]any)
	found := false
	for _, f := range drop {
		if f == "minimal.standard.enhanced-secureboot.squashfs" {
			found = true
		}
		if s, _ := f.(string); s == "minimal.squashfs" || s == "minimal.standard.squashfs" || s == "minimal.standard.live.squashfs" {
			t.Errorf("a core layer is on the drop list: %s", s)
		}
	}
	if !found {
		t.Error("26.04.1 does not drop the enhanced-secureboot layer")
	}
}

// An ISO no profile knows stops with "unknown ISO layout" (exit 3 from the helper; the build
// maps it to exit code 17 through the error catalogue, SRC-LAYOUT).
func TestUnknownLayoutsStop(t *testing.T) {
	facts, _ := filepath.Glob(filepath.Join("..", "testdata", "layouts", "unknown-*.facts.json"))
	if len(facts) == 0 {
		t.Fatal("no unknown-layout fixtures")
	}
	for _, f := range facts {
		out, stderr, code := runLayout(t, f)
		if code != 3 || !strings.Contains(stderr, "unknown ISO layout") || out != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", f, code, out, stderr)
		}
	}
}

// Exit criterion of v2 U3: only lib/analyze.py (the profiles) knows release numbers, code names
// and layer names; every other script reads the layout. Comments and Python docstrings may
// still name releases to explain why.
func TestNoReleaseBranchesOutsideTheProfile(t *testing.T) {
	re := regexp.MustCompile(`\b2[4-9]\.(?:04|10)\b|\b(?:noble|oracular|plucky|questing|resolute)\b|minimal\.standard|minimal\.squashfs|enhanced-secureboot`)
	files, _ := filepath.Glob("*.sh")
	more, _ := filepath.Glob(filepath.Join("lib", "*"))
	for _, f := range append(files, more...) {
		if filepath.Base(f) == "analyze.py" {
			continue
		}
		b, err := Files.ReadFile(filepath.ToSlash(f))
		if err != nil {
			continue // not embedded (tests, caches)
		}
		text := string(b)
		if strings.HasSuffix(f, ".py") {
			// Drop the module docstring.
			if i := strings.Index(text, `"""`); i >= 0 {
				if j := strings.Index(text[i+3:], `"""`); j >= 0 {
					text = text[:i] + text[i+3+j+3:]
				}
			}
		}
		for n, l := range strings.Split(text, "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), "#") {
				continue
			}
			if m := re.FindString(l); m != "" {
				t.Errorf("%s:%d names %q outside the release profile: %s", f, n+1, m, strings.TrimSpace(l))
			}
		}
	}
}
