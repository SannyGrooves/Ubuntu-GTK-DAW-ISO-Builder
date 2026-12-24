// Package theme holds the theme-stack pins, the options the wizard may offer for the pinned
// WhiteSur release, the version matching against the image's GNOME Shell (SC3, SC4, S19), and
// the generated GSettings vendor override (S20). Brief section 7.
package theme

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"isobuilder/internal/release"
)

//go:embed pins.json
var pinsJSON []byte

// Component is one pinned input.
type Component struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	SourceID          string   `json:"source_id"`
	Kind              string   `json:"kind"` // "git" or "zip"
	URL               string   `json:"url"`
	Tag               string   `json:"tag,omitempty"`
	Commit            string   `json:"commit,omitempty"`
	SHA256            string   `json:"sha256,omitempty"`
	Licence           string   `json:"licence"`
	LicenceFiles      []string `json:"licence_files,omitempty"`
	UUID              string   `json:"uuid,omitempty"`
	ShellVersions     []string `json:"shell_versions,omitempty"`
	NativeShellMajors []string `json:"native_shell_majors,omitempty"`
	// Option names the Options field that turns a GNOME Shell extension pin on ("magicLamp",
	// "logoMenu", "searchLauncher"). Several pins may share an option and a UUID: Resolve picks
	// the one whose shell_versions list the image's Shell.
	Option string `json:"option,omitempty"`
	// Subdir is the extension's folder inside the source when it is not the top level.
	Subdir string `json:"subdir,omitempty"`
}

// Pins is the versioned pins file.
type Pins struct {
	Schema     int         `json:"schema"`
	Read       string      `json:"read"`
	Components []Component `json:"components"`
}

var hex40 = regexp.MustCompile(`^[0-9a-f]{40}$`)
var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

// LoadPins parses the embedded pins file and checks every pin (rule 4).
func LoadPins() (Pins, error) { return ParsePins(pinsJSON) }

// ParsePins parses and validates a pins file.
func ParsePins(b []byte) (Pins, error) {
	var p Pins
	if err := json.Unmarshal(b, &p); err != nil {
		return p, err
	}
	if p.Schema != 1 {
		return p, fmt.Errorf("pins schema %d is not supported", p.Schema)
	}
	for _, c := range p.Components {
		switch c.Kind {
		case "git":
			if !hex40.MatchString(c.Commit) {
				return p, fmt.Errorf("%s: a git pin needs the full 40-hex commit SHA (D-004)", c.ID)
			}
		case "zip":
			if !hex64.MatchString(c.SHA256) || c.Tag == "" {
				return p, fmt.Errorf("%s: a zip pin needs a release tag and a sha256", c.ID)
			}
		case "vendored":
			// Built from a pinned upstream commit by scripts/vendor/ and shipped in engine/vendor/<id>.zip.
			if !hex64.MatchString(c.SHA256) || !hex40.MatchString(c.Commit) {
				return p, fmt.Errorf("%s: a vendored pin needs the upstream commit and the zip's sha256", c.ID)
			}
		default:
			return p, fmt.Errorf("%s: unknown kind %q", c.ID, c.Kind)
		}
		if !strings.HasPrefix(c.URL, "https://") {
			return p, fmt.Errorf("%s: URL must be https", c.ID)
		}
	}
	return p, nil
}

// Get returns the component with id.
func (p Pins) Get(id string) (Component, bool) {
	for _, c := range p.Components {
		if c.ID == id {
			return c, true
		}
	}
	return Component{}, false
}

// FetchCommands returns the shell commands that fetch a git pin into dir (S21): init, fetch the
// exact commit, check out FETCH_HEAD. Never a bare clone of a branch (section 7).
func (c Component) FetchCommands(dir string) []string {
	if c.Kind != "git" {
		return nil
	}
	return []string{
		"git init -q " + dir,
		"git -C " + dir + " fetch -q --depth=1 " + c.URL + " " + c.Commit,
		"git -C " + dir + " checkout -q FETCH_HEAD",
	}
}

// Option values offered for the pinned WhiteSur release. Read from install.sh and
// libs/lib-core.sh at the pinned commit (S16, 2026-12-13). Values named after another vendor's
// OS releases or logos are not offered (rule 10): the "monterey" style, the "mojave" Nautilus
// style and the vendor-logo Activities icon.
var (
	Colors          = []string{"dark", "light"}
	Accents         = []string{"default", "blue", "purple", "pink", "red", "orange", "yellow", "green", "grey"}
	Opacities       = []string{"normal", "solid"}
	Schemes         = []string{"standard", "nord"}
	NautilusStyles  = []string{"stable", "normal", "glassy", "right"}
	ActivitiesIcons = []string{"simple", "gnome", "ubuntu", "tux"}
	DockPositions   = []string{"BOTTOM", "LEFT", "RIGHT"}
)

// Options are the user's theme choices (page 6, add-ons on page 7 "Theme addon").
type Options struct {
	Color          string `yaml:"color" json:"color"`
	Accent         string `yaml:"accent" json:"accent"`
	Opacity        string `yaml:"opacity" json:"opacity"`
	Scheme         string `yaml:"scheme" json:"scheme"`
	NautilusStyle  string `yaml:"nautilus_style" json:"nautilusStyle"`
	ActivitiesIcon string `yaml:"activities_icon" json:"activitiesIcon"`
	Libadwaita     bool   `yaml:"libadwaita" json:"libadwaita"`
	Blur           bool   `yaml:"blur" json:"blur"`
	// OmitBlur is the user's explicit choice when no Blur my Shell release supports the
	// image's Shell (section 7, Failure). It is never set automatically.
	OmitBlur        bool   `yaml:"omit_blur,omitempty" json:"omitBlur"`
	LoginScreen     bool   `yaml:"login_screen" json:"loginScreen"`
	DockPosition    string `yaml:"dock_position" json:"dockPosition"`
	DockIconSize    int    `yaml:"dock_icon_size" json:"dockIconSize"`
	DockIntellihide bool   `yaml:"dock_intellihide" json:"dockIntellihide"`
	// Add-ons (docs/whitesur-addons-report.md). InterFont installs Inter from the Ubuntu archive,
	// makes it the interface font and sets greyscale antialiasing with slight hinting.
	InterFont bool `yaml:"inter_font" json:"interFont"`
	// FilePreview installs GNOME Sushi: the space bar previews a file in Files.
	FilePreview bool `yaml:"file_preview" json:"filePreview"`
	// MagicLamp: the "magic lamp" minimise animation into the dock (pinned extension).
	MagicLamp bool `yaml:"magic_lamp" json:"magicLamp"`
	// LogoMenu: a system menu at the left of the top bar (pinned extension, neutral icon).
	LogoMenu bool `yaml:"logo_menu" json:"logoMenu"`
	// SearchLauncher: a centred search pop-up on Ctrl+Space (pinned extension).
	SearchLauncher bool `yaml:"search_launcher" json:"searchLauncher"`
	// RoundedCorners: rounded corners on every window (vendored build of a pinned commit).
	RoundedCorners bool `yaml:"rounded_corners" json:"roundedCorners"`
	// DockMagnify replaces Ubuntu Dock with Dash2Dock Lite (icon magnification and bounce).
	DockMagnify bool `yaml:"dock_magnify" json:"dockMagnify"`
	// GlobalMenu: the focused app's menus in the top bar (Shell 48+ only).
	GlobalMenu bool `yaml:"global_menu" json:"globalMenu"`
	// GlassEffect: refracting glass on the top bar, dock, menus, notifications and pop-ups
	// (Liquid Glass, pinned extension).
	GlassEffect bool `yaml:"glass_effect" json:"glassEffect"`
	// Wallpaper: set the chosen Background; false keeps Ubuntu's own.
	Wallpaper bool `yaml:"wallpaper" json:"wallpaper"`
	// Background is one of Backgrounds(); "" is the builder's own. BackgroundFile is the user's
	// picture when Background is "custom".
	Background     string `yaml:"background,omitempty" json:"background"`
	BackgroundFile string `yaml:"background_file,omitempty" json:"backgroundFile"`
	// IconPack is one of IconPacks(); "" is the default. IconFolder is the user's own copy of the
	// default pack; empty means the build downloads the pinned commit.
	IconPack   string `yaml:"icon_pack,omitempty" json:"iconPack"`
	IconFolder string `yaml:"icon_folder,omitempty" json:"iconFolder"`
	// FirefoxTheme: WhiteSur's Firefox theme, copied into each Firefox profile at login.
	FirefoxTheme bool `yaml:"firefox_theme" json:"firefoxTheme"`
	// GrubTheme: a themed boot menu, shown for a few seconds at start-up.
	GrubTheme bool `yaml:"grub_theme" json:"grubTheme"`
	// FlatpakTheme installs Flatpak and gives Flatpak apps the WhiteSur theme.
	FlatpakTheme bool `yaml:"flatpak_theme" json:"flatpakTheme"`

	// The look choices of D-048 (look.go). Zero values leave the image as it was before them.
	GrubBackground  string   `yaml:"grub_background,omitempty" json:"grubBackground"` // the user's JPEG or PNG for GrubTheme
	IconZip         string   `yaml:"icon_zip,omitempty" json:"iconZip"`               // the user's zip when IconPack is "custom"
	Font            string   `yaml:"font,omitempty" json:"font"`                      // "" is Ubuntu's own, or Inter with inter_font
	FontSize        int      `yaml:"font_size,omitempty" json:"fontSize"`
	MonoFont        string   `yaml:"mono_font,omitempty" json:"monoFont"`
	MonoSize        int      `yaml:"mono_size,omitempty" json:"monoSize"`
	Cursor          string   `yaml:"cursor,omitempty" json:"cursor"` // "" is WhiteSur
	CursorSize      int      `yaml:"cursor_size,omitempty" json:"cursorSize"`
	GlassStrength   string   `yaml:"glass_strength,omitempty" json:"glassStrength"` // subtle, standard, strong
	GlassOptics     *int     `yaml:"glass_optics,omitempty" json:"glassOptics"`     // 0 to 300 per cent; nil follows the strength
	GlassBlur       int      `yaml:"glass_blur,omitempty" json:"glassBlur"`         // 1 to 15; 0 follows the strength
	TerminalScheme  string   `yaml:"terminal_scheme,omitempty" json:"terminalScheme"`
	TerminalColors  []string `yaml:"terminal_colors,omitempty" json:"terminalColors"`
	TerminalOpacity int      `yaml:"terminal_opacity,omitempty" json:"terminalOpacity"` // per cent
	DockApps        []string `yaml:"dock_apps,omitempty" json:"dockApps"`               // .desktop names, in order
}

// DefaultOptions are the section 2 defaults: Dark, default accent, normal opacity.
func DefaultOptions() Options {
	return Options{Color: "dark", Accent: "default", Opacity: "normal", Scheme: "standard",
		NautilusStyle: "stable", ActivitiesIcon: "simple", Libadwaita: true, Blur: true,
		DockPosition: "BOTTOM", DockIconSize: 48, DockIntellihide: true,
		InterFont: true, FilePreview: true, MagicLamp: true, LogoMenu: true, SearchLauncher: true,
		RoundedCorners: true, Wallpaper: true, Background: BackgroundBuilder, IconPack: IconsIcons27}
}

func oneOf(field, v string, allowed []string) error {
	for _, a := range allowed {
		if v == a {
			return nil
		}
	}
	return fmt.Errorf("theme.%s: %q is not one of %s", field, v, strings.Join(allowed, ", "))
}

func values(c []Choice) []string {
	var out []string
	for _, x := range c {
		out = append(out, x.Value)
	}
	return out
}

// Validate checks every option against the confirmed values.
func (o Options) Validate() error {
	for _, c := range []struct {
		f, v string
		a    []string
	}{
		{"color", o.Color, Colors}, {"accent", o.Accent, Accents}, {"opacity", o.Opacity, Opacities},
		{"scheme", o.Scheme, Schemes}, {"nautilus_style", o.NautilusStyle, NautilusStyles},
		{"activities_icon", o.ActivitiesIcon, ActivitiesIcons}, {"dock_position", o.DockPosition, DockPositions},
		{"icon_pack", o.Pack(), values(IconPacks())},
		{"background", o.Backdrop(), []string{BackgroundBuilder, BackgroundDAWGTK, BackgroundDAWName, BackgroundCustom}},
	} {
		if err := oneOf(c.f, c.v, c.a); err != nil {
			return err
		}
	}
	// dash-max-icon-size range from the installed schema (org.gnome.shell.extensions.dash-to-dock,
	// description "Allowed range: 16..64", read in the 24.04 root 2026-12-13).
	if o.DockIconSize < 16 || o.DockIconSize > 64 {
		return fmt.Errorf("theme.dock_icon_size: %d is outside 16–64", o.DockIconSize)
	}
	return o.validateLook()
}

// Names are the installed theme directory names for the options (WhiteSur's naming:
// name + destify(color, opacity, alt, theme, scheme), libs/lib-install.sh; icons:
// name + theme + color, icon install.sh).
type Names struct {
	GTK    string `json:"gtk"`
	Icons  string `json:"icons"`
	Cursor string `json:"cursor"`
}

func destify(v string) string {
	switch v {
	case "normal", "default", "standard", "":
		return ""
	}
	return "-" + v
}

// ThemeNames returns the names the installers create for o.
func ThemeNames(o Options) Names {
	color := "Dark"
	if o.Color == "light" {
		color = "Light"
	}
	gtk := "WhiteSur-" + color + destify(o.Opacity) + destify(o.Accent) + destify(o.Scheme)
	iconAccent := o.Accent
	if iconAccent == "blue" { // the icon theme's default is blue and it has no "-blue" variant
		iconAccent = "default"
	}
	if o.Scheme == "nord" {
		iconAccent = "nord"
	}
	cursor := "WhiteSur-cursors"
	if o.Cursor != "" {
		cursor = o.Cursor
	}
	return Names{GTK: gtk, Icons: "WhiteSur" + destify(iconAccent) + "-" + strings.ToLower(color), Cursor: cursor}
}

// Severity of a finding.
type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
	Info    Severity = "info"
)

// Finding is a version-matching result for the compatibility page.
type Finding struct {
	ID       string   `json:"id"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
	Fixes    []string `json:"fixes,omitempty"`
}

// optionOn reports whether the add-on option named by a pin is chosen.
func (o Options) optionOn(name string) bool {
	switch name {
	case "magicLamp":
		return o.MagicLamp
	case "logoMenu":
		return o.LogoMenu
	case "searchLauncher":
		return o.SearchLauncher
	case "roundedCorners":
		return o.RoundedCorners
	case "dockMagnify":
		return o.DockMagnify
	case "globalMenu":
		return o.GlobalMenu
	case "glassEffect":
		return o.GlassEffect
	}
	return false
}

// Extension is a pinned GNOME Shell extension chosen for the image.
type Extension struct {
	ID     string `json:"id"`   // pin id (cache directory name)
	UUID   string `json:"uuid"` // install directory under /usr/share/gnome-shell/extensions
	Tag    string `json:"tag,omitempty"`
	Commit string `json:"commit"`
	Subdir string `json:"subdir,omitempty"`
}

// Plan is the resolved theme stack for one image.
type Plan struct {
	ShellMajor      string      `json:"shellMajor"`
	Names           Names       `json:"names"`
	ShellTheme      bool        `json:"shellTheme"` // WhiteSur Shell theme installed and enabled (SC3)
	BlurInstalled   bool        `json:"blurInstalled"`
	BlurEnabled     bool        `json:"blurEnabled"`
	BlurReason      string      `json:"blurReason,omitempty"`
	ExtraExtensions []string    `json:"extraExtensions"` // added to Ubuntu's own enabled list
	UserThemesPkg   string      `json:"userThemesPackage"`
	Extensions      []Extension `json:"extensions,omitempty"`  // pinned add-on extensions, all enabled
	Packages        []string    `json:"packages,omitempty"`    // add-on packages from the Ubuntu archive
	AccentColor     string      `json:"accentColor,omitempty"` // org.gnome.desktop.interface accent-color (Shell 47+)
	// DisabledExtensions go to org.gnome.shell disabled-extensions, which wins over Ubuntu's
	// session-mode list (gnome-shell extensionSystem.js _getEnabledExtensions).
	DisabledExtensions []string  `json:"disabledExtensions,omitempty"`
	LoginScreen        bool      `json:"loginScreen"` // WhiteSur gdm-theme.gresource alternative
	GrubTheme          bool      `json:"grubTheme"`
	Findings           []Finding `json:"findings,omitempty"`
	glass              string    // extra settings lines of the glass effect
	release            string
}

// UserThemesUUID is the User Themes extension UUID (S18, decision H6).
const UserThemesUUID = "user-theme@gnome-shell-extensions.gcampax.github.com"

// loginThemeMaxShell is the newest GNOME Shell the WhiteSur login-screen theme is offered for.
// GNOME Shell 51 rewrote the sign-in screen (several sign-in methods, web login, a new
// authentication menu); the theme is built from older Shell CSS and was not checked against it (D-027).
const loginThemeMaxShell = 50

// uncheckedShell is the first GNOME Shell whose WhiteSur Shell theme has been built but never
// seen on a booted ISO. WhiteSur's installer maps every Shell from 48 up to its 48 style.
const uncheckedShell = 51

// shellAtLeast reports whether the Shell major is a number of at least n.
func shellAtLeast(shellMajor string, n int) bool {
	v, err := strconv.Atoi(shellMajor)
	return err == nil && v >= n
}

// Resolve matches the pins to the image (release "24.04" to "26.10", Shell major) and the options.
func Resolve(p Pins, rel, shellMajor string, o Options) Plan {
	pl := Plan{ShellMajor: shellMajor, Names: ThemeNames(o), glass: o.glassKeys(), release: rel}
	pl.UserThemesPkg = "gnome-shell-extensions" // SC4: also installs the other bundled extensions, none enabled
	if r, ok := release.Get(rel); ok {
		pl.UserThemesPkg = r.UserThemesPackage // SC4: 24.04 has no split package; every later release does
	}
	pl.ExtraExtensions = []string{UserThemesUUID}

	ws, _ := p.Get("whitesur-theme")
	pl.ShellTheme = contains(ws.NativeShellMajors, shellMajor)
	if !pl.ShellTheme {
		pl.Findings = append(pl.Findings, Finding{ID: "THM-SHELL-NATIVE", Severity: Info,
			Message: fmt.Sprintf("WhiteSur has no Shell theme of its own for GNOME Shell %s (SC3). Ubuntu's Shell theme stays; the GTK, icon and cursor themes are still WhiteSur.", shellMajor)})
	} else if shellAtLeast(shellMajor, uncheckedShell) {
		pl.Findings = append(pl.Findings, Finding{ID: "THM-SHELL-UNCHECKED", Severity: Warning,
			Message: fmt.Sprintf("WhiteSur's Shell theme for GNOME Shell %s uses its 48 style and has not been checked on a booted ISO.", shellMajor),
			Fixes:   []string{"Keep it and look at the booted ISO before using it.", "Build from Ubuntu 24.04 LTS or 26.04 LTS for the tested theme."}})
	}

	blur, _ := p.Get("blur-my-shell")
	switch {
	case !contains(blur.ShellVersions, shellMajor) && !o.OmitBlur:
		pl.Findings = append(pl.Findings, Finding{ID: "THM-BLUR-SHELL", Severity: Error,
			Message: fmt.Sprintf("No pinned Blur my Shell release supports GNOME Shell %s (pinned %s lists %s).", shellMajor, blur.Tag, strings.Join(blur.ShellVersions, ", ")),
			Fixes:   []string{"Pick another source ISO.", "Build without Blur my Shell for this project (theme.omit_blur: true)."}})
	case !contains(blur.ShellVersions, shellMajor):
		pl.BlurReason = "left out by the user: no release supports this Shell"
	default:
		pl.BlurInstalled = true
		switch {
		case !o.Blur:
			pl.BlurReason = "installed, disabled by the user's choice"
		default:
			pl.BlurEnabled = true
			pl.ExtraExtensions = append(pl.ExtraExtensions, blur.UUID)
		}
	}
	for _, c := range p.Components {
		if c.Option == "" || !o.optionOn(c.Option) || !contains(c.ShellVersions, shellMajor) || hasUUID(pl.Extensions, c.UUID) {
			continue
		}
		pl.Extensions = append(pl.Extensions, Extension{ID: c.ID, UUID: c.UUID, Tag: c.Tag, Commit: c.Commit, Subdir: c.Subdir})
		pl.ExtraExtensions = append(pl.ExtraExtensions, c.UUID)
	}
	for _, opt := range []string{"magicLamp", "logoMenu", "searchLauncher", "roundedCorners", "dockMagnify", "globalMenu", "glassEffect"} {
		if !o.optionOn(opt) {
			continue
		}
		found := false
		for _, c := range p.Components {
			if c.Option == opt && contains(c.ShellVersions, shellMajor) {
				found = true
			}
		}
		if !found {
			pl.Findings = append(pl.Findings, Finding{ID: "THM-ADDON-SHELL", Severity: Warning,
				Message: fmt.Sprintf("No pinned release of the %s add-on lists GNOME Shell %s, so it is left out of this image.", opt, shellMajor)})
		}
	}
	pl.Packages = append(pl.Packages, o.lookPackages()...)
	if o.FilePreview {
		pl.Packages = append(pl.Packages, "gnome-sushi")
	}
	if o.FlatpakTheme {
		pl.Packages = append(pl.Packages, "flatpak")
	}
	if o.DockMagnify && hasUUID(pl.Extensions, DockMagnifyUUID) {
		pl.DisabledExtensions = append(pl.DisabledExtensions, UbuntuDockUUID)
		if hasUUID(pl.Extensions, GlassUUID) {
			pl.Findings = append(pl.Findings, Finding{ID: "THM-GLASS-DOCK", Severity: Warning,
				Message: "The glass effect does not support the magnifying dock (Dash2Dock Lite), so the dock is the one part without glass.",
				Fixes:   []string{"Switch Dock magnification off to get a glass dock.", "Keep both: the top bar, menus and pop-ups are still glass."}})
		}
	}
	if o.GrubTheme {
		if _, ok := p.Get("grub2-themes"); ok {
			pl.GrubTheme = true
		}
	}
	if n, err := strconv.Atoi(shellMajor); err == nil && n >= 47 {
		pl.AccentColor = AccentColor(o)
	}
	if o.Pack() == IconsIcons27 {
		pl.Findings = append(pl.Findings, Finding{ID: "THM-ICONS-LICENCE", Severity: Info,
			Message: "The default icon pack is PNG exports of Apple's own icons and has no licence. Keep an ISO that holds them to yourself; do not publish or sell it.",
			Fixes:   []string{"Pick WhiteSur or Yaru under Icon pack on page 6."}})
	}
	switch {
	case o.LoginScreen && shellAtLeast(shellMajor, loginThemeMaxShell+1):
		pl.Findings = append(pl.Findings, Finding{ID: "THM-LOGIN", Severity: Error,
			Message: fmt.Sprintf("The login-screen theme is not offered for GNOME Shell %s: Shell 51 rewrote the sign-in screen and the WhiteSur theme was made for the older one.", shellMajor),
			Fixes:   []string{"Switch login-screen theming off."}})
	case o.LoginScreen && !pl.ShellTheme:
		pl.Findings = append(pl.Findings, Finding{ID: "THM-LOGIN", Severity: Error,
			Message: fmt.Sprintf("The login-screen theme is built from the WhiteSur Shell theme, which has no version for GNOME Shell %s.", shellMajor),
			Fixes:   []string{"Switch login-screen theming off."}})
	case o.LoginScreen:
		pl.LoginScreen = true
		pl.Findings = append(pl.Findings, Finding{ID: "THM-LOGIN", Severity: Warning,
			Message: "The login-screen theme is installed as a higher-priority gdm-theme.gresource alternative, so Ubuntu updates keep it; it has not been checked on a booted ISO yet."})
	}
	return pl
}

func hasUUID(l []Extension, uuid string) bool {
	for _, e := range l {
		if e.UUID == uuid {
			return true
		}
	}
	return false
}

// AccentColor maps the WhiteSur accent to GNOME's accent-color enum (blue, teal, green, yellow,
// orange, red, pink, purple, slate; org.gnome.desktop.interface, GNOME 47+), so libadwaita apps
// use the same accent as the theme. Nord has no matching accent and keeps blue.
func AccentColor(o Options) string {
	switch o.Accent {
	case "purple", "pink", "red", "orange", "yellow", "green":
		return o.Accent
	case "grey":
		return "slate"
	}
	return "blue"
}

// Extension UUIDs the override refers to.
const (
	UbuntuDockUUID  = "ubuntu-dock@ubuntu.com"
	DockMagnifyUUID = "dash2dock-lite@icedman.github.com"
	SearchLightUUID = "search-light@icedman.github.com"
	GlassUUID       = "liquid-glass@thinkingcoding1231.gmail.com"
)

// SearchShortcut opens the search launcher; Super+Space stays GNOME's input-source switch.
const SearchShortcut = "<Control>space"

// Extension settings schemas, from each pinned release's schemas/*.gschema.xml.
const (
	searchLightSchema = "org.gnome.shell.extensions.search-light"
	glassSchema       = "org.gnome.shell.extensions." + GlassUUID
)

// extensionDefaults returns the settings schema and the "key=value" lines this image sets for an
// add-on extension, or "" when the extension keeps its own defaults.
func extensionDefaults(uuid string, pl Plan) (schema, keys string) {
	switch uuid {
	case SearchLightUUID:
		return searchLightSchema, fmt.Sprintf("shortcut-search=['%s']\n", SearchShortcut)
	case GlassUUID:
		// Only the glass itself: the extension's desktop clock and its own search launcher are on
		// by default upstream and stay off here. Two blurs on one surface show through each other,
		// so Blur my Shell gives way wherever there is glass and keeps the rest (the overview).
		return glassSchema, fmt.Sprintf("top-bar-style='pill'\nenable-desktop-menu-glass=true\nenable-glass-clock=false\n"+
			"enable-launcher=false\nblur-my-shell-override=%t\n%s", pl.BlurEnabled, pl.glass)
	}
	return "", ""
}

// ExtensionOverride renders the same defaults for the extension's own schemas/ folder. GNOME Shell
// reads an extension's settings from that folder when it exists (ExtensionBase.getSettings), so an
// override in /usr/share/glib-2.0/schemas alone never reaches the extension.
func ExtensionOverride(osID, uuid string, pl Plan) string {
	schema, keys := extensionDefaults(uuid, pl)
	if schema == "" {
		return ""
	}
	return "# Generated by ISO Builder for " + osID + ". Do not edit: rebuild the image instead.\n[" + schema + "]\n" + keys
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// EnabledPlaceholder is replaced by the engine with Ubuntu's own enabled-extensions list (read
// from /usr/share/gnome-shell/modes/ubuntu.json in the extracted root) plus Plan.ExtraExtensions.
const EnabledPlaceholder = "@ISOBUILDER_ENABLED_EXTENSIONS@"

// Override renders /usr/share/glib-2.0/schemas/99_<os-id>.gschema.override. Ubuntu's own
// overrides use [schema:ubuntu] sections, which win over plain sections in the ubuntu session
// (S20, U10), so every key is written in both. Keys are from the installed schemas (24.04 root,
// read 2026-12-13): org.gnome.desktop.interface gtk-theme/icon-theme/cursor-theme/color-scheme,
// org.gnome.desktop.wm.preferences button-layout, org.gnome.shell enabled-extensions,
// org.gnome.shell.extensions.user-theme name (S18), org.gnome.shell.extensions.dash-to-dock
// dock-position/extend-height/dock-fixed/intellihide/dash-max-icon-size/transparency-mode (S45).
func Override(osID string, pl Plan, o Options) string {
	var b strings.Builder
	b.WriteString("# Generated by ISO Builder for " + osID + ". Do not edit: rebuild the image instead.\n")
	b.WriteString("# Ubuntu's own overrides use ':ubuntu' sections, so every key is set in both forms.\n")
	scheme := "prefer-dark"
	if o.Color == "light" {
		scheme = "default"
	}
	for _, sec := range []string{"", ":ubuntu"} {
		fmt.Fprintf(&b, "\n[org.gnome.desktop.interface%s]\n", sec)
		fmt.Fprintf(&b, "gtk-theme='%s'\nicon-theme='%s'\ncursor-theme='%s'\ncolor-scheme='%s'\n", pl.Names.GTK, IconThemeName(osID, pl, o), pl.Names.Cursor, scheme)
		b.WriteString(o.interfaceKeys())
		if pl.AccentColor != "" {
			fmt.Fprintf(&b, "accent-color='%s'\n", pl.AccentColor)
		}
		fmt.Fprintf(&b, "\n[org.gnome.desktop.wm.preferences%s]\nbutton-layout='close,minimize,maximize:'\n", sec)
		fmt.Fprintf(&b, "\n[org.gnome.shell%s]\nenabled-extensions=%s\n", sec, EnabledPlaceholder)
		if len(pl.DisabledExtensions) > 0 {
			fmt.Fprintf(&b, "disabled-extensions=['%s']\n", strings.Join(pl.DisabledExtensions, "', '"))
		}
		if len(o.DockApps) > 0 {
			fmt.Fprintf(&b, "favorite-apps=['%s']\n", strings.Join(o.DockApps, "', '"))
		}
		b.WriteString(o.terminalKeys(osID, pl.release, sec))
		if o.Wallpaper {
			fmt.Fprintf(&b, "\n[org.gnome.desktop.background%s]\npicture-uri='file://%s'\npicture-uri-dark='file://%s'\npicture-options='zoom'\n",
				sec, o.WallpaperPath(osID, "light"), o.WallpaperPath(osID, "dark"))
			fmt.Fprintf(&b, "\n[org.gnome.desktop.screensaver%s]\npicture-uri='file://%s'\n", sec, o.WallpaperPath(osID, o.Color))
		}
		if pl.ShellTheme {
			fmt.Fprintf(&b, "\n[org.gnome.shell.extensions.user-theme%s]\nname='%s'\n", sec, pl.Names.GTK)
		}
		fmt.Fprintf(&b, "\n[org.gnome.shell.extensions.dash-to-dock%s]\n", sec)
		fmt.Fprintf(&b, "dock-position='%s'\nextend-height=false\ndock-fixed=false\nintellihide=%t\ndash-max-icon-size=%d\ntransparency-mode='DYNAMIC'\n",
			o.DockPosition, o.DockIntellihide, o.DockIconSize)
		for _, e := range pl.Extensions {
			if schema, keys := extensionDefaults(e.UUID, pl); schema != "" {
				fmt.Fprintf(&b, "\n[%s%s]\n%s", schema, sec, keys)
			}
		}
	}
	return b.String()
}

// WallpaperPath is where the chosen background is installed ("light" or "dark"). Pictures
// with one variant only are installed under both names.
func (o Options) WallpaperPath(osID, variant string) string {
	ext := ".jpg"
	if o.Backdrop() == BackgroundCustom && o.CustomExt() != "" {
		ext = o.CustomExt()
	}
	return "/usr/share/backgrounds/" + osID + "/" + osID + "-" + variant + ext
}

// MergeEnabled returns Ubuntu's list followed by the extras, without duplicates, in GVariant
// string-array syntax. The engine does the same in Python; this is the reference the tests use.
func MergeEnabled(ubuntu, extra []string) string {
	seen := map[string]bool{}
	var out []string
	for _, l := range [][]string{ubuntu, extra} {
		for _, u := range l {
			if u != "" && !seen[u] {
				seen[u] = true
				out = append(out, "'"+u+"'")
			}
		}
	}
	return "[" + strings.Join(out, ", ") + "]"
}

// InstallArgs returns WhiteSur install.sh arguments for the options (S16, pinned commit).
// Both colours are installed so users can switch; '--shell' consumes what follows, so it is last.
// '--silent-mode' is not used: it demands root, and the engine runs the installer as an
// unprivileged user with stdin closed, so no prompt can wait for input.
// The Shell background is set to 'blank': WhiteSur's default is a wallpaper modelled on another
// vendor's OS (rule 10).
func InstallArgs(o Options, pl Plan, dest string) []string {
	args := []string{"-d", dest, "-c", "light", "-c", "dark", "-o", o.Opacity, "-t", o.Accent, "-s", o.Scheme,
		"-N", o.NautilusStyle}
	if pl.ShellTheme {
		args = append(args, "--shell", "-i", o.ActivitiesIcon, "-b", "blank")
	}
	return args
}

// LibadwaitaArgs returns the install.sh arguments for the per-user GTK4 files (-l), which go
// to $HOME/.config/gtk-4.0; the engine points HOME at the staged /etc/skel.
func LibadwaitaArgs(o Options) []string {
	return []string{"-l", "-c", o.Color, "-o", o.Opacity, "-t", o.Accent, "-s", o.Scheme}
}

// IconArgs returns WhiteSur-icon-theme install.sh arguments.
func IconArgs(o Options, dest string) []string {
	acc := o.Accent
	if acc == "blue" {
		acc = "default"
	}
	if o.Scheme == "nord" {
		acc = "nord"
	}
	return []string{"-d", dest, "-t", acc}
}

// SortedIDs lists component ids (for manifests).
func (p Pins) SortedIDs() []string {
	var ids []string
	for _, c := range p.Components {
		ids = append(ids, c.ID)
	}
	sort.Strings(ids)
	return ids
}

// Addon is one row of the wizard's "Theme addon" page (docs/whitesur-addons-report.md).
// Key is the Options JSON field it switches; rows that cannot be offered have Available false
// and say why.
type Addon struct {
	Key         string `json:"key"`
	Group       string `json:"group"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Available   bool   `json:"available"`
	Reason      string `json:"reason,omitempty"`
}

// Addon groups, in page order.
const (
	GroupDesktop = "On the desktop"
	GroupAround  = "Around the desktop"
	GroupNot     = "Not offered"
)

// Addons lists every add-on from the report for an image's release and Shell.
func Addons(p Pins, rel, shellMajor string) []Addon {
	ext := func(option string) (bool, string) {
		var lists []string
		for _, c := range p.Components {
			if c.Option == option {
				if contains(c.ShellVersions, shellMajor) {
					return true, ""
				}
				lists = append(lists, c.ShellVersions...)
			}
		}
		if len(lists) == 0 {
			return false, "no pinned release"
		}
		u := uniq(lists)
		sort.Slice(u, func(i, j int) bool { a, _ := strconv.Atoi(u[i]); b, _ := strconv.Atoi(u[j]); return a < b })
		span := u[0]
		if len(u) > 1 {
			span = u[0] + " to " + u[len(u)-1]
		}
		return false, fmt.Sprintf("needs GNOME Shell %s; this ISO has %s", span, shellMajor)
	}
	blur, _ := p.Get("blur-my-shell")
	blurOK := contains(blur.ShellVersions, shellMajor)
	ws, _ := p.Get("whitesur-theme")
	shellOK := contains(ws.NativeShellMajors, shellMajor)
	row := func(key, group, title, desc string, ok bool, reason string) Addon {
		return Addon{Key: key, Group: group, Title: title, Description: desc, Available: ok, Reason: reason}
	}
	var out []Addon
	add := func(a Addon) { out = append(out, a) }
	reasonIf := func(ok bool, r string) string {
		if ok {
			return ""
		}
		return r
	}
	add(row("blur", GroupDesktop, "Blur my Shell", "Translucent, blurred top bar, overview and dock. Off at first login on machines without a GPU.",
		blurOK, reasonIf(blurOK, "no pinned Blur my Shell release lists GNOME Shell "+shellMajor)))
	add(row("interFont", GroupDesktop, "Inter font and smooth text", "Inter as the interface font, greyscale antialiasing and slight hinting.", true, ""))
	add(row("filePreview", GroupDesktop, "Space-bar file preview", "Select a file in Files and press Space to see or hear it (GNOME Sushi).", true, ""))
	for _, e := range []struct{ key, title, desc string }{
		{"glassEffect", "Glass effect", "Clear glass that bends what is behind it, on the top bar, dock, menus, quick settings, notifications and volume pop-ups (Liquid Glass). Needs a GPU; off at first login on machines without one."},
		{"magicLamp", "Magic lamp minimise", "Minimised windows pour into their dock icon. Off at first login on machines without a GPU."},
		{"roundedCorners", "Rounded window corners", "Rounded corners on every window, including older GTK, Qt and Wine plug-in windows."},
		{"logoMenu", "System menu in the top bar", "About this computer, settings, force quit, restart and shut down at the left of the top bar (Logo Menu, neutral icon)."},
		{"searchLauncher", "Search launcher", "Ctrl+Space opens a search bar for apps, files and settings (Search Light)."},
		{"globalMenu", "Global menu bar", "The focused app's menus in the top bar. Apps without exported menus get a menu of their keyboard shortcuts (experimental)."},
		{"dockMagnify", "Dock magnification", "Replaces Ubuntu Dock with Dash2Dock Lite: icons grow and bounce under the pointer. The dock settings on step 6 no longer apply."},
	} {
		ok, r := ext(e.key)
		add(row(e.key, GroupDesktop, e.title, e.desc, ok, r))
	}
	loginOK := shellOK && !shellAtLeast(shellMajor, loginThemeMaxShell+1)
	loginWhy := "the WhiteSur Shell theme has no version for GNOME Shell " + shellMajor
	if shellOK {
		loginWhy = "GNOME Shell " + shellMajor + " rewrote the sign-in screen and the WhiteSur login theme was made for the older one"
	}
	add(row("loginScreen", GroupAround, "Login screen theme", "The WhiteSur Shell theme on the login screen, installed so Ubuntu updates keep it.",
		loginOK, reasonIf(loginOK, loginWhy)))
	add(row("wallpaper", GroupAround, "Wallpaper", "The background picked on page 6. Off keeps Ubuntu's own.", true, ""))
	add(row("firefoxTheme", GroupAround, "Firefox theme", "WhiteSur's Firefox theme, added to each Firefox profile at the next login after Firefox first runs.", true, ""))
	_, grubOK := p.Get("grub2-themes")
	add(row("grubTheme", GroupAround, "Boot menu theme", "A WhiteSur-style boot menu on the installed system, shown for 3 seconds at start-up.", grubOK, reasonIf(grubOK, "no pinned GRUB theme")))
	add(row("flatpakTheme", GroupAround, "Flatpak apps", "Installs Flatpak and gives Flatpak apps the WhiteSur theme. Add Flathub yourself with one command.", true, ""))
	add(row("vendorWallpapers", GroupNot, "WhiteSur wallpapers", "", false, "copies of another vendor's wallpapers (rule 10); the builder's own wallpaper above replaces them"))
	add(row("bootSplash", GroupNot, "Boot splash", "", false, "no freely licensed WhiteSur-style splash was found, and changing it means rebuilding the installer's initrd; Ubuntu's own splash stays"))
	add(row("soundTheme", GroupNot, "Sound theme", "", false, "no freely licensed sound theme in this style was found"))
	add(row("newerTheme", GroupNot, "Newer WhiteSur-based theme", "", false, "a replacement for WhiteSur rather than an add-on, and named after another vendor's OS release"))
	_ = rel
	return out
}

func uniq(l []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range l {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
