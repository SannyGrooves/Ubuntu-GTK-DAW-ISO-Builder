package theme

import (
	"path"
	"strings"
)

// The icon pack choices of page 6 (theme.icon_pack). Icons27 is the default the owner chose
// (D-028): PNG exports of another vendor's application icons, turned into an icon theme that
// falls back to WhiteSur for everything they do not cover. They carry no licence.
const (
	IconsIcons27  = "macos27"
	IconsWhiteSur = "whitesur"
	IconsYaru     = "yaru"

	Icons27URL    = "https://github.com/zagnut531/macOS-27-Icons"
	Icons27Commit = "f5d2e9117058e370ca99ed7d9ca4a59769e0a3c7"
	Icons27Pin    = "iconpack-macos27"
)

// The background choices (theme.background); "none" of them is theme.wallpaper false, which
// keeps Ubuntu's own.
const (
	BackgroundBuilder = "builder"
	BackgroundDAWGTK  = "daw-gtk"
	BackgroundDAWName = "daw-name"
	BackgroundCustom  = "custom"
)

// Choice is one entry of a page 6 dropdown.
type Choice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// IconPacks lists the icon pack dropdown, default first.
func IconPacks() []Choice {
	return []Choice{
		{IconsIcons27, "macOS 27 icons (default)"},
		{IconsWhiteSur, "WhiteSur"},
		{IconsYaru, "Yaru (Ubuntu's own)"},
	}
}

// Backgrounds lists the background dropdown, default first. "ubuntu" is stored as wallpaper=false.
func Backgrounds() []Choice {
	return []Choice{
		{BackgroundBuilder, "ISO Builder wallpaper (default)"},
		{BackgroundDAWGTK, "Ubuntu-DAW (GTK Edition)"},
		{BackgroundDAWName, "Ubuntu-GTK-DAW-ISO-Builder"},
		{BackgroundCustom, "My own picture"},
		{"ubuntu", "Ubuntu's own background"},
	}
}

// Pack is the chosen icon pack; a project saved before the option existed gets the default.
func (o Options) Pack() string {
	if o.IconPack == "" {
		return IconsIcons27
	}
	return o.IconPack
}

// Backdrop is the chosen background.
func (o Options) Backdrop() string {
	if o.Background == "" {
		return BackgroundBuilder
	}
	return o.Background
}

// CustomExt is the extension of the user's own picture, "" when it is not a JPEG or PNG.
func (o Options) CustomExt() string {
	// The path may be a Windows or a Linux one; only the ending matters.
	switch e := strings.ToLower(path.Ext(strings.ReplaceAll(o.BackgroundFile, `\`, "/"))); e {
	case ".jpg", ".png":
		return e
	case ".jpeg":
		return ".jpg"
	}
	return ""
}

// IconThemeName is the icon theme the image's settings select.
func IconThemeName(osID string, pl Plan, o Options) string {
	switch o.Pack() {
	case IconsYaru:
		if o.Color == "light" {
			return "Yaru"
		}
		return "Yaru-dark"
	case IconsIcons27:
		return osID + "-icons27"
	}
	return pl.Names.Icons
}

// IconMap says which picture of the pack becomes which Linux icon names.
type IconMap struct {
	File  string   `json:"file"` // file name without .png; the newest copy in the pack wins
	Names []string `json:"names"`
}

// Icons27Map covers the applications Ubuntu ships and the common GNOME ones. Snap applications
// (Firefox, App Center) name their icon by path, so no icon theme can change them.
func Icons27Map() []IconMap {
	m := func(file string, names ...string) IconMap { return IconMap{File: file, Names: names} }
	return []IconMap{
		m("Finder", "org.gnome.Nautilus", "system-file-manager"),
		m("System Settings", "org.gnome.Settings", "gnome-control-center", "preferences-system"),
		m("Terminal", "org.gnome.Ptyxis", "org.gnome.Terminal", "org.gnome.Console", "utilities-terminal"),
		m("TextEdit", "org.gnome.TextEditor", "org.gnome.gedit", "accessories-text-editor"),
		m("Calculator", "org.gnome.Calculator", "accessories-calculator"),
		m("Calendar", "org.gnome.Calendar", "x-office-calendar"),
		m("Clock", "org.gnome.clocks"),
		m("Contacts", "org.gnome.Contacts"),
		m("Weather", "org.gnome.Weather"),
		m("Maps", "org.gnome.Maps"),
		m("Photos", "shotwell", "org.gnome.Shotwell"),
		m("Preview", "org.gnome.Loupe", "org.gnome.eog", "org.gnome.Papers", "org.gnome.Evince"),
		m("Photo Booth", "org.gnome.Snapshot", "org.gnome.Cheese"),
		m("Music", "org.gnome.Rhythmbox3", "rhythmbox", "org.gnome.Music"),
		m("QuickTime Player", "org.gnome.Showtime", "org.gnome.Totem", "totem"),
		m("App Store", "org.gnome.Software"),
		m("Activity Monitor", "org.gnome.SystemMonitor"),
		m("Disk Utility", "org.gnome.DiskUtility"),
		m("Font Book", "org.gnome.font-viewer"),
		m("Console", "org.gnome.Logs"),
		m("Passwords", "org.gnome.seahorse.Application"),
		m("Dictionary", "org.gnome.Dictionary", "accessories-dictionary"),
		m("Screenshot", "org.gnome.Screenshot", "applets-screenshooter"),
		m("Mail", "thunderbird", "org.mozilla.Thunderbird"),
		m("Tips", "org.gnome.Yelp", "help-browser"),
		m("Time Machine", "org.gnome.DejaDup"),
		m("Image Capture", "org.gnome.SimpleScan", "simple-scan"),
	}
}
