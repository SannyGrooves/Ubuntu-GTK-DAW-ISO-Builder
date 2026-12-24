package build

import (
	"encoding/json"
	"path"
	"strings"

	"isobuilder/internal/overlay"
	"isobuilder/internal/project"
	"isobuilder/internal/recipe"
	"isobuilder/internal/theme"
	"isobuilder/internal/windows"
	"isobuilder/internal/wine"
)

// Input is the one JSON file every engine script reads (section 3).
type Input struct {
	Work           string              `json:"work"`
	OutputISO      string              `json:"output_iso"`
	OS             recipe.OS           `json:"os"`
	Source         InputSource         `json:"source"`
	Pins           []InputPin          `json:"pins"`
	Theme          InputTheme          `json:"theme"`
	Audio          InputAudio          `json:"audio"`
	Legacy         InputLegacy         `json:"legacy"`
	Wine           InputWine           `json:"wine"`
	Windows        InputWindows        `json:"windows"`
	System         InputSystem         `json:"system"`
	Apps           InputApps           `json:"apps"`
	Bundles        []Bundle            `json:"bundles"`
	RemoveSnaps    []string            `json:"remove_snaps"`
	RemovePackages []string            `json:"remove_packages"`
	ShellSteps     []project.ShellStep `json:"shell_steps"`
	KernelParams   []string            `json:"kernel_params"`
	Units          []string            `json:"units"`
	Overlay        []recipe.OverlayRef `json:"overlay_files"`
	Packages       InputPackages       `json:"packages"`
}

// InputPackages: where the build takes apt packages from (D-031).
type InputPackages struct {
	Snapshot    string `json:"snapshot,omitempty"`
	SnapshotURL string `json:"snapshot_url,omitempty"`
}

// InputSource is the stock ISO as the build environment sees it.
type InputSource struct {
	ISO     string `json:"iso"`
	Sums    string `json:"sums,omitempty"`
	SHA256  string `json:"sha256"`
	Release string `json:"release"`
	Suite   string `json:"suite"`
}

// InputPin is a pinned fetch; kind is git, file, key, vendored or aptrepo.
type InputPin struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	URL         string   `json:"url"`
	Tag         string   `json:"tag,omitempty"`
	Commit      string   `json:"commit,omitempty"`
	SHA256      string   `json:"sha256,omitempty"`
	Fingerprint string   `json:"fingerprint,omitempty"`
	Licence     string   `json:"licence"`
	Suite       string   `json:"suite,omitempty"`
	Archs       []string `json:"archs,omitempty"`
	Packages    []string `json:"packages,omitempty"`
	Key         string   `json:"key,omitempty"`
}

// InputTheme carries what 30-theme.sh needs.
type InputTheme struct {
	ShellMajor      string   `json:"shell_major"`
	ShellTheme      bool     `json:"shell_theme"`
	GTKName         string   `json:"gtk_name"`
	IconName        string   `json:"icon_name"`
	InstallArgs     []string `json:"install_args"`
	Libadwaita      bool     `json:"libadwaita"`
	LibadwaitaArgs  []string `json:"libadwaita_args"`
	IconArgs        []string `json:"icon_args"`
	UserThemesPkg   string   `json:"user_themes_pkg"`
	BlurInstalled   bool     `json:"blur_installed"`
	BlurUUID        string   `json:"blur_uuid"`
	BlurTag         string   `json:"blur_tag"`
	ExtraExtensions []string `json:"extra_extensions"`
	// Add-ons (docs/whitesur-addons-report.md): archive packages and pinned extensions.
	AddonPackages   []string          `json:"addon_packages"`
	AddonExtensions []theme.Extension `json:"addon_extensions"`
	// "Theme addon" page: login screen, wallpaper, Firefox, boot menu.
	LoginScreen    bool   `json:"login_screen"`
	Wallpaper      bool   `json:"wallpaper"`
	FirefoxTheme   bool   `json:"firefox_theme"`
	FirefoxVariant string `json:"firefox_variant"` // "WhiteSur" or "WhiteSur-nord" (blue-grey accent)
	FirefoxDir     string `json:"firefox_dir"`
	GrubTheme      bool   `json:"grub_theme"`
	GrubDir        string `json:"grub_dir"`
	WallpaperLight string `json:"wallpaper_light"`
	WallpaperDark  string `json:"wallpaper_dark"`
	Background     string `json:"background"`
	BackgroundFile string `json:"background_file,omitempty"`
	// Icon pack (page 6). IconFolder empty: the engine uses the fetched pin.
	IconPack   string          `json:"icon_pack"`
	IconTheme  string          `json:"icon_theme"`
	IconFolder string          `json:"icon_folder,omitempty"`
	IconMap    []theme.IconMap `json:"icon_map,omitempty"`
	IconZip    string          `json:"icon_zip,omitempty"` // the user's zip
	Color      string          `json:"color"`              // dark or light
	CursorName string          `json:"cursor_name"`
	// GrubBackground is the user's picture for the boot menu theme; "" is the builder's own.
	GrubBackground string `json:"grub_background,omitempty"`
}

// InputAudio for 40-audio.sh.
type InputAudio struct {
	Enabled  bool     `json:"enabled"`
	Packages []string `json:"packages"`
	Tools    []string `json:"tools"` // commands from engine/tuning (D-046)
}

// InputLegacy for 45-legacy.sh and 80-squash.sh.
type InputLegacy struct {
	Packages    []string       `json:"packages"`
	Options     map[string]any `json:"options"`
	FloorRAMMiB int            `json:"floor_ram_mib"` // memory of the constrained boot test (97-boot-test.sh floor)
}

// InputWine for 50-wine.sh and 55-yabridge-ilok.sh.
type InputWine struct {
	Enabled         bool           `json:"enabled"`
	Packages        []string       `json:"packages"`
	Hold            []string       `json:"hold"`
	BuildOnly       []string       `json:"build_only"`
	I386            bool           `json:"i386"`
	Options         map[string]any `json:"options"`
	YabridgeVersion string         `json:"yabridge_version,omitempty"`
}

// InputSystem for 57-system.sh and 70-boot.sh.
type InputSystem struct {
	Branding   bool     `json:"branding"`
	Name       string   `json:"name"` // for the boot menu
	Logo       string   `json:"logo,omitempty"`
	LogoExt    string   `json:"logo_ext,omitempty"`
	Language   string   `json:"language,omitempty"`
	Keyboard   string   `json:"keyboard,omitempty"`
	Timezone   string   `json:"timezone,omitempty"`
	Packages   []string `json:"packages"`
	LiveParams []string `json:"live_params"`
}

// InputWindows for 52-windows.sh: the user's files as the build environment sees them.
type InputWindows struct {
	Enabled bool        `json:"enabled"`
	Files   []InputFile `json:"files"`
}

// InputFile is one file to copy into the image, checked by sha256.
type InputFile struct {
	Source string `json:"source"`
	Dest   string `json:"dest"`
	SHA256 string `json:"sha256"`
}

// InputApps for 58-apps.sh.
type InputApps struct {
	Ubuntu []string `json:"ubuntu"`
}

// Bundle is a downloaded GitHub zip (section 6).
type Bundle struct {
	Repo    string `json:"repo"`
	Commit  string `json:"commit"`
	Licence string `json:"licence"`
	File    string `json:"file"`
	SHA256  string `json:"sha256"`
}

// Paths in the build environment for one build.
type Paths struct {
	Work      string // <workdir>/<os-id>
	ISO       string // source ISO, Linux path
	Sums      string // SHA256SUMS, Linux path (optional)
	OutputISO string // Linux path of the built ISO
	// The user's own picture and icon folder as the build environment sees them ("" when unused).
	BackgroundFile string
	IconFolder     string
	IconZip        string
	GrubBackground string
	Logo           string
	// The user's Windows files, by host path.
	Windows map[string]string
}

// MakeInput builds the engine input from a generated recipe.
func MakeInput(res recipe.Result, p project.Project, paths Paths, bundles []Bundle) (Input, error) {
	r := res.Recipe
	pins, err := theme.LoadPins()
	if err != nil {
		return Input{}, err
	}
	pl := theme.Resolve(pins, p.Source.Release, p.Source.ShellMajor, p.Theme)
	in := Input{
		Work: paths.Work, OutputISO: paths.OutputISO, OS: r.OS,
		Source: InputSource{ISO: paths.ISO, Sums: paths.Sums, SHA256: r.Source.SHA256, Release: r.Source.Release, Suite: r.Source.Suite},
		Theme: InputTheme{ShellMajor: p.Source.ShellMajor, ShellTheme: pl.ShellTheme, GTKName: pl.Names.GTK, IconName: pl.Names.Icons,
			InstallArgs: theme.InstallArgs(p.Theme, pl, "STAGE_OUT/usr/share/themes"), Libadwaita: p.Theme.Libadwaita,
			LibadwaitaArgs: theme.LibadwaitaArgs(p.Theme), IconArgs: theme.IconArgs(p.Theme, "STAGE_OUT/usr/share/icons"),
			UserThemesPkg: pl.UserThemesPkg, BlurInstalled: pl.BlurInstalled, ExtraExtensions: pl.ExtraExtensions,
			AddonPackages: pl.Packages, AddonExtensions: pl.Extensions,
			LoginScreen: pl.LoginScreen, Wallpaper: p.Theme.Wallpaper, FirefoxTheme: p.Theme.FirefoxTheme, FirefoxVariant: "WhiteSur",
			FirefoxDir: theme.FirefoxChromeDir(p.ID), GrubTheme: pl.GrubTheme, GrubDir: theme.GrubThemeDir(p.ID),
			WallpaperLight: p.Theme.WallpaperPath(p.ID, "light"), WallpaperDark: p.Theme.WallpaperPath(p.ID, "dark"),
			Background: p.Theme.Backdrop(), BackgroundFile: paths.BackgroundFile,
			IconPack: p.Theme.Pack(), IconTheme: theme.IconThemeName(p.ID, pl, p.Theme), IconFolder: paths.IconFolder, IconZip: paths.IconZip,
			Color: p.Theme.Color, CursorName: pl.Names.Cursor, GrubBackground: paths.GrubBackground},
		Audio:  InputAudio{Enabled: p.Audio.Enabled, Packages: r.Audio.Packages, Tools: p.Audio.Tools()},
		Legacy: InputLegacy{Packages: r.Legacy.Packages, Options: toMap(r.Legacy.Options), FloorRAMMiB: r.Legacy.Floor.LiveRAMMiB},
		Wine:   InputWine{Enabled: p.Wine.Enabled, Packages: r.Wine.Packages, Hold: r.Wine.Hold, BuildOnly: r.Wine.BuildOnly, I386: r.Wine.I386, Options: toMap(p.Wine)},
		Apps:   InputApps{Ubuntu: r.Apps.Ubuntu}, Bundles: bundles,
		RemoveSnaps: r.RemoveSnaps, RemovePackages: r.RemovePackages, ShellSteps: r.ShellSteps,
		KernelParams: r.KernelParams, Units: r.Units, Overlay: r.Overlay,
		Packages: InputPackages{Snapshot: r.Packages.Snapshot, SnapshotURL: r.Packages.SnapshotURL},
	}
	if r.System != nil {
		o := r.System.Options
		in.System = InputSystem{Branding: o.Branding, Name: p.Name, Logo: paths.Logo, LogoExt: o.LogoExt(), Language: o.Language,
			Keyboard: o.Keyboard, Timezone: o.Timezone, Packages: r.System.Packages, LiveParams: r.System.LiveParams}
	}
	if r.Windows != nil {
		in.Windows.Enabled = true
		for _, l := range []struct {
			dir   string
			items []windows.Item
		}{{windows.InstallersDir, r.Windows.Installers}, {windows.ProgramsDir, r.Windows.Programs}} {
			for _, it := range l.items {
				in.Windows.Files = append(in.Windows.Files, InputFile{Source: paths.Windows[it.Source], Dest: l.dir + "/" + it.File, SHA256: it.SHA256})
			}
		}
	}
	if p.Theme.Pack() == theme.IconsIcons27 {
		in.Theme.IconMap = theme.Icons27Map()
	}
	if blur, ok := pins.Get("blur-my-shell"); ok {
		in.Theme.BlurUUID, in.Theme.BlurTag = blur.UUID, blur.Tag
	}
	if p.Wine.Yabridge {
		in.Wine.YabridgeVersion = wine.YabridgeVersion
	}
	for _, pin := range r.Pins {
		ip := InputPin{ID: pin.ID, URL: pin.URL, Tag: pin.Tag, Commit: pin.Commit, SHA256: pin.SHA256, Licence: pin.Licence,
			Suite: pin.Suite, Archs: pin.Archs, Packages: pin.Packages, Key: pin.Key}
		switch {
		case pin.Kind == "vendored" || pin.Kind == "aptrepo":
			ip.Kind = pin.Kind
		case pin.ID == "winehq-key":
			ip.Kind, ip.Fingerprint = "key", wine.KeyFingerprint
		case pin.Commit != "":
			ip.Kind = "git"
		default:
			ip.Kind = "file"
		}
		in.Pins = append(in.Pins, ip)
	}
	return in, nil
}

// Resolve STAGE_OUT placeholders: the engine replaces nothing itself, so the theme stage's
// output directory is fixed here relative to the work directory.
func (in *Input) fixStagePaths() {
	out := path.Join(in.Work, "theme-stage", "out")
	for _, l := range [][]string{in.Theme.InstallArgs, in.Theme.IconArgs} {
		for i, a := range l {
			l[i] = strings.Replace(a, "STAGE_OUT", out, 1)
		}
	}
}

func toMap(v any) map[string]any {
	b, _ := json.Marshal(v)
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	return m
}

// JSON renders the input (stage paths fixed).
func (in Input) JSON() ([]byte, error) {
	in.Theme.InstallArgs = append([]string(nil), in.Theme.InstallArgs...)
	in.Theme.IconArgs = append([]string(nil), in.Theme.IconArgs...)
	in.fixStagePaths()
	b, err := json.MarshalIndent(in, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// OverlayFiles returns the overlay set, for writing under input/overlay/<layer><path>.
func OverlayFiles(res recipe.Result) overlay.Set { return res.Overlay }
