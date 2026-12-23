package recipe

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"isobuilder/internal/project"
)

var update = flag.Bool("update", false, "rewrite the golden files")

const goodSHA = "e7fbb5cc2fe5a4a53e1fb1fd1dd2c9a3bcb2bd8a1e0d8c3a9e0b62a6b3e7c111"

func base(release string) project.Project {
	p := project.New("Studio Desk", "studio-desk", release, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	p.ISOLabel = "Studio Desk 24.04"
	p.Source = project.Source{ISO: "/isos/ubuntu-24.04.5.1-desktop-amd64.iso", SHA256: goodSHA, Release: "24.04", Suite: "noble",
		ShellMajor: "46", PreemptDynamic: true, InstallSources: "list"}
	if release == "26.04" {
		p.ISOLabel = "Studio Desk 26.04"
		p.Source = project.Source{ISO: "/isos/ubuntu-26.04.1-desktop-amd64.iso", SHA256: goodSHA, Release: "26.04", Suite: "resolute",
			ShellMajor: "50", PreemptDynamic: true, InstallSources: "dict"}
	}
	return p
}

func scenarios() map[string]project.Project {
	m := map[string]project.Project{}
	min := base("24.04")
	min.Audio.Enabled = false
	min.Wine.Enabled, min.Wine.Yabridge = false, false
	min.Legacy.Zram = false
	m["minimal-24.04"] = min
	m["defaults-24.04"] = base("24.04")
	full := base("24.04")
	full.Theme.Accent, full.Theme.Opacity, full.Theme.Color = "purple", "solid", "light"
	full.Audio.MitigationsOff = true
	full.Audio.CStateLimit = true
	full.Audio.SMTOff = true
	full.Audio.Quantum = 256
	full.Wine.ILok = true
	full.Legacy.Lean = true
	full.Legacy.RemoveSnaps = []string{"thunderbird"}
	full.UbuntuApps = []project.UbuntuApp{{Name: "ardour"}, {Name: "audacity"}}
	full.GitHubApps = []project.GitHubApp{{Repo: "example/tool", Commit: strings.Repeat("a", 40), Licence: "MIT"}}
	full.ShellSteps = []project.ShellStep{{ID: "hello", Run: "echo hello > /etc/hello"}}
	full.ExtraFiles = []project.ExtraFile{{Path: "/etc/motd.d/studio", Mode: "0644", Content: "Welcome"}}
	full.Redistribute = true
	m["full-24.04"] = full
	m["defaults-26.04"] = base("26.04")
	return m
}

func TestGolden(t *testing.T) {
	for name, p := range scenarios() {
		res, err := Generate(p)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(res.Problems) > 0 {
			t.Fatalf("%s: problems %v", name, res.Problems)
		}
		if err := Validate(res.Recipe); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		b, err := Marshal(res.Recipe)
		if err != nil {
			t.Fatal(err)
		}
		again, _ := Generate(p)
		b2, _ := Marshal(again.Recipe)
		if !bytes.Equal(b, b2) {
			t.Fatalf("%s: generator is not deterministic", name)
		}
		if _, err := Unmarshal(b); err != nil {
			t.Fatalf("%s: round trip: %v", name, err)
		}
		golden := filepath.Join("..", "..", "testdata", "golden", name+".yml")
		if *update {
			os.WriteFile(golden, b, 0o644)
			continue
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatalf("%s: %v (run go test ./internal/recipe -update)", name, err)
		}
		if !bytes.Equal(want, b) {
			t.Errorf("%s: output differs from %s", name, golden)
		}
	}
}

func TestInvalidInputsRejected(t *testing.T) {
	cases := map[string]func(*project.Project){
		"reserved id":        func(p *project.Project) { p.ID = "con" },
		"upper-case id":      func(p *project.Project) { p.ID = "Studio" },
		"long label":         func(p *project.Project) { p.ISOLabel = strings.Repeat("A", 33) },
		"trailing dot label": func(p *project.Project) { p.ISOLabel = "Studio." },
		"bad version":        func(p *project.Project) { p.Version = "1.0" },
		"unverified ISO":     func(p *project.Project) { p.Source.SHA256 = "" },
		"unsupported":        func(p *project.Project) { p.Source.Release = "22.04" },
		"vendor option":      func(p *project.Project) { p.Theme.NautilusStyle = "mojave" },
		"snapshot format":    func(p *project.Project) { p.Packages.Snapshot = "2026-12-20" },
		"snapshot too early": func(p *project.Project) { p.Packages.Snapshot = "20220101T000000Z" },
		"snapshot in future": func(p *project.Project) { p.Packages.Snapshot = "29991231T000000Z" },
		"custom source no key": func(p *project.Project) {
			p.CustomSources = []project.AptSource{{URI: "http://x/", Suite: "noble", Components: []string{"main"}}}
		},
	}
	for name, mut := range cases {
		p := base("24.04")
		mut(&p)
		res, err := Generate(p)
		if err != nil {
			continue
		}
		if Validate(res.Recipe) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// A changed locked line is rejected.
	res, _ := Generate(base("24.04"))
	res.Recipe.Sources[0].Line = strings.Replace(res.Recipe.Sources[0].Line, "archive", "mirror", 1)
	if Validate(res.Recipe) == nil {
		t.Error("changed locked line accepted")
	}
}

func TestGenerateProblems(t *testing.T) {
	p := base("24.04")
	p.Wine.Version = "5.8"
	p.Wine.Yabridge = false
	res, _ := Generate(p)
	if len(res.Problems) == 0 {
		t.Fatal("Wine 5.8 produced no problem (rule 7)")
	}
	p = base("26.04")
	if res, _ := Generate(p); !res.Recipe.Theme.BlurEnabled || !res.Recipe.Theme.ShellTheme {
		t.Fatal("26.04 must enable blur and the Shell theme (pinned WhiteSur builds Shell 50)")
	}
}

func TestWriterRefusesWithoutConfirmation(t *testing.T) {
	d := t.TempDir()
	res, _ := Generate(base("24.04"))
	b, _ := Marshal(res.Recipe)
	if _, err := Write(d, "studio-desk", b, nil); !errors.Is(err, ErrNotConfirmed) {
		t.Fatalf("no token: %v", err)
	}
	tok := Confirm(b)
	changed := append(append([]byte(nil), b...), '#')
	if _, err := Write(d, "studio-desk", changed, &tok); !errors.Is(err, ErrNotConfirmed) {
		t.Fatalf("bytes changed after the gate: %v", err)
	}
	if _, err := os.Stat(filepath.Join(d, "studio-desk", FileName)); !os.IsNotExist(err) {
		t.Fatal("a file reached disk without confirmation")
	}
	path, err := Write(d, "studio-desk", b, &tok)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Write(d, "studio-desk", b, &tok); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatal("no .bak after the second write")
	}
}

func TestThemeStepsAlwaysPresent(t *testing.T) {
	for name, p := range scenarios() {
		res, _ := Generate(p)
		b, _ := Marshal(res.Recipe)
		for _, id := range []string{"whitesur-theme", "whitesur-icons", "whitesur-cursors", "gnome-user-themes", "ubuntu-dock-tuning", "theme-defaults", "theme-skel", "theme-licences"} {
			if !bytes.Contains(b, []byte("id: "+id+"\n")) {
				t.Errorf("%s: no step %s", name, id)
			}
		}
		if bytes.Contains(b, []byte("git clone")) {
			t.Errorf("%s: bare git clone in recipe", name)
		}
	}
}

// Every "Theme addon" choice on for 26.04 (Shell 50): each one adds its pin, step and files.
func TestThemeAddonPageAllOn(t *testing.T) {
	p := base("26.04")
	o := &p.Theme
	o.LoginScreen, o.DockMagnify, o.GlobalMenu, o.FirefoxTheme, o.GrubTheme, o.FlatpakTheme, o.GlassEffect = true, true, true, true, true, true, true
	res, err := Generate(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Problems) > 0 {
		t.Fatalf("problems: %v", res.Problems)
	}
	pins := map[string]Pin{}
	for _, pin := range res.Recipe.Pins {
		pins[pin.ID] = pin
	}
	for _, id := range []string{"ext-rounded-corners", "ext-dash2dock-lite", "ext-global-menu", "ext-liquid-glass", "grub2-themes"} {
		if _, ok := pins[id]; !ok {
			t.Errorf("pin %s missing", id)
		}
	}
	if pins["ext-rounded-corners"].Kind != "vendored" {
		t.Errorf("rounded corners pin kind = %q", pins["ext-rounded-corners"].Kind)
	}
	steps := map[string]bool{}
	for _, s := range res.Recipe.Steps {
		steps[s.ID] = true
	}
	for _, id := range []string{"theme-login-screen", "theme-wallpaper", "theme-firefox", "theme-grub"} {
		if !steps[id] {
			t.Errorf("step %s missing", id)
		}
	}
	files := map[string]bool{}
	for _, f := range res.Overlay {
		files[f.Path] = true
	}
	for _, path := range []string{"/etc/default/grub.d/96-studio-desk-theme.cfg", "/usr/libexec/studio-desk/firefox-theme",
		"/usr/libexec/studio-desk/flatpak-theme", "/usr/share/gnome-background-properties/studio-desk-wallpapers.xml"} {
		if !files[path] {
			t.Errorf("overlay file %s missing", path)
		}
	}
	if got := res.Recipe.Theme.DisabledExtensions; len(got) != 1 || got[0] != "ubuntu-dock@ubuntu.com" {
		t.Errorf("disabled extensions = %v", got)
	}
	if !contains(res.Recipe.Theme.AddonPackages, "flatpak") {
		t.Errorf("flatpak package missing: %v", res.Recipe.Theme.AddonPackages)
	}
	// Off by default: none of the optional pins are fetched.
	def, _ := Generate(base("26.04"))
	for _, pin := range def.Recipe.Pins {
		if pin.ID == "grub2-themes" || pin.ID == "ext-global-menu" || pin.ID == "ext-dash2dock-lite" || pin.ID == "ext-liquid-glass" {
			t.Errorf("pin %s present with the add-on off", pin.ID)
		}
	}
}

func contains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func TestSnapshotInRecipe(t *testing.T) {
	p := base("24.04")
	p.Packages.Snapshot = "20261220T093000Z"
	res, err := Generate(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(res.Recipe); err != nil {
		t.Fatal(err)
	}
	if res.Recipe.Packages.SnapshotURL != "https://snapshot.ubuntu.com/ubuntu/20261220T093000Z" {
		t.Fatalf("snapshot url %q", res.Recipe.Packages.SnapshotURL)
	}
	b, err := Marshal(res.Recipe)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "snapshot: 20261220T093000Z") {
		t.Fatal("snapshot not shown in the recipe")
	}
	// The locked apt lines stay Ubuntu's own: the snapshot is for the build only.
	if !strings.Contains(res.Recipe.Sources[0].Line, "http://archive.ubuntu.com/ubuntu/") {
		t.Fatal("locked line changed")
	}
}

// TestWineSelect: yabridge's WINELOADER picks Wine 9.4 for plugins in the iLok prefix only.
func TestWineSelect(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs /bin/sh")
	}
	script := strings.Replace(WineSelectScript, `exec "$w" "$@"`, `echo "$w $* ${WINELOADER:-unset}"`, 1)
	run := func(prefix string) string {
		c := exec.Command("/bin/sh", "-c", script, "wine-select", "yabridge-host.exe")
		c.Env = []string{"HOME=/home/u", "WINELOADER=/usr/libexec/x/wine-select"}
		if prefix != "" {
			c.Env = append(c.Env, "WINEPREFIX="+prefix)
		}
		out, err := c.Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	for prefix, want := range map[string]string{
		"/home/u/.wine-ilok":  "/opt/wine-9.4/bin/wine yabridge-host.exe unset",
		"/home/u/.wine-ilok/": "/opt/wine-9.4/bin/wine yabridge-host.exe unset",
		"/home/u/.wine":       "/usr/bin/wine yabridge-host.exe unset",
		"":                    "/usr/bin/wine yabridge-host.exe unset",
		"/home/u/.wine-ilok2": "/usr/bin/wine yabridge-host.exe unset",
	} {
		if got := run(prefix); got != want {
			t.Errorf("WINEPREFIX=%q: %q, want %q", prefix, got, want)
		}
	}
}

// TestILokYabridgeFiles: with yabridge, iLok adds the selector and hands the iLok prefix's plugin
// folders to yabridge; without it, only the iLok files.
func TestILokYabridgeFiles(t *testing.T) {
	paths := func(y bool) string {
		var ps []string
		for _, f := range ilokFiles("os", y) {
			ps = append(ps, f.Path)
		}
		return strings.Join(ps, " ")
	}
	if p := paths(true); !strings.Contains(p, "/usr/libexec/os/wine-select") || !strings.Contains(p, "/etc/environment.d/90-os-yabridge-ilok.conf") {
		t.Fatal(p)
	}
	if p := paths(false); strings.Contains(p, "wine-select") || !strings.Contains(p, "/usr/bin/wine-ilok") {
		t.Fatal(p)
	}
	if !strings.Contains(ILokScript("os", true), "yabridgectl add") || strings.Contains(ILokScript("os", false), "yabridgectl") {
		t.Fatal("only the yabridge variant registers the iLok plugin folders")
	}
}
