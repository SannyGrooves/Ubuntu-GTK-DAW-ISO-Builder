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
		{"shell 51: WhiteSur shell theme on (experimental, D-027), blur on", "26.10", "51", nil, true, true, true, ""},
		{"shell 52: no native shell theme yet", "26.10", "52", func(o *Options) { o.OmitBlur = true }, false, false, false, ""},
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
	o45 := o
	o45.OmitBlur = true
	pl = Resolve(p, "24.04", "45", o45) // Shell 45: WhiteSur has no Shell theme, so no user-theme name
	if strings.Contains(Override("my-os", pl, o45), "user-theme") {
		t.Error("an override for a Shell without a WhiteSur theme sets the user-theme name (SC3)")
	}
	pl = Resolve(p, "26.10", "51", o)
	if !strings.Contains(Override("my-os", pl, o), "[org.gnome.shell.extensions.user-theme:ubuntu]") {
		t.Error("Shell 51 override lacks the user-theme name although WhiteSur's Shell theme is on")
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

// The glass effect (D-045): opt-in, one pin for every supported Shell, only the glass switched on,
// and the same defaults in the extension's own schema folder, the one GNOME Shell reads.
func TestGlassEffect(t *testing.T) {
	p, _ := LoadPins()
	o := DefaultOptions()
	if hasUUID(Resolve(p, "24.04", "46", o).Extensions, GlassUUID) {
		t.Error("the glass effect must be off by default")
	}
	o.GlassEffect = true
	path := "/usr/share/gnome-shell/extensions/" + GlassUUID + "/schemas/99_my-os.gschema.override"
	for rel, shell := range map[string]string{"24.04": "46", "24.10": "47", "25.04": "48", "25.10": "49", "26.04": "50", "26.10": "51"} {
		pl := Resolve(p, rel, shell, o)
		if !hasUUID(pl.Extensions, GlassUUID) || !contains(pl.ExtraExtensions, GlassUUID) {
			t.Errorf("shell %s: glass not installed and enabled: %+v", shell, pl.Extensions)
		}
		var own string
		for _, f := range Files("my-os", pl, o) {
			if f.Path == path {
				own = f.Content
			}
		}
		system := Override("my-os", pl, o)
		for _, want := range []string{"top-bar-style='pill'", "enable-glass-clock=false", "enable-launcher=false", "blur-my-shell-override=true"} {
			if !strings.Contains(own, want) || strings.Count(system, want) != 2 {
				t.Errorf("shell %s: %q missing from the extension's or the system override", shell, want)
			}
		}
	}
	o.Blur = false
	if c := ExtensionOverride("my-os", GlassUUID, Resolve(p, "24.04", "46", o)); !strings.Contains(c, "blur-my-shell-override=false") {
		t.Errorf("nothing to override with Blur my Shell off: %s", c)
	}
	warned := func(o Options) bool {
		for _, f := range Resolve(p, "24.04", "46", o).Findings {
			if f.ID == "THM-GLASS-DOCK" {
				return true
			}
		}
		return false
	}
	if warned(o) {
		t.Error("dock warning without the magnifying dock")
	}
	o.DockMagnify = true
	if !warned(o) {
		t.Error("no warning that the magnifying dock gets no glass")
	}
}

// The search launcher's shortcut must reach the extension: its own schema has no shortcut.
func TestSearchShortcutReachesExtension(t *testing.T) {
	p, _ := LoadPins()
	c := ExtensionOverride("my-os", SearchLightUUID, Resolve(p, "24.04", "46", DefaultOptions()))
	if !strings.Contains(c, "[org.gnome.shell.extensions.search-light]\nshortcut-search=['<Control>space']") {
		t.Errorf("search launcher override: %q", c)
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
	for _, k := range []string{"blur", "interFont", "filePreview", "glassEffect", "magicLamp", "roundedCorners", "logoMenu", "searchLauncher",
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

// GNOME Shell 47 to 51 (Ubuntu 24.10 to 26.10, D-027): the User Themes package, the add-on rows,
// the Logo Menu pin that matches and the login-screen policy.
func TestShellsFrom47To51(t *testing.T) {
	p, _ := LoadPins()
	o := DefaultOptions()
	cases := []struct {
		rel, shell, userThemes string
		logo                   string // the Logo Menu pin that must be picked ("" = none)
		wsNative               bool
		loginOK                bool
	}{
		{"24.10", "47", "gnome-shell-extension-user-theme", "ext-logo-menu", true, true},
		{"25.04", "48", "gnome-shell-extension-user-theme", "ext-logo-menu", true, true},
		{"25.10", "49", "gnome-shell-extension-user-theme", "ext-logo-menu", true, true},
		{"26.04", "50", "gnome-shell-extension-user-theme", "ext-logo-menu", true, true},
		{"26.10", "51", "gnome-shell-extension-user-theme", "ext-logo-menu-51", true, false},
	}
	for _, c := range cases {
		pl := Resolve(p, c.rel, c.shell, o)
		if pl.UserThemesPkg != c.userThemes {
			t.Errorf("%s: user themes package %q", c.rel, pl.UserThemesPkg)
		}
		if pl.ShellTheme != c.wsNative {
			t.Errorf("%s: WhiteSur shell theme = %v, want %v", c.rel, pl.ShellTheme, c.wsNative)
		}
		var logo string
		for _, e := range pl.Extensions {
			if e.UUID == "logomenu@aryan_k" {
				logo = e.ID
			}
		}
		if logo != c.logo {
			t.Errorf("%s: Logo Menu pin %q, want %q", c.rel, logo, c.logo)
		}
		// The wizard row for the login screen is unavailable exactly where Resolve refuses it.
		var row *Addon
		rows := Addons(p, c.rel, c.shell)
		for i := range rows {
			if rows[i].Key == "loginScreen" {
				row = &rows[i]
			}
		}
		if row == nil || row.Available != (c.wsNative && c.loginOK) {
			t.Errorf("%s: login-screen row %+v", c.rel, row)
		}
		lo := o
		lo.LoginScreen = true
		lf := Resolve(p, c.rel, c.shell, lo).Findings
		hasLoginErr := false
		for _, f := range lf {
			if f.ID == "THM-LOGIN" && f.Severity == "error" {
				hasLoginErr = true
			}
		}
		if hasLoginErr == (c.wsNative && c.loginOK) {
			t.Errorf("%s: login screen requested: THM-LOGIN error = %v", c.rel, hasLoginErr)
		}
	}
	// 24.04 keeps its own package.
	if Resolve(p, "24.04", "46", o).UserThemesPkg != "gnome-shell-extensions" {
		t.Error("24.04 must keep gnome-shell-extensions")
	}
	// Shell 51 builds are flagged: WhiteSur's 48 style is unchecked there.
	found := false
	for _, f := range Resolve(p, "26.10", "51", o).Findings {
		if f.ID == "THM-SHELL-UNCHECKED" {
			found = true
		}
	}
	if !found {
		t.Error("no THM-SHELL-UNCHECKED finding on Shell 51")
	}
}

// Rounded Window Corners, Search Light and Dash2Dock Lite have no pinned release for Shell 51:
// they must be unavailable with a reason, never silently dropped.
func TestShell51LeavesOutUnpinnedAddons(t *testing.T) {
	p, _ := LoadPins()
	left := map[string]bool{}
	for _, r := range Addons(p, "26.10", "51") {
		if !r.Available {
			if r.Reason == "" {
				t.Errorf("%s is unavailable without a reason", r.Key)
			}
			left[r.Key] = true
		}
	}
	for _, want := range []string{"roundedCorners", "searchLauncher", "dockMagnify"} {
		if !left[want] {
			t.Errorf("%s should be unavailable on Shell 51; unavailable: %v", want, left)
		}
	}
}
