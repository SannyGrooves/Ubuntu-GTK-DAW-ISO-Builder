package share

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"isobuilder/internal/history"
	"isobuilder/internal/project"
	"isobuilder/internal/windows"
)

var now = time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC)

const svg = `<svg xmlns="http://www.w3.org/2000/svg"/>`

func write(t *testing.T, name, content string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(f, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func sample(t *testing.T) project.Project {
	p := project.New("Studio", "studio", "24.04", now)
	p.Source.ISO, p.OutputDir, p.WorkDir = "/home/sam/u.iso", "/home/sam/out", "/home/sam/work"
	p.Theme.Background, p.Theme.BackgroundFile = "custom", write(t, "Me.PNG", "\x89PNG....")
	p.Theme.IconFolder = "/home/sam/icons"
	p.Theme.IconZip = "/home/sam/unused.zip"
	p.System.Logo, p.System.Language = write(t, "l.svg", svg), "de_DE.UTF-8"
	p.Windows.Installers = []windows.Item{{Name: "Synth", File: "synth.exe", Source: "/home/sam/synth.exe", SHA256: strings.Repeat("a", 64), Size: 1, Kind: "nsis"}}
	p.Audio.Quantum = 512
	return p
}

func export(t *testing.T, p project.Project) string {
	t.Helper()
	var b bytes.Buffer
	left, err := Export(&b, p, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0] != "Synth" {
		t.Errorf("left out: %v", left)
	}
	return write(t, "s.zip", b.String())
}

func TestExportHasNoPathsOfThisComputer(t *testing.T) {
	z, err := zip.OpenReader(export(t, sample(t)))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var names []string
	for _, f := range z.File {
		names = append(names, f.Name)
		if b, _ := read(f, maxJSON); strings.Contains(string(b), "/home/sam") || strings.Contains(string(b), os.TempDir()) || strings.Contains(string(b), "synth.exe") {
			t.Errorf("%s has a path or a Windows file of this computer: %s", f.Name, b)
		}
	}
	if len(names) != 3 {
		t.Errorf("files: %v", names)
	}
}

func TestRoundTrip(t *testing.T) {
	file := export(t, sample(t))
	dir := t.TempDir()
	mine := project.New("Mine", "mine", "26.04", now)
	mine.Source.ISO, mine.OutputDir, mine.Packages.Snapshot = "/isos/mine.iso", "/out", "20260101T000000Z"
	mine.Windows.Programs = []windows.Item{{Name: "Tool", File: "tool.exe", Source: "/x/tool.exe", SHA256: strings.Repeat("b", 64), Size: 1}}
	if err := project.Save(dir, mine, now); err != nil {
		t.Fatal(err)
	}
	got, err := Import(dir, file, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Mine" || got.ID != "mine" || got.Source != mine.Source || got.OutputDir != "/out" || got.Packages.Snapshot != "" {
		t.Errorf("this project's own fields changed: %+v", got)
	}
	if got.Audio.Quantum != 512 || got.System.Language != "de_DE.UTF-8" || len(got.Windows.Installers) != 0 || len(got.Windows.Programs) != 1 {
		t.Errorf("settings: %+v", got)
	}
	for f, want := range map[string]string{got.Theme.BackgroundFile: "\x89PNG....", got.System.Logo: svg} {
		if b, err := os.ReadFile(f); err != nil || string(b) != want || !filepath.IsAbs(f) {
			t.Errorf("%s: %q %v", f, b, err)
		}
	}
	if l, _ := history.List(dir); len(l) != 1 || l[0].Kind != history.BeforeImport {
		t.Errorf("history: %+v", l)
	}
	if saved, _ := project.Load(dir); saved.Audio.Quantum != 512 {
		t.Error("the import was not saved")
	}
}

func TestImportRefusesBadZips(t *testing.T) {
	json := `{"schema":1,"system":{"logo":"files/logo.svg"}}`
	for name, members := range map[string][][2]string{
		"no settings":       {{"files/logo.svg", svg}},
		"path outside":      {{"project.json", json}, {"../logo.svg", svg}},
		"other file":        {{"project.json", json}, {"run.sh", "x"}},
		"twice":             {{"project.json", json}, {"project.json", json}},
		"missing picture":   {{"project.json", json}},
		"not a picture":     {{"project.json", json}, {"files/logo.svg", "MZ"}},
		"path of someone":   {{"project.json", `{"schema":1,"system":{"logo":"/etc/passwd.svg"}}`}, {"files/logo.svg", svg}},
		"damaged settings":  {{"project.json", "{"}},
		"unknown schema":    {{"project.json", `{"schema":99}`}},
		"option not known":  {{"project.json", `{"schema":1,"system":{"language":"xx"}}`}},
		"windows path tour": {{"project.json", json}, {`files\..\..\logo.svg`, svg}},
	} {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for _, m := range members {
			f, _ := z.Create(m[0])
			_, _ = f.Write([]byte(m[1]))
		}
		_ = z.Close()
		dir := t.TempDir()
		if err := project.Save(dir, project.New("Mine", "mine", "24.04", now), now); err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(filepath.Join(dir, project.FileName))
		if _, err := Import(dir, write(t, "bad.zip", b.String()), now); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if after, _ := os.ReadFile(filepath.Join(dir, project.FileName)); !bytes.Equal(before, after) {
			t.Errorf("%s: the project changed", name)
		}
		if f, _ := os.ReadDir(dir); len(f) != 1 {
			t.Errorf("%s: files were left in the project: %v", name, f)
		}
	}
	if _, err := Import(t.TempDir(), "x", now); err == nil {
		t.Error("import without a project accepted")
	}
}
