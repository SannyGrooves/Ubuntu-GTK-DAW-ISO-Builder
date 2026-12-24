package windows

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func write(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

var samples = map[string]string{
	"nsis":          "MZ....\xef\xbe\xad\xdeNullsoftInst",
	"inno":          "MZ....Inno Setup Setup Data (6.2)",
	"burn":          "MZ.....wixburn",
	"advanced":      "MZ...." + string(wide("Advanced Installer")),
	"installshield": "MZ....InstallShield",
	"other":         "MZ....",
	"msi":           "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1....",
}

func TestInspect(t *testing.T) {
	it, err := Inspect(write(t, "Surge_XT-1.3.4 (é)-Setup.EXE", samples["inno"]))
	if err != nil {
		t.Fatal(err)
	}
	if it.Kind != "inno" || it.File != "Surge_XT-1.3.4 (_)-Setup.exe" || it.Name != "Surge XT 1.3.4 (é)" || len(it.SHA256) != 64 || it.Size != int64(len(samples["inno"])) {
		t.Fatalf("%+v", it)
	}
	if err := (Options{Installers: []Item{it}}).Validate(); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"a.exe": "#!/bin/sh", "b.txt": "MZ", "c.exe": samples["msi"]} {
		if _, err := Inspect(write(t, name, content)); !errors.Is(err, ErrNotWindows) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The builder and the image must agree about what made an installer.
func TestKindsMatchTheImage(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("not run: no python3 on this machine")
	}
	dir, _ := filepath.Abs(filepath.Join("..", "..", "engine", "windows"))
	for want, content := range samples {
		f := write(t, "x.exe", content)
		got, err := Kind(strings.NewReader(content))
		if err != nil || got != want {
			t.Errorf("Go: %q, %v, want %s", got, err, want)
		}
		cmd := exec.Command(py, "-c", "import sys; sys.path.insert(0, sys.argv[1]); import kinds; print(kinds.kind(sys.argv[2]))", dir, f)
		cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
		out, err := cmd.Output()
		if err != nil || strings.TrimSpace(string(out)) != want {
			t.Errorf("Python: %q, %v, want %s", out, err, want)
		}
	}
	if runtime.GOOS == "windows" {
		return // plugins.py runs in the image and needs Linux's fcntl; the Linux test run compares the parts
	}
	cmd := exec.Command(py, "-c", "import sys; sys.path.insert(0, sys.argv[1]); import plugins; print(' '.join(plugins.PARTS), plugins.IMAGE)", dir)
	cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
	out, _ := cmd.Output()
	want := ""
	for _, p := range Parts {
		want += p.ID + " "
	}
	if got := strings.TrimSpace(string(out)); got != want+ImageDir {
		t.Errorf("parts in the image: %q, want %q", got, want+ImageDir)
	}
}

func TestValidateAndFiles(t *testing.T) {
	ok := Item{Name: "Synth", File: "synth.exe", Source: "/x/synth.exe", SHA256: strings.Repeat("a", 64), Size: 5, Kind: "inno"}
	with := func(f func(*Item)) Options { it := ok; f(&it); return Options{Installers: []Item{it}} }
	for name, o := range map[string]Options{
		"part":       {Parts: []string{"dotnet48"}},
		"part twice": {Parts: []string{"dxvk", "dxvk"}},
		"path":       with(func(i *Item) { i.File = "../synth.exe" }),
		"quote":      with(func(i *Item) { i.File = `a".exe` }),
		"ending":     with(func(i *Item) { i.File = "synth.sh" }),
		"hash":       with(func(i *Item) { i.SHA256 = "" }),
		"newline":    with(func(i *Item) { i.Name = "a\nExec=x" }),
		"switches":   with(func(i *Item) { i.Switches = "/S\n" }),
		"kind":       with(func(i *Item) { i.Kind = "?" }),
		"same name":  {Installers: []Item{ok, ok}},
		"msi program": {Programs: []Item{func() Item {
			i := ok
			i.File = "a.msi"
			return i
		}()}},
	} {
		if o.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if len((Options{}).Files("studio")) != 0 {
		t.Fatal("files without Windows software")
	}
	o := Options{Installers: []Item{ok}, Programs: []Item{{Name: "My Tool", File: "My Tool.exe"}}}
	paths := func(o Options) string {
		var l []string
		for _, f := range o.Files("studio") {
			l = append(l, f.Path+"="+f.Content)
		}
		return strings.Join(l, "\n")
	}
	if got := paths(o); strings.Contains(got, "autostart") || !strings.Contains(got, `Exec=wine "/usr/share/windows-programs/programs/My Tool.exe"`) ||
		!strings.Contains(got, "/usr/share/applications/studio-windows-my-tool-exe.desktop") {
		t.Fatal(got)
	}
	o.Parts = []string{"dxvk"}
	if !strings.Contains(paths(o), "/etc/xdg/autostart/studio-windows-plugins.desktop") {
		t.Fatal("no first-start entry for Windows parts")
	}
	o.Installers[0].Kind, o.Installers[0].FirstStart = "other", true
	if len(o.NeedsQuestions()) != 1 {
		t.Fatal("an installer of unknown kind cannot run by itself")
	}
}
