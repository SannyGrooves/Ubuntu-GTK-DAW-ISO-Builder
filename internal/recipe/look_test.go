package recipe

import (
	"strings"
	"testing"
	"time"

	"isobuilder/internal/project"
	"isobuilder/internal/theme"
)

// TestBackgroundAndIconPack: the two page 6 choices decide the icon theme, the download pin and
// where the picture lands (D-028).
func TestBackgroundAndIconPack(t *testing.T) {
	gen := func(edit func(o *theme.Options)) Recipe {
		p := project.New("T", "t-os", "24.04", time.Unix(0, 0))
		p.ISOLabel = "T"
		p.Source = project.Source{SHA256: strings.Repeat("a", 64), Release: "24.04", Suite: "noble", ShellMajor: "46"}
		edit(&p.Theme)
		res, err := Generate(p)
		if err != nil {
			t.Fatal(err)
		}
		return res.Recipe
	}
	pinned := func(r Recipe) bool {
		for _, pin := range r.Pins {
			if pin.ID == theme.Icons27Pin {
				return pin.Commit == theme.Icons27Commit
			}
		}
		return false
	}
	for _, c := range []struct {
		name, icons string
		pin         bool
		edit        func(o *theme.Options)
	}{
		{"default", "t-os-icons27", true, func(*theme.Options) {}},
		{"saved before the option", "t-os-icons27", true, func(o *theme.Options) { o.IconPack, o.Background = "", "" }},
		{"own folder", "t-os-icons27", false, func(o *theme.Options) { o.IconFolder = `C:\icons` }},
		{"whitesur", "WhiteSur-dark", false, func(o *theme.Options) { o.IconPack = theme.IconsWhiteSur }},
		{"yaru", "Yaru-dark", false, func(o *theme.Options) { o.IconPack = theme.IconsYaru }},
		{"yaru light", "Yaru", false, func(o *theme.Options) { o.IconPack, o.Color = theme.IconsYaru, "light" }},
	} {
		r := gen(c.edit)
		if r.Theme.IconTheme != c.icons || pinned(r) != c.pin {
			t.Errorf("%s: icon theme %q, pin %v; want %q, %v", c.name, r.Theme.IconTheme, pinned(r), c.icons, c.pin)
		}
	}

	custom := theme.DefaultOptions()
	custom.Background, custom.BackgroundFile = theme.BackgroundCustom, `C:\Pictures\A.PNG`
	if got := custom.WallpaperPath("t-os", "dark"); got != "/usr/share/backgrounds/t-os/t-os-dark.png" {
		t.Errorf("custom picture path %q", got)
	}
	custom.BackgroundFile = "/home/me/a.gif"
	if custom.CustomExt() != "" {
		t.Error("a GIF is accepted")
	}
	for _, edit := range []func(o *theme.Options){
		func(o *theme.Options) { o.IconPack = "other" },
		func(o *theme.Options) { o.Background = "other" },
	} {
		o := theme.DefaultOptions()
		edit(&o)
		if o.Validate() == nil {
			t.Errorf("accepted %q / %q", o.IconPack, o.Background)
		}
	}
}
