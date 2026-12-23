package theme

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"isobuilder/internal/overlay"
	"isobuilder/internal/release"
)

// The look choices taken over from Nix-DAW-OS (D-048): fonts, cursors, terminal colours, the glass
// effect's strength and the programs in the dock. Every font and cursor package below is in both
// LTS archives; family and theme names were read from the installed packages (24.04 and 26.04,
// 2026-12-23). An empty or zero option leaves the image as it was before the option existed.

// Pick is a dropdown entry that may need a package from the Ubuntu archive.
type Pick struct {
	Value   string `json:"value"`
	Label   string `json:"label"`
	Package string `json:"package,omitempty"`
}

// Fonts for the interface. "Inter" is also the add-on inter_font, which sets the same font.
var Fonts = []Pick{
	{"Inter", "Inter", "fonts-inter"}, {"Ubuntu Sans", "Ubuntu Sans", "fonts-ubuntu"}, {"Cantarell", "Cantarell", "fonts-cantarell"},
	{"Atkinson Hyperlegible", "Atkinson Hyperlegible (easy to read)", "fonts-atkinson-hyperlegible"},
	{"DejaVu Sans", "DejaVu Sans", "fonts-dejavu-core"}, {"Lato", "Lato", "fonts-lato"}, {"Noto Sans", "Noto Sans", "fonts-noto-core"},
	{"Open Sans", "Open Sans", "fonts-open-sans"}, {"Roboto", "Roboto", "fonts-roboto-unhinted"},
}

// MonoFonts for the terminal and text editors.
var MonoFonts = []Pick{
	{"Ubuntu Sans Mono", "Ubuntu Sans Mono", "fonts-ubuntu"}, {"Cascadia Code", "Cascadia Code", "fonts-cascadia-code"},
	{"DejaVu Sans Mono", "DejaVu Sans Mono", "fonts-dejavu-mono"}, {"Fira Code", "Fira Code", "fonts-firacode"},
	{"Hack", "Hack", "fonts-hack"}, {"JetBrains Mono", "JetBrains Mono", "fonts-jetbrains-mono"},
}

// Cursors: the WhiteSur cursors are always installed; the others come from the archive.
var Cursors = []Pick{
	{"WhiteSur-cursors", "WhiteSur", ""}, {"Adwaita", "Adwaita (GNOME)", "adwaita-icon-theme"}, {"Yaru", "Yaru (Ubuntu)", "yaru-theme-icon"},
	{"Bibata-Modern-Classic", "Bibata, black", "bibata-cursor-theme"}, {"Bibata-Modern-Ice", "Bibata, white", "bibata-cursor-theme"},
	{"breeze_cursors", "Breeze", "breeze-cursor-theme"}, {"phinger-cursors", "Phinger, dark", "phinger-cursor-theme"},
	{"phinger-cursors-light", "Phinger, light", "phinger-cursor-theme"}, {"DMZ-White", "DMZ, white", "dmz-cursor-theme"}, {"DMZ-Black", "DMZ, black", "dmz-cursor-theme"},
}

// GlassStrength is one of these, or "" for the extension's own defaults.
type GlassStrength struct {
	ID     string `json:"id"`
	Optics int    `json:"optics"` // per cent of the extension's own refraction
	Blur   int    `json:"blur"`   // blur radius
}

// GlassStrengths are Nix-DAW-OS's three steps.
var GlassStrengths = []GlassStrength{{"subtle", 100, 4}, {"standard", 160, 3}, {"strong", 240, 2}}

// Scheme is a terminal colour scheme: 16 colours in base16 order, base00 to base0F.
type Scheme struct {
	Name   string   `json:"name"`
	Mode   string   `json:"mode"`
	Colors []string `json:"colors"`
}

// CustomScheme is the terminal_scheme that uses the user's own terminal_colors.
const CustomScheme = "custom"

// schemes.json: DAW-OS's own two schemes, and 26 of github.com/tinted-theming/schemes (MIT).
//
//go:embed schemes.json
var schemesJSON []byte

// TerminalSchemes lists the schemes in page order.
func TerminalSchemes() []Scheme {
	var s []Scheme
	if err := json.Unmarshal(schemesJSON, &s); err != nil {
		panic("schemes.json: " + err.Error()) // embedded, and covered by a test
	}
	return s
}

var (
	colorRe   = regexp.MustCompile(`^[0-9a-f]{6}$`)
	desktopRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,120}\.desktop$`)
)

func find(l []Pick, v string) (Pick, bool) {
	for _, p := range l {
		if p.Value == v {
			return p, true
		}
	}
	return Pick{}, false
}

func (o Options) validateLook() error {
	pick := func(field, v string, l []Pick) error {
		if _, ok := find(l, v); v != "" && !ok {
			return fmt.Errorf("theme.%s: %q is not offered", field, v)
		}
		return nil
	}
	number := func(field string, v, low, high int) error {
		if v != 0 && (v < low || v > high) {
			return fmt.Errorf("theme.%s: %d is outside %d to %d", field, v, low, high)
		}
		return nil
	}
	for _, err := range []error{
		pick("font", o.Font, Fonts), pick("mono_font", o.MonoFont, MonoFonts), pick("cursor", o.Cursor, Cursors),
		number("font_size", o.FontSize, 8, 20), number("mono_size", o.MonoSize, 8, 24), number("cursor_size", o.CursorSize, 16, 64),
		number("terminal_opacity", o.TerminalOpacity, 40, 100), number("glass_blur", o.GlassBlur, 1, 15),
	} {
		if err != nil {
			return err
		}
	}
	if o.GlassOptics != nil && (*o.GlassOptics < 0 || *o.GlassOptics > 300) {
		return fmt.Errorf("theme.glass_optics: %d is outside 0 to 300", *o.GlassOptics)
	}
	if _, ok := o.glassStrength(); o.GlassStrength != "" && !ok {
		return fmt.Errorf("theme.glass_strength: %q is not subtle, standard or strong", o.GlassStrength)
	}
	if o.TerminalScheme != "" && o.terminalColors() == nil {
		return fmt.Errorf("theme.terminal_scheme: %q is not a known scheme", o.TerminalScheme)
	}
	if o.TerminalScheme == CustomScheme {
		if len(o.TerminalColors) != 16 {
			return fmt.Errorf("theme.terminal_colors: %d colours, want 16 (base00 to base0F)", len(o.TerminalColors))
		}
		for _, c := range o.TerminalColors {
			if !colorRe.MatchString(c) {
				return fmt.Errorf("theme.terminal_colors: %q is not a colour like 1e1e2e", c)
			}
		}
	}
	if o.GrubBackground != "" && pictureExt(o.GrubBackground) == "" {
		return fmt.Errorf("theme.grub_background: use a JPG or PNG picture")
	}
	seen := map[string]bool{}
	for _, a := range o.DockApps {
		if !desktopRe.MatchString(a) || seen[a] {
			return fmt.Errorf("theme.dock_apps: %q is not a program's .desktop file name, or is listed twice", a)
		}
		seen[a] = true
	}
	return nil
}

// interfaceFont is the chosen font: font, or Inter through the older add-on.
func (o Options) interfaceFont() string {
	if o.Font == "" && o.InterFont {
		return "Inter"
	}
	return o.Font
}

// lookPackages are the archive packages of the chosen fonts and cursor.
func (o Options) lookPackages() []string {
	var out []string
	for _, c := range []struct {
		l []Pick
		v string
	}{{Fonts, o.interfaceFont()}, {MonoFonts, o.MonoFont}, {Cursors, o.Cursor}} {
		if p, _ := find(c.l, c.v); p.Package != "" && !contains(out, p.Package) {
			out = append(out, p.Package)
		}
	}
	return out
}

func orDefault(v, def int) int {
	if v == 0 {
		return def
	}
	return v
}

// interfaceKeys are the org.gnome.desktop.interface lines for fonts and cursor size.
func (o Options) interfaceKeys() string {
	var b strings.Builder
	if f := o.interfaceFont(); f != "" {
		// Inter 4.0 from fonts-inter registers the family "Inter". Keys exist since GNOME 41.
		n := orDefault(o.FontSize, 11)
		fmt.Fprintf(&b, "font-name='%s %d'\ndocument-font-name='%s %d'\nfont-antialiasing='grayscale'\nfont-hinting='slight'\n", f, n, f, n)
	} else if o.FontSize != 0 {
		fmt.Fprintf(&b, "font-name='Ubuntu Sans %d'\ndocument-font-name='Ubuntu Sans %d'\n", o.FontSize, o.FontSize)
	}
	if o.MonoFont != "" || o.MonoSize != 0 {
		f := o.MonoFont
		if f == "" {
			f = "Ubuntu Sans Mono"
		}
		fmt.Fprintf(&b, "monospace-font-name='%s %d'\n", f, orDefault(o.MonoSize, 11))
	}
	if o.CursorSize != 0 {
		fmt.Fprintf(&b, "cursor-size=%d\n", o.CursorSize)
	}
	return b.String()
}

func (o Options) glassStrength() (GlassStrength, bool) {
	for _, g := range GlassStrengths {
		if g.ID == o.GlassStrength {
			return g, true
		}
	}
	return GlassStrength{}, false
}

// glassSurfaces have a blur radius of their own in the extension's settings; the desktop clock,
// widgets and launcher it also has stay off.
var glassSurfaces = []string{"top-bar", "dock", "menu", "panel-menu", "notification", "quick-settings", "osd", "desktop-menu"}

// glassKeys sets how strongly the glass bends and blurs what is behind it. The shader multiplies
// its offset by glass-displacement-scale (default 10.5), so 200 per cent is twice as strong.
func (o Options) glassKeys() string {
	g, ok := o.glassStrength()
	optics, blur := g.Optics, g.Blur
	if o.GlassOptics != nil {
		optics = *o.GlassOptics
	}
	if o.GlassBlur != 0 {
		blur = o.GlassBlur
	}
	var b strings.Builder
	if ok || o.GlassOptics != nil {
		fmt.Fprintf(&b, "glass-displacement-scale=%.2f\n", 10.5*float64(optics)/100)
	}
	if blur != 0 {
		for _, s := range glassSurfaces {
			fmt.Fprintf(&b, "%s-blur-radius=%d\n", s, blur)
		}
	}
	return b.String()
}

func (o Options) terminalColors() []string {
	if o.TerminalScheme == CustomScheme {
		return append([]string{}, o.TerminalColors...)
	}
	for _, s := range TerminalSchemes() {
		if s.Name == o.TerminalScheme {
			return s.Colors
		}
	}
	return nil
}

// ansi are the terminal's 16 colours as positions in a base16 scheme.
var ansi = []int{0x00, 0x08, 0x0B, 0x0A, 0x0D, 0x0E, 0x0C, 0x05, 0x03, 0x08, 0x0B, 0x0A, 0x0D, 0x0E, 0x0C, 0x07}

func ansiColors(base16 []string) []string {
	var out []string
	for _, i := range ansi {
		out = append(out, "#"+base16[i])
	}
	return out
}

// terminalKeys is the override section of the release's own terminal: Ptyxis from 25.10, GNOME
// Terminal before. glib-compile-schemas --strict refuses a schema the image lacks.
func (o Options) terminalKeys(osID, rel, sec string) string {
	colors := o.terminalColors()
	if len(colors) != 16 && o.TerminalOpacity == 0 {
		return ""
	}
	var b strings.Builder
	if release.Ptyxis(rel) {
		fmt.Fprintf(&b, "\n[org.gnome.Ptyxis.Profile%s]\n", sec)
		if len(colors) == 16 {
			fmt.Fprintf(&b, "palette='%s'\n", osID)
		}
		if o.TerminalOpacity != 0 {
			fmt.Fprintf(&b, "opacity=%.2f\n", float64(o.TerminalOpacity)/100)
		}
		return b.String()
	}
	fmt.Fprintf(&b, "\n[org.gnome.Terminal.Legacy.Profile%s]\n", sec)
	if len(colors) == 16 {
		fmt.Fprintf(&b, "use-theme-colors=false\nbackground-color='#%s'\nforeground-color='#%s'\npalette=['%s']\n",
			colors[0], colors[5], strings.Join(ansiColors(colors), "', '"))
	}
	if o.TerminalOpacity != 0 {
		fmt.Fprintf(&b, "use-theme-transparency=false\nuse-transparent-background=%t\nbackground-transparency-percent=%d\n",
			o.TerminalOpacity < 100, 100-o.TerminalOpacity)
	}
	return b.String()
}

// lookFiles is the colour scheme as a palette file, for the terminal that reads one.
func (o Options) lookFiles(osID, rel string) overlay.Set {
	var s overlay.Set
	colors := o.terminalColors()
	if len(colors) != 16 || !release.Ptyxis(rel) {
		return s
	}
	var b strings.Builder
	name := o.TerminalScheme
	if name == CustomScheme {
		name = "My colours"
	}
	fmt.Fprintf(&b, "[Palette]\nName=%s\n", name)
	// The same colours for both, or the terminal would change them with the light and dark style.
	for _, sec := range []string{"Light", "Dark"} {
		fmt.Fprintf(&b, "\n[%s]\nBackground=#%s\nForeground=#%s\nCursor=#%s\n", sec, colors[0], colors[5], colors[5])
		for i, c := range ansiColors(colors) {
			fmt.Fprintf(&b, "Color%d=%s\n", i, c)
		}
	}
	s.Add(overlay.File{Path: "/etc/skel/.local/share/org.gnome.Ptyxis/palettes/" + osID + ".palette", Feature: "THM-TERMINAL", Source: "Ptyxis", Content: b.String()})
	return s
}

// DockChoice is a program the wizard offers for the dock.
type DockChoice struct {
	ID    string `json:"id"` // .desktop file name
	Label string `json:"label"`
}

// DockChoices are the usual programs of a release; the user can type any other .desktop name.
// GNOME leaves out a program that is not installed.
func DockChoices(rel string) []DockChoice {
	term := DockChoice{"org.gnome.Terminal.desktop", "Terminal"}
	if release.Ptyxis(rel) {
		term = DockChoice{"org.gnome.Ptyxis.desktop", "Terminal"}
	}
	return []DockChoice{{"org.gnome.Nautilus.desktop", "Files"}, {"firefox_firefox.desktop", "Firefox"}, term,
		{"snap-store_snap-store.desktop", "App Center"}, {"org.gnome.Settings.desktop", "Settings"}, {"org.gnome.TextEditor.desktop", "Text Editor"},
		{"org.gnome.Calculator.desktop", "Calculator"}, {"latency-checker.desktop", "Latency Checker"}, {"windows-plugins.desktop", "Install Windows plug-ins"}}
}
