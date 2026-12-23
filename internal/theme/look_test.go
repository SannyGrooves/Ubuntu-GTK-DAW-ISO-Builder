package theme

import (
	"strings"
	"testing"
)

func resolved(t *testing.T, rel, shell string, edit func(*Options)) (Plan, Options, string) {
	t.Helper()
	pins, err := LoadPins()
	if err != nil {
		t.Fatal(err)
	}
	o := DefaultOptions()
	edit(&o)
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	pl := Resolve(pins, rel, shell, o)
	return pl, o, Override("studio", pl, o)
}

func has(t *testing.T, text string, want ...string) {
	t.Helper()
	for _, w := range want {
		// Ubuntu's own overrides use ':ubuntu' sections, so every line must be there twice.
		if strings.Count(text, w) != 2 {
			t.Errorf("%q is there %d times, want 2", w, strings.Count(text, w))
		}
	}
}

func TestSchemesAreWhole(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range TerminalSchemes() {
		if seen[s.Name] || s.Name == CustomScheme || (s.Mode != "dark" && s.Mode != "light") {
			t.Errorf("%s: name or mode", s.Name)
		}
		seen[s.Name] = true
		if err := (Options{TerminalScheme: CustomScheme, TerminalColors: s.Colors}).validateLook(); err != nil {
			t.Errorf("%s: %v", s.Name, err)
		}
	}
	if len(seen) != 28 {
		t.Errorf("%d schemes", len(seen))
	}
}

func TestLookOverride(t *testing.T) {
	zero := 0
	edit := func(o *Options) {
		o.Font, o.FontSize, o.MonoFont, o.Cursor, o.CursorSize = "Lato", 12, "Hack", "Bibata-Modern-Ice", 32
		o.GlassEffect, o.GlassStrength = true, "strong"
		o.TerminalScheme, o.TerminalOpacity = "Nord", 85
		o.DockApps = []string{"org.gnome.Nautilus.desktop", "latency-checker.desktop"}
	}
	pl, o, text := resolved(t, "24.04", "46", edit)
	has(t, text, "\nfont-name='Lato 12'\n", "monospace-font-name='Hack 11'", "cursor-theme='Bibata-Modern-Ice'", "cursor-size=32",
		"glass-displacement-scale=25.20", "\nmenu-blur-radius=2\n", "background-color='#2e3440'", "use-transparent-background=true",
		"background-transparency-percent=15", "favorite-apps=['org.gnome.Nautilus.desktop', 'latency-checker.desktop']")
	if strings.Contains(text, "Inter") || strings.Contains(text, "Ptyxis") || len(o.lookFiles("studio", "24.04")) != 0 {
		t.Error("wrong font or terminal for 24.04")
	}
	if got := strings.Join(pl.Packages, " "); got != "fonts-lato fonts-hack bibata-cursor-theme gnome-sushi" {
		t.Errorf("packages: %s", got)
	}
	_, o, text = resolved(t, "26.04", "50", func(o *Options) { edit(o); o.GlassOptics, o.GlassBlur = &zero, 9 })
	has(t, text, "glass-displacement-scale=0.00", "\nmenu-blur-radius=9\n", "palette='studio'\nopacity=0.85")
	if strings.Contains(text, "org.gnome.Terminal") {
		t.Error("26.04 has no GNOME Terminal")
	}
	if fs := o.lookFiles("studio", "26.04"); len(fs) != 1 || !strings.Contains(fs[0].Content, "[Dark]\nBackground=#2e3440") || !strings.Contains(fs[0].Content, "Color15=#") {
		t.Errorf("palette file: %+v", fs)
	}
}

// A project from before these options keeps its settings byte for byte.
func TestLookChangesNothingByItself(t *testing.T) {
	_, _, text := resolved(t, "24.04", "46", func(o *Options) { o.GlassEffect = true })
	has(t, text, "font-name='Inter 11'\ndocument-font-name='Inter 11'\nfont-antialiasing='grayscale'\nfont-hinting='slight'\n")
	for _, no := range []string{"monospace", "cursor-size", "displacement", "radius", "Terminal", "favorite-apps"} {
		if strings.Contains(text, no) {
			t.Errorf("%s is set without being chosen", no)
		}
	}
}

func TestLookValidate(t *testing.T) {
	big := 301
	for name, edit := range map[string]func(*Options){
		"font":      func(o *Options) { o.Font = "Comic Sans" },
		"mono":      func(o *Options) { o.MonoFont = "Inter" },
		"cursor":    func(o *Options) { o.Cursor = "../x" },
		"size":      func(o *Options) { o.FontSize = 99 },
		"opacity":   func(o *Options) { o.TerminalOpacity = 10 },
		"strength":  func(o *Options) { o.GlassStrength = "off" },
		"optics":    func(o *Options) { o.GlassOptics = &big },
		"blur":      func(o *Options) { o.GlassBlur = 16 },
		"scheme":    func(o *Options) { o.TerminalScheme = "x" },
		"15 colors": func(o *Options) { o.TerminalScheme, o.TerminalColors = CustomScheme, make([]string, 15) },
		"color":     func(o *Options) { o.TerminalScheme, o.TerminalColors = CustomScheme, strings.Split(strings.Repeat("#1e1e2,", 15)+"x", ",") },
		"dock":      func(o *Options) { o.DockApps = []string{"a'b.desktop"} },
		"twice":     func(o *Options) { o.DockApps = []string{"a.desktop", "a.desktop"} },
	} {
		o := DefaultOptions()
		edit(&o)
		if o.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
