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
		{"26.04 shell theme and blur on (pinned WhiteSur builds Shell 50)", "26.04", "50", nil, true, true, true, ""},
		{"shell 51: no native shell theme yet", "26.04", "51", nil, false, true, true, ""},
		{"unsupported shell for blur", "24.04", "45", nil, false, false, false, "THM-BLUR-SHELL"},
		{"user omits blur", "24.04", "45", func(o *Options) { o.OmitBlur = true }, false, false, false, ""},
		{"login screen without a Shell theme", "24.04", "52", func(o *Options) { o.LoginScreen = true; o.OmitBlur = true }, false, false, false, "THM-LOGIN"},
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
	pl = Resolve(p, "26.04", "51", o)
	if strings.Contains(Override("my-os", pl, o), "user-theme") {
		t.Error("Shell 51 override sets the user-theme name (SC3)")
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

func TestAddons(t *testing.T) {
	p, _ := LoadPins()
	o := DefaultOptions()
	for _, c := range []struct {
		shell  string
		ids    []string
		accent string
	}{
		{"46", []string{"ext-magic-lamp", "ext-logo-menu", "ext-search-light-47", "ext-rounded-corners-46"}, ""},
		{"50", []string{"ext-magic-lamp", "ext-logo-menu", "ext-search-light", "ext-rounded-corners"}, "blue"},
	} {
		pl := Resolve(p, map[string]string{"46": "24.04", "50": "26.04"}[c.shell], c.shell, o)
		var got []string
		for _, e := range pl.Extensions {
			got = append(got, e.ID)
			if !contains(pl.ExtraExtensions, e.UUID) {
				t.Errorf("shell %s: %s not in enabled-extensions", c.shell, e.UUID)
			}
		}
		if strings.Join(got, ",") != strings.Join(c.ids, ",") {
			t.Errorf("shell %s: extensions %v, want %v", c.shell, got, c.ids)
		}
		if pl.AccentColor != c.accent {
			t.Errorf("shell %s: accent %q, want %q", c.shell, pl.AccentColor, c.accent)
		}
		if strings.Join(pl.Packages, ",") != "fonts-inter,gnome-sushi" {
			t.Errorf("shell %s: packages %v", c.shell, pl.Packages)
		}
		s := Override("my-os", pl, o)
		for _, want := range []string{"font-name='Inter 11'", "font-hinting='slight'", "[org.gnome.shell.extensions.search-light:ubuntu]", "shortcut-search=['<Control>space']"} {
			if !strings.Contains(s, want) {
				t.Errorf("shell %s: override lacks %q", c.shell, want)
			}
		}
		if (c.accent != "") != strings.Contains(s, "accent-color=") {
			t.Errorf("shell %s: accent-color key must appear only on Shell 47+", c.shell)
		}
	}
	o.MagicLamp, o.LogoMenu, o.SearchLauncher, o.InterFont, o.FilePreview, o.RoundedCorners = false, false, false, false, false, false
	pl := Resolve(p, "24.04", "46", o)
	if len(pl.Extensions) != 0 || len(pl.Packages) != 0 || strings.Contains(Override("x", pl, o), "Inter") {
		t.Errorf("add-ons off still added: %+v", pl)
	}
	o = DefaultOptions()
	pl = Resolve(p, "24.04", "44", o)
	warned := false
	for _, f := range pl.Findings {
		warned = warned || f.ID == "THM-ADDON-SHELL"
	}
	if !warned {
		t.Error("an add-on with no release for the Shell must give a warning")
	}
}

func TestAccentColor(t *testing.T) {
	for in, want := range map[string]string{"default": "blue", "blue": "blue", "grey": "slate", "purple": "purple", "green": "green"} {
		if got := AccentColor(Options{Accent: in}); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

func TestAddonPageExtras(t *testing.T) {
	p, _ := LoadPins()
	o := DefaultOptions()
	o.LoginScreen, o.DockMagnify, o.GlobalMenu, o.GrubTheme, o.FlatpakTheme = true, true, true, true, true
	pl := Resolve(p, "26.04", "50", o)
	if !pl.LoginScreen || !pl.GrubTheme {
		t.Errorf("login %v grub %v", pl.LoginScreen, pl.GrubTheme)
	}
	for _, f := range pl.Findings {
		if f.Severity == Error {
			t.Errorf("unexpected error finding %s", f.ID)
		}
	}
	if !hasUUID(pl.Extensions, DockMagnifyUUID) || !hasUUID(pl.Extensions, "global-menu@unmade.space") {
		t.Errorf("extensions %+v", pl.Extensions)
	}
	if len(pl.DisabledExtensions) != 1 || pl.DisabledExtensions[0] != UbuntuDockUUID {
		t.Errorf("Ubuntu Dock must be disabled when the magnifying dock is chosen: %v", pl.DisabledExtensions)
	}
	if !contains(pl.Packages, "flatpak") {
		t.Errorf("packages %v", pl.Packages)
	}
	s := Override("my-os", pl, o)
	for _, want := range []string{"disabled-extensions=['ubuntu-dock@ubuntu.com']", "picture-uri='file:///usr/share/backgrounds/my-os/my-os-light.jpg'",
		"picture-uri-dark='file:///usr/share/backgrounds/my-os/my-os-dark.jpg'", "[org.gnome.desktop.screensaver:ubuntu]"} {
		if !strings.Contains(s, want) {
			t.Errorf("override lacks %q", want)
		}
	}
	// The global menu has no release for Shell 46: left out with a warning.
	pl = Resolve(p, "24.04", "46", o)
	if hasUUID(pl.Extensions, "global-menu@unmade.space") {
		t.Error("global menu added on Shell 46")
	}
}

func TestAddonsCatalog(t *testing.T) {
	p, _ := LoadPins()
	keys := map[string]bool{}
	for _, a := range Addons(p, "24.04", "46") {
		keys[a.Key] = a.Available
		if !a.Available && a.Reason == "" {
			t.Errorf("%s is unavailable without a reason", a.Key)
		}
	}
	for _, k := range []string{"blur", "interFont", "filePreview", "magicLamp", "roundedCorners", "logoMenu", "searchLauncher",
		"dockMagnify", "loginScreen", "wallpaper", "firefoxTheme", "grubTheme", "flatpakTheme"} {
		if !keys[k] {
			t.Errorf("%s should be available on 24.04", k)
		}
	}
	for _, k := range []string{"globalMenu", "vendorWallpapers", "bootSplash", "soundTheme", "newerTheme"} {
		if v, ok := keys[k]; !ok || v {
			t.Errorf("%s should be listed and unavailable on 24.04", k)
		}
	}
	for _, a := range Addons(p, "26.04", "50") {
		if a.Key == "globalMenu" && !a.Available {
			t.Error("global menu should be available on Shell 50")
		}
	}
}
