package theme

import (
	"strings"
	"testing"
)

func TestPinsValid(t *testing.T) {
	p, err := LoadPins()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"whitesur-theme", "whitesur-icons", "whitesur-cursors", "blur-my-shell"} {
		if _, ok := p.Get(id); !ok {
			t.Errorf("missing pin %s", id)
		}
	}
	if _, err := ParsePins([]byte(`{"schema":1,"components":[{"id":"x","kind":"git","url":"https://x","commit":"main"}]}`)); err == nil {
		t.Fatal("a branch name was accepted as a git pin")
	}
	if _, err := ParsePins([]byte(`{"schema":1,"components":[{"id":"x","kind":"zip","url":"https://x","tag":"v1"}]}`)); err == nil {
		t.Fatal("a zip without sha256 was accepted")
	}
}

func TestFetchNeverBareClone(t *testing.T) {
	p, _ := LoadPins()
	for _, c := range p.Components {
		for _, cmd := range c.FetchCommands("/tmp/x") {
			if strings.Contains(cmd, "clone") || strings.Contains(cmd, " main") || strings.Contains(cmd, "master") {
				t.Errorf("%s: %q", c.ID, cmd)
			}
		}
	}
}

func TestResolveTable(t *testing.T) {
	p, _ := LoadPins()
	cases := []struct {
		name, release, shell     string
		opts                     func(*Options)
		shellTheme, blurOn, blur bool
		errID                    string
	}{
		{"24.04 defaults", "24.04", "46", nil, true, true, true, ""},
		{"24.04 blur off", "24.04", "46", func(o *Options) { o.Blur = false }, true, false, true, ""},
		{"26.04 no native shell theme, blur disabled", "26.04", "50", nil, false, false, true, ""},
		{"unsupported shell for blur", "24.04", "45", nil, false, false, false, "THM-BLUR-SHELL"},
		{"user omits blur", "24.04", "45", func(o *Options) { o.OmitBlur = true }, false, false, false, ""},
		{"login screen not verified", "24.04", "46", func(o *Options) { o.LoginScreen = true }, true, true, true, "THM-LOGIN"},
	}
	for _, c := range cases {
		o := DefaultOptions()
		if c.opts != nil {
			c.opts(&o)
		}
		pl := Resolve(p, c.release, c.shell, o)
		if pl.ShellTheme != c.shellTheme || pl.BlurEnabled != c.blurOn || pl.BlurInstalled != c.blur {
			t.Errorf("%s: got shell=%v blurOn=%v blurInstalled=%v", c.name, pl.ShellTheme, pl.BlurEnabled, pl.BlurInstalled)
		}
		var gotErr string
		for _, f := range pl.Findings {
			if f.Severity == Error {
				gotErr = f.ID
			}
		}
		if gotErr != c.errID {
			t.Errorf("%s: error finding %q, want %q", c.name, gotErr, c.errID)
		}
	}
}

func TestNames(t *testing.T) {
	o := DefaultOptions()
	if n := ThemeNames(o); n.GTK != "WhiteSur-Dark" || n.Icons != "WhiteSur-dark" {
		t.Fatalf("%+v", n)
	}
	o.Opacity, o.Accent, o.Color = "solid", "purple", "light"
	if n := ThemeNames(o); n.GTK != "WhiteSur-Light-solid-purple" || n.Icons != "WhiteSur-purple-light" {
		t.Fatalf("%+v", n)
	}
	o.Accent = "blue"
	if n := ThemeNames(o); n.Icons != "WhiteSur-light" {
		t.Fatalf("blue icons: %+v", n)
	}
}

func TestValidateRejectsVendorNames(t *testing.T) {
	o := DefaultOptions()
	o.NautilusStyle = "mojave"
	if o.Validate() == nil {
		t.Fatal("vendor-named Nautilus style accepted")
	}
	o = DefaultOptions()
	o.ActivitiesIcon = "apple"
	if o.Validate() == nil {
		t.Fatal("vendor logo accepted")
	}
	o = DefaultOptions()
	o.DockIconSize = 65
	if o.Validate() == nil {
		t.Fatal("icon size out of schema range accepted")
	}
}

func TestOverride(t *testing.T) {
	p, _ := LoadPins()
	o := DefaultOptions()
	pl := Resolve(p, "24.04", "46", o)
	s := Override("my-os", pl, o)
	for _, want := range []string{"[org.gnome.desktop.interface]", "[org.gnome.desktop.interface:ubuntu]",
		"gtk-theme='WhiteSur-Dark'", "[org.gnome.shell.extensions.user-theme:ubuntu]", "dock-position='BOTTOM'", EnabledPlaceholder} {
		if !strings.Contains(s, want) {
			t.Errorf("override lacks %q", want)
		}
	}
	pl = Resolve(p, "26.04", "50", o)
	if strings.Contains(Override("my-os", pl, o), "user-theme") {
		t.Error("26.04 override sets the user-theme name (SC3)")
	}
	if got := MergeEnabled([]string{"ubuntu-dock@ubuntu.com", "ding@rastersoft.com"}, []string{UserThemesUUID, "ubuntu-dock@ubuntu.com"}); got !=
		"['ubuntu-dock@ubuntu.com', 'ding@rastersoft.com', '"+UserThemesUUID+"']" {
		t.Errorf("merge: %s", got)
	}
}

func TestInstallArgsNoVendorOptions(t *testing.T) {
	p, _ := LoadPins()
	o := DefaultOptions()
	args := strings.Join(InstallArgs(o, Resolve(p, "24.04", "46", o), "/s"), " ")
	for _, bad := range []string{"-m", "--monterey", "apple"} {
		if strings.Contains(" "+args+" ", " "+bad+" ") {
			t.Errorf("args contain %s: %s", bad, args)
		}
	}
	if !strings.HasSuffix(args, "--shell -i simple -b blank") {
		t.Errorf("--shell must be last: %s", args)
	}
}
