// Package recipe turns a project into build-recipe.yml: a typed model of our own schema, a
// deterministic generator, a validator, and an atomic writer that refuses to write without a
// confirmation token (brief sections 5 and 14, Phase 3; rule 3).
package recipe

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"isobuilder/internal/audio"
	"isobuilder/internal/legacy"
	"isobuilder/internal/overlay"
	"isobuilder/internal/project"
	"isobuilder/internal/release"
	"isobuilder/internal/system"
	"isobuilder/internal/theme"
	"isobuilder/internal/updates"
	"isobuilder/internal/validate"
	"isobuilder/internal/windows"
	"isobuilder/internal/wine"
)

// SchemaID names this recipe format. It is ours, not Vib's.
const SchemaID = "isobuilder/recipe/v1"

// FileName is the recipe's file name under <project>/<os-id>/.
const FileName = "build-recipe.yml"

// OS identifies the built system.
type OS struct {
	Name     string `yaml:"name" json:"name"`
	ID       string `yaml:"id" json:"id"`
	Version  string `yaml:"version" json:"version"`
	ISOLabel string `yaml:"iso_label" json:"iso_label"`
}

// Packages pins the apt archive state the build installs from (D-031).
type Packages struct {
	Snapshot    string `yaml:"snapshot,omitempty"`     // YYYYMMDDTHHMMSSZ
	SnapshotURL string `yaml:"snapshot_url,omitempty"` // shown at the gate; used for the build only
}

// Source is the stock ISO.
type Source struct {
	ISO            string `yaml:"iso"`
	SHA256         string `yaml:"sha256"`
	Release        string `yaml:"release"`
	Suite          string `yaml:"suite"`
	GnomeShell     string `yaml:"gnome_shell_major"`
	InstallSources string `yaml:"install_sources_form"`
}

// AptSource is one apt line. Locked lines are the section 5 lines, shown verbatim.
type AptSource struct {
	Line           string `yaml:"line"`
	Trust          string `yaml:"trust"` // "stable official" or "custom signed"
	Locked         bool   `yaml:"locked"`
	KeyFingerprint string `yaml:"key_fingerprint,omitempty"`
}

// Pin is one fetched input.
type Pin struct {
	ID      string `yaml:"id" json:"id"`
	Kind    string `yaml:"kind,omitempty" json:"kind,omitempty"` // "vendored" for a zip shipped in engine/vendor
	URL     string `yaml:"url" json:"url"`
	Tag     string `yaml:"tag,omitempty" json:"tag,omitempty"`
	Commit  string `yaml:"commit,omitempty" json:"commit,omitempty"`
	SHA256  string `yaml:"sha256,omitempty" json:"sha256,omitempty"`
	Licence string `yaml:"licence" json:"licence"`
	// Kind "aptrepo" (D-031): packages of a signed apt repository, resolved through its index and
	// cached by sha256; Key names the key pin that signs the index.
	Suite    string   `yaml:"suite,omitempty" json:"suite,omitempty"`
	Archs    []string `yaml:"archs,omitempty" json:"archs,omitempty"`
	Packages []string `yaml:"packages,omitempty" json:"packages,omitempty"`
	Key      string   `yaml:"key,omitempty" json:"key,omitempty"`
}

// Step is one build step with a stable id (section 7 lists the theme ids).
type Step struct {
	ID    string `yaml:"id" json:"id"`
	Stage string `yaml:"stage" json:"stage"` // engine script that runs it
	Does  string `yaml:"does" json:"does"`
}

// OverlayRef lists a generated file by path and hash; the content is shown at the gate and
// written by the engine.
type OverlayRef struct {
	Path    string `yaml:"path" json:"path"`
	Mode    string `yaml:"mode" json:"mode"`
	Layer   string `yaml:"layer" json:"layer"`
	Feature string `yaml:"feature" json:"feature"`
	Source  string `yaml:"source" json:"source"`
	SHA256  string `yaml:"sha256" json:"sha256"`
}

// Theme section.
type Theme struct {
	Options            theme.Options `yaml:"options"`
	GTKTheme           string        `yaml:"gtk_theme"`
	IconTheme          string        `yaml:"icon_theme"`
	CursorTheme        string        `yaml:"cursor_theme"`
	ShellTheme         bool          `yaml:"whitesur_shell_theme"`
	BlurInstalled      bool          `yaml:"blur_my_shell_installed"`
	BlurEnabled        bool          `yaml:"blur_my_shell_enabled"`
	UserThemesPkg      string        `yaml:"user_themes_package"`
	EnabledExtensions  string        `yaml:"enabled_extensions"`
	AddonExtensions    []string      `yaml:"addon_extensions"`
	AddonPackages      []string      `yaml:"addon_packages"`
	AccentColor        string        `yaml:"accent_color,omitempty"`
	DisabledExtensions []string      `yaml:"disabled_extensions,omitempty"`
	LoginScreen        bool          `yaml:"login_screen_theme"`
	Wallpaper          bool          `yaml:"wallpaper"`
	FirefoxTheme       bool          `yaml:"firefox_theme"`
	GrubTheme          bool          `yaml:"grub_theme"`
	FlatpakTheme       bool          `yaml:"flatpak_theme"`
}

// Audio section.
type Audio struct {
	Options      audio.Options `yaml:"options"`
	KernelParams []string      `yaml:"kernel_params"`
	Packages     []string      `yaml:"packages"`
	Swappiness   int           `yaml:"swappiness"`
}

// Legacy section.
type Legacy struct {
	Options  legacy.Options `yaml:"options"`
	Packages []string       `yaml:"packages"`
	Floor    legacy.Floor   `yaml:"hardware_floor"`
}

// Wine section.
type Wine struct {
	Options        wine.Options `yaml:"options"`
	Packages       []string     `yaml:"packages"`
	Hold           []string     `yaml:"hold"`
	I386           bool         `yaml:"i386"`
	BuildOnly      []string     `yaml:"build_only,omitempty"`
	KeyFingerprint string       `yaml:"key_fingerprint,omitempty"`
}

// System section.
type System struct {
	Options    system.Options `yaml:"options"`
	Packages   []string       `yaml:"packages,omitempty"`
	LiveParams []string       `yaml:"live_kernel_params,omitempty"` // for the ISO's boot menu only
}

// Apps section.
type Apps struct {
	Ubuntu []string            `yaml:"ubuntu"`
	GitHub []project.GitHubApp `yaml:"github"`
}

// Recipe is build-recipe.yml.
type Recipe struct {
	Schema         string              `yaml:"schema"`
	OS             OS                  `yaml:"os"`
	Source         Source              `yaml:"source"`
	Sources        []AptSource         `yaml:"apt_sources"`
	Pins           []Pin               `yaml:"pins"`
	Theme          Theme               `yaml:"theme"`
	Audio          Audio               `yaml:"audio"`
	Legacy         Legacy              `yaml:"legacy"`
	Wine           Wine                `yaml:"wine"`
	Windows        *windows.Options    `yaml:"windows,omitempty"`
	System         *System             `yaml:"system,omitempty"`
	Apps           Apps                `yaml:"apps"`
	Updates        updates.Options     `yaml:"updates"`
	Packages       Packages            `yaml:"packages,omitempty"`
	PenguinsEggs   bool                `yaml:"penguins_eggs"`
	RemoveSnaps    []string            `yaml:"remove_snaps"`
	RemovePackages []string            `yaml:"remove_packages"`
	ShellSteps     []project.ShellStep `yaml:"shell_steps"`
	KernelParams   []string            `yaml:"kernel_params"`
	Units          []string            `yaml:"enable_units"`
	Overlay        []OverlayRef        `yaml:"overlay_files"`
	Steps          []Step              `yaml:"steps"`
	Redistribution string              `yaml:"redistribution_notice"`
}

// SnapshotURL is the snapshot.ubuntu.com archive the build uses in place of archive.ubuntu.com and
// security.ubuntu.com (V3, D-031).
func SnapshotURL(ts string) string { return "https://snapshot.ubuntu.com/ubuntu/" + ts }

// LockedLines returns the three official apt lines for a suite, verbatim (section 5).
func LockedLines(suite string) []string {
	return []string{
		"deb http://archive.ubuntu.com/ubuntu/ " + suite + " main restricted universe multiverse",
		"deb http://archive.ubuntu.com/ubuntu/ " + suite + "-updates main restricted universe multiverse",
		"deb http://security.ubuntu.com/ubuntu/ " + suite + "-security main restricted universe multiverse",
	}
}

// RedistributionNotice is shown before building an ISO meant for sharing (rule 10, S41).
const RedistributionNotice = "This ISO is a modified Ubuntu. It is no longer signed by Canonical. If you share it, " +
	"follow Canonical's intellectual property policy (https://ubuntu.com/legal/intellectual-property-policy): " +
	"do not present it as Ubuntu or as endorsed by Canonical, and remove or replace Ubuntu trademarks where the policy asks for it."

// Result bundles the generator output.
type Result struct {
	Recipe   Recipe
	Overlay  overlay.Set
	Problems []string // blocking problems found while generating (also shown by the compat page)
}

// Generate builds the recipe and overlay files from a project. It is deterministic: the same
// project gives the same bytes.
func Generate(p project.Project) (Result, error) {
	pins, err := theme.LoadPins()
	if err != nil {
		return Result{}, err
	}
	var res Result
	r := &res.Recipe
	r.Schema = SchemaID
	r.OS = OS{Name: p.Name, ID: p.ID, Version: p.Version, ISOLabel: p.ISOLabel}
	r.Source = Source{ISO: filepath.ToSlash(p.Source.ISO), SHA256: p.Source.SHA256, Release: p.Source.Release,
		Suite: p.Source.Suite, GnomeShell: p.Source.ShellMajor, InstallSources: p.Source.InstallSources}
	if p.Packages.Snapshot != "" {
		r.Packages = Packages{Snapshot: p.Packages.Snapshot, SnapshotURL: SnapshotURL(p.Packages.Snapshot)}
	}
	for _, l := range LockedLines(p.Source.Suite) {
		r.Sources = append(r.Sources, AptSource{Line: l, Trust: "stable official", Locked: true})
	}
	for _, c := range p.CustomSources {
		r.Sources = append(r.Sources, AptSource{Line: "deb " + c.URI + " " + c.Suite + " " + strings.Join(c.Components, " "),
			Trust: "custom signed", KeyFingerprint: c.KeyFingerprint})
	}
	// Theme (always).
	pl := theme.Resolve(pins, p.Source.Release, p.Source.ShellMajor, p.Theme)
	chosen := map[string]bool{}
	for _, e := range pl.Extensions {
		chosen[e.ID] = true
	}
	for _, c := range pins.Components {
		if c.ID == "blur-my-shell" && p.Theme.OmitBlur {
			continue
		}
		if c.Option != "" && !chosen[c.ID] { // add-on extension not chosen or not for this Shell
			continue
		}
		if c.ID == "grub2-themes" && !pl.GrubTheme {
			continue
		}
		kind := ""
		if c.Kind == "vendored" {
			kind = "vendored"
		}
		r.Pins = append(r.Pins, Pin{ID: c.ID, Kind: kind, URL: c.URL, Tag: c.Tag, Commit: c.Commit, SHA256: c.SHA256, Licence: c.Licence})
	}
	if p.Theme.Pack() == theme.IconsIcons27 && p.Theme.IconFolder == "" {
		r.Pins = append(r.Pins, Pin{ID: theme.Icons27Pin, URL: theme.Icons27URL, Commit: theme.Icons27Commit, Licence: "none: Apple's artwork"})
	}
	if id, url, sum, ok := p.Theme.IconZipPin(); ok {
		r.Pins = append(r.Pins, Pin{ID: id, URL: url, SHA256: sum, Licence: "none stated: drawn by the owner of Nix-DAW-OS"})
	}
	for _, f := range pl.Findings {
		if f.Severity == theme.Error {
			res.Problems = append(res.Problems, f.Message)
		}
	}
	r.Theme = Theme{Options: p.Theme, GTKTheme: pl.Names.GTK, IconTheme: theme.IconThemeName(p.ID, pl, p.Theme), CursorTheme: pl.Names.Cursor,
		ShellTheme: pl.ShellTheme, BlurInstalled: pl.BlurInstalled, BlurEnabled: pl.BlurEnabled, UserThemesPkg: pl.UserThemesPkg,
		EnabledExtensions: "Ubuntu's own list from /usr/share/gnome-shell/modes/ubuntu.json + " + strings.Join(pl.ExtraExtensions, ", "),
		AddonPackages:     pl.Packages, AccentColor: pl.AccentColor, DisabledExtensions: pl.DisabledExtensions,
		LoginScreen: pl.LoginScreen, Wallpaper: p.Theme.Wallpaper, FirefoxTheme: p.Theme.FirefoxTheme,
		GrubTheme: pl.GrubTheme, FlatpakTheme: p.Theme.FlatpakTheme}
	for _, e := range pl.Extensions {
		r.Theme.AddonExtensions = append(r.Theme.AddonExtensions, e.UUID)
	}
	res.Overlay.Add(overlay.File{Path: "/usr/share/glib-2.0/schemas/99_" + p.ID + ".gschema.override", Feature: "THM-DEFAULTS",
		Source: "S18, S19, S20, S45", Content: theme.Override(p.ID, pl, p.Theme)})
	res.Overlay = append(res.Overlay, theme.Files(p.ID, pl, p.Theme)...)

	// Legacy (always on) and audio, with the swappiness interplay (section 9).
	swap := 10
	r.Audio = Audio{Options: p.Audio, KernelParams: p.Audio.KernelParams(p.Source.PreemptDynamic), Packages: p.Audio.Packages(), Swappiness: swap}
	res.Overlay = append(res.Overlay, p.Audio.Files(p.ID, p.Source.PreemptDynamic, swap)...)
	r.Legacy = Legacy{Options: p.Legacy, Packages: p.Legacy.Packages(), Floor: legacy.MeasuredFloor}
	res.Overlay = append(res.Overlay, p.Legacy.Files(p.ID, p.Audio.Enabled)...)
	r.KernelParams = r.Audio.KernelParams
	r.Units = append(p.Audio.Units(p.ID), p.Legacy.Units(p.ID, p.Audio.Enabled)...)

	// Name, language and crash restart (D-049).
	if p.System != (system.Options{}) {
		r.System = &System{Options: p.System, Packages: p.System.Packages(), LiveParams: p.System.LiveParams()}
		res.Overlay = append(res.Overlay, p.System.Files(p.ID, p.Name, p.Version)...)
		r.KernelParams = append(append([]string(nil), r.KernelParams...), p.System.KernelParams()...)
	}

	// Automatic updates (UPD-01).
	r.Updates = p.Updates
	res.Overlay = append(res.Overlay, p.Updates.Files(p.ID)...)
	r.Units = append(r.Units, p.Updates.Units(p.ID)...)

	// Wine.
	wr := wine.Resolve(p.Source.Release, p.Wine)
	if !wr.OK {
		res.Problems = append(res.Problems, wr.Problem)
	}
	r.Wine = Wine{Options: p.Wine, Packages: wr.Packages, Hold: wr.Hold, I386: wr.I386}
	if p.Wine.WineASIO && p.Wine.Enabled {
		r.Wine.BuildOnly = wr.BuildOnly
		r.Pins = append(r.Pins, Pin{ID: "wineasio-src", URL: wine.WineASIOURL, Commit: wine.WineASIOCommit, Licence: "LGPL-2.1-or-later"})
	}
	if p.Windows.Used() && p.Wine.Enabled {
		win := p.Windows
		r.Windows = &win
		res.Overlay = append(res.Overlay, p.Windows.Files(p.ID)...)
	}
	if p.Wine.Enabled {
		r.Wine.KeyFingerprint = wine.KeyFingerprint
		r.Pins = append(r.Pins, Pin{ID: "winehq-key", URL: "https://dl.winehq.org/wine-builds/winehq.key", Licence: "n/a (signing key)", SHA256: ""})
		if wr.OK {
			// WineHQ's own packages are cached through its signed index and installed only from the
			// cache (D-031); the rest (winetricks, libraries) comes from Ubuntu at the apt snapshot.
			archs := []string{"amd64"}
			if wr.I386 {
				archs = append(archs, "i386")
			}
			var debs []string
			for _, pk := range append(append([]string(nil), wr.Packages...), wr.BuildOnly...) {
				if strings.Contains(pk, "=") {
					debs = append(debs, pk)
				}
			}
			r.Pins = append(r.Pins, Pin{ID: "winehq-packages", Kind: "aptrepo", URL: wine.RepoURL, Suite: p.Source.Suite,
				Archs: archs, Packages: debs, Key: "winehq-key", Licence: "LGPL-2.1-or-later"})
		}
		// Fetched for the boot test only (97-boot-test.sh puts it in the test copy).
		r.Pins = append(r.Pins, Pin{ID: "wine-sample-exe", URL: wine.SampleExeURL, Tag: wine.SampleExeVersion,
			SHA256: wine.SampleExeSHA256, Licence: "LGPL-2.1-or-later (boot test only, not in the image)"})
		if p.Wine.Yabridge {
			r.Pins = append(r.Pins, Pin{ID: "yabridge", URL: "https://github.com/robbert-vdh/yabridge/releases/download/" + wine.YabridgeVersion + "/yabridge-" + wine.YabridgeVersion + ".tar.gz",
				Tag: wine.YabridgeVersion, SHA256: wine.YabridgeSHA256, Licence: "GPL-3.0"})
		}
		if p.Wine.ILok {
			res.Overlay = append(res.Overlay, ilokFiles(p.ID, p.Wine.Yabridge)...)
			if wine.ILokSupported(p.Source.Release) {
				r.Pins = append(r.Pins, Pin{ID: "wine-ilok-src", URL: "https://gitlab.winehq.org/wine/wine.git",
					Tag: "wine-" + wine.ILokWineVersion, Commit: wine.ILokWineCommit, Licence: "LGPL-2.1-or-later"})
			}
		}
	}
	if p.Audio.Enabled && p.Audio.Rtcqs {
		r.Pins = append(r.Pins, Pin{ID: "rtcqs", URL: "https://files.pythonhosted.org/packages/77/c9/9708271169d5b5a4f7ae1c8ed5ec37247208837df2873d17845c35588aba/rtcqs-0.6.7.tar.gz",
			Tag: "0.6.7", SHA256: "8561b27a45491563fb47e0fcd26fbba2a5d3241fde125269202cad4c9a680bce", Licence: "MIT"})
	}

	// Apps.
	for _, a := range p.UbuntuApps {
		r.Apps.Ubuntu = append(r.Apps.Ubuntu, a.Name)
	}
	sort.Strings(r.Apps.Ubuntu)
	r.Apps.GitHub = append(r.Apps.GitHub, p.GitHubApps...)
	sort.Slice(r.Apps.GitHub, func(i, j int) bool { return r.Apps.GitHub[i].Repo < r.Apps.GitHub[j].Repo })
	if len(r.Apps.GitHub) > 0 {
		res.Overlay = append(res.Overlay, bundleFiles(p.ID)...)
	}
	r.PenguinsEggs = p.PenguinsEggs
	if p.PenguinsEggs {
		res.Problems = append(res.Problems, "Penguins' Eggs has not passed a booted-ISO check on this release yet (SC8, U12), so it cannot be built.")
	}
	r.RemoveSnaps = append(append([]string(nil), p.Legacy.RemoveSnaps...), p.RemoveSnaps...)
	r.RemovePackages = append(append([]string(nil), p.Legacy.RemovePackages...), p.RemovePackages...)
	r.ShellSteps = p.ShellSteps
	for _, f := range p.ExtraFiles {
		res.Overlay.Add(overlay.File{Path: f.Path, Mode: f.Mode, Feature: "PLN-EXTRA", Source: "user", Content: f.Content})
	}
	if p.Redistribute {
		r.Redistribution = RedistributionNotice
	}

	res.Overlay = res.Overlay.Sorted()
	if err := res.Overlay.Validate(); err != nil {
		return res, err
	}
	for _, f := range res.Overlay {
		h := sha256.Sum256([]byte(f.Content))
		r.Overlay = append(r.Overlay, OverlayRef{Path: f.Path, Mode: f.Mode, Layer: f.Layer, Feature: f.Feature, Source: f.Source, SHA256: hex.EncodeToString(h[:])})
	}
	r.Steps = steps(p, pl)
	return res, nil
}

func ilokFiles(osID string, yabridge bool) overlay.Set {
	var s overlay.Set
	s.Add(overlay.File{Path: "/etc/xdg/autostart/" + osID + "-ilok-setup.desktop", Feature: "WIN-ILOK", Source: "SC7, S55",
		Content: "[Desktop Entry]\nType=Application\nName=Set up iLok License Manager (experimental)\nExec=/usr/libexec/" + osID + "/ilok-setup\nOnlyShowIn=GNOME;ubuntu:GNOME;\nNoDisplay=true"})
	s.Add(overlay.File{Path: "/usr/libexec/" + osID + "/ilok-setup", Mode: "0755", Feature: "WIN-ILOK", Source: "SC7, S55", Content: ILokScript(osID, yabridge)})
	s.Add(overlay.File{Path: "/usr/bin/wine-ilok", Mode: "0755", Feature: "WIN-ILOK", Source: "SC7", Content: WineILokScript})
	if yabridge {
		// yabridge starts its Wine host with $WINELOADER when it is set (yabridge 5.1.1,
		// src/plugin/utils.cpp), and passes the plugin's own prefix in WINEPREFIX. The selector
		// runs Wine 9.4 for plugins in the iLok prefix and the system Wine for every other
		// plugin. Wine itself resets WINELOADER to its own path when it starts
		// (dlls/ntdll/unix/loader.c), so only programs that read it first (yabridge) see it.
		sel := "/usr/libexec/" + osID + "/wine-select"
		s.Add(overlay.File{Path: sel, Mode: "0755", Feature: "WIN-ILOK-YABRIDGE", Source: "S54 (yabridge WINELOADER)", Content: WineSelectScript})
		s.Add(overlay.File{Path: "/etc/environment.d/90-" + osID + "-yabridge-ilok.conf", Feature: "WIN-ILOK-YABRIDGE", Source: "environment.d(5)",
			Content: "# yabridge: plugins in the iLok prefix (~/.wine-ilok) run under Wine " + wine.ILokWineVersion + ".\nWINELOADER=" + sel + "\n"})
		s.Add(overlay.File{Path: "/etc/profile.d/90-" + osID + "-yabridge-ilok.sh", Feature: "WIN-ILOK-YABRIDGE", Source: "environment.d(5)",
			Content: "# yabridge: plugins in the iLok prefix (~/.wine-ilok) run under Wine " + wine.ILokWineVersion + " (also for DAWs started from a terminal).\nexport WINELOADER=" + sel + "\n"})
	}
	return s
}

// WineILokScript runs a Windows program in the iLok prefix with Wine 9.4: use it for iLok
// License Manager and for the installers of iLok-protected plugins.
var WineILokScript = `#!/bin/sh
# Run a Windows program with the iLok Wine (` + wine.ILokWineVersion + `) in the iLok prefix.
# Example: wine-ilok ~/Downloads/PluginInstaller.exe
export WINEPREFIX="${WINEPREFIX:-$HOME/.wine-ilok}"
exec /opt/wine-` + wine.ILokWineVersion + `/bin/wine "$@"
`

// WineSelectScript is yabridge's WINELOADER: Wine 9.4 for the iLok prefix, else the system Wine.
var WineSelectScript = `#!/bin/sh
# yabridge's Wine loader (WINELOADER): plugins in the iLok prefix run with the iLok Wine
# (` + wine.ILokWineVersion + `), as iLok License Manager does; every other plugin uses the system Wine.
prefix="${WINEPREFIX:-$HOME/.wine}"
case "${prefix%/}" in
  "$HOME/.wine-ilok") w=/opt/wine-` + wine.ILokWineVersion + `/bin/wine ;;
  *) w=/usr/bin/wine ;;
esac
unset WINELOADER
exec "$w" "$@"
`

func bundleFiles(osID string) overlay.Set {
	var s overlay.Set
	s.Add(overlay.File{Path: "/etc/xdg/autostart/" + osID + "-desktop-bundles.desktop", Feature: "GH-PLACE", Source: "S30",
		Content: "[Desktop Entry]\nType=Application\nName=Copy GitHub app bundles to the desktop\nExec=/usr/libexec/" + osID + "/desktop-bundles\nNoDisplay=true"})
	s.Add(overlay.File{Path: "/usr/libexec/" + osID + "/desktop-bundles", Mode: "0755", Feature: "GH-PLACE", Source: "S30", Content: BundleScript(osID)})
	return s
}

// BundleScript is the first-login fallback (section 6): if the zips are not already on the
// desktop (for example because the desktop folder is localized), copy them from
// /usr/share/<os-id>/desktop-bundles into the XDG desktop directory (S30). Runs once per user.
func BundleScript(osID string) string {
	return `#!/bin/sh
set -u
stamp="${XDG_CONFIG_HOME:-$HOME/.config}/` + osID + `/desktop-bundles.done"
[ -e "$stamp" ] && exit 0
src=/usr/share/` + osID + `/desktop-bundles
desk=$(xdg-user-dir DESKTOP 2>/dev/null || echo "$HOME/Desktop")
[ -n "$desk" ] && [ "$desk" != "$HOME" ] || desk="$HOME/Desktop"
mkdir -p "$desk" "$(dirname "$stamp")"
for z in "$src"/*.zip; do
  [ -e "$z" ] || continue
  [ -e "$desk/$(basename "$z")" ] || cp "$z" "$desk/"
done
touch "$stamp"
`
}

// ILokScript runs once at first login. PACE's installer is not bundled (its licence does not
// allow redistribution, docs/licences.md); the script asks for consent, fetches nothing on its
// own, and tells the user how to run the installer they supply.
func ILokScript(osID string, yabridge bool) string {
	plugins := ""
	if yabridge {
		// The iLok prefix's plugin folders are handed to yabridge before the question below, so
		// plugins installed there with wine-ilok show up in the DAW and run under Wine 9.4
		// (wine-select), whatever the user answers.
		plugins = `p="$HOME/.wine-ilok/drive_c/Program Files"
for d in "$p/Steinberg/VstPlugins" "$p/Common Files/VST3" "$p/Common Files/CLAP"; do
  mkdir -p "$d" && yabridgectl add "$d" >/dev/null 2>&1
done
# --no-verify: the setup check runs yabridge's host in the default Wine prefix, which creates
# ~/.wine at login and opens Wine's Mono installer window (U5 boot screenshot).
yabridgectl sync --no-verify >/dev/null 2>&1
`
	}
	return `#!/bin/sh
# iLok License Manager under Wine is EXPERIMENTAL (SC7): it is not known to work.
set -u
stamp="${XDG_CONFIG_HOME:-$HOME/.config}/` + osID + `/ilok-setup.done"
[ -e "$stamp" ] && exit 0
mkdir -p "$(dirname "$stamp")"
` + plugins + `if zenity --question --title="iLok License Manager (experimental)" --text="iLok License Manager needs PACE's installer, which cannot be shipped with this system, and it is not known to work under Wine.\n\nChoose the installer you downloaded from ilok.com to try it in Wine?" 2>/dev/null; then
  f=$(zenity --file-selection --title="Choose the iLok License Manager installer" --file-filter="*.exe *.msi" 2>/dev/null) || f=""
  if [ -n "$f" ]; then
    sha256sum "$f" > "${stamp%.done}.sha256"
    # iLok has its own Wine and prefix, apart from the system's Wine.
    wine=/opt/wine-` + wine.ILokWineVersion + `/bin/wine
    export WINEPREFIX="$HOME/.wine-ilok"
    case "$f" in *.msi) "$wine" msiexec /i "$f" ;; *) "$wine" "$f" ;; esac
  fi
fi
touch "$stamp"
`
}

func steps(p project.Project, pl theme.Plan) []Step {
	s := []Step{
		{"verify-source", "05-verify.sh", "check the ISO against SHA256SUMS and its signature"},
		{"analyze", "00-analyze.sh", "read the ISO with xorriso and record release, layers and boot setup"},
		{"extract", "10-extract.sh", "extract the ISO tree, unsquash and merge the layers"},
		{"fetch-pinned", "15-fetch.sh", "fetch every pinned input and check its hash"},
		{"chroot-up", "20-chroot-up.sh", "bind /dev, /proc, /sys, a temporary resolv.conf and policy-rc.d"},
		{"whitesur-theme", "30-theme.sh", "build WhiteSur GTK outside the image and copy it to /usr/share/themes"},
		{"whitesur-icons", "30-theme.sh", "copy the WhiteSur icon theme to /usr/share/icons"},
		{"whitesur-cursors", "30-theme.sh", "copy the WhiteSur cursors to /usr/share/icons"},
		{"gnome-user-themes", "30-theme.sh", "install " + pl.UserThemesPkg + " from the Ubuntu archive"},
		{"ubuntu-dock-tuning", "30-theme.sh", "tune Ubuntu Dock through the vendor override (no Dash to Dock)"},
	}
	if pl.BlurInstalled {
		s = append(s, Step{"blur-my-shell", "30-theme.sh", "install the pinned Blur my Shell release system-wide and compile its schema"})
	}
	if len(pl.Packages) > 0 {
		s = append(s, Step{"theme-addon-packages", "30-theme.sh", "install " + strings.Join(pl.Packages, ", ") + " from the Ubuntu archive"})
	}
	if len(pl.Extensions) > 0 {
		var ids []string
		for _, e := range pl.Extensions {
			ids = append(ids, e.ID)
		}
		s = append(s, Step{"theme-addon-extensions", "30-theme.sh", "install the pinned add-on extensions system-wide: " + strings.Join(ids, ", ")})
	}
	if pl.LoginScreen {
		s = append(s, Step{"theme-login-screen", "30-theme.sh", "build the WhiteSur login screen resource and register it as the gdm-theme alternative"})
	}
	if p.Theme.Pack() == theme.IconsIcons27 {
		from := "the pinned commit of " + theme.Icons27URL
		if p.Theme.IconFolder != "" {
			from = "your folder " + p.Theme.IconFolder
		}
		s = append(s, Step{"theme-icon-pack", "30-theme.sh", "make an icon theme over WhiteSur from the pictures in " + from})
	}
	if pack := p.Theme.Pack(); pack == theme.IconsCustom {
		s = append(s, Step{"theme-icon-pack", "30-theme.sh", "make icon themes from your zip " + p.Theme.IconZip})
	} else if _, _, _, ok := p.Theme.IconZipPin(); ok {
		s = append(s, Step{"theme-icon-pack", "30-theme.sh", "make icon themes from the pinned " + pack + " pack"})
	}
	if p.Theme.Wallpaper {
		what := map[string]string{theme.BackgroundDAWGTK: "the Ubuntu-DAW (GTK Edition) background",
			theme.BackgroundDAWName: "the Ubuntu-GTK-DAW-ISO-Builder background",
			theme.BackgroundCustom:  "your picture " + p.Theme.BackgroundFile}[p.Theme.Backdrop()]
		if what == "" {
			what = "the builder's own light and dark wallpaper"
		}
		s = append(s, Step{"theme-wallpaper", "30-theme.sh", "install " + what})
	}
	if p.Theme.FirefoxTheme {
		s = append(s, Step{"theme-firefox", "30-theme.sh", "stage WhiteSur's Firefox theme for the first-login copy"})
	}
	if pl.GrubTheme {
		s = append(s, Step{"theme-grub", "30-theme.sh", "install the pinned boot menu theme with the builder's own background"})
	}
	s = append(s,
		Step{"theme-defaults", "30-theme.sh", "write and compile the GSettings vendor override"},
		Step{"theme-skel", "30-theme.sh", "GTK4/libadwaita files in /etc/skel/.config/gtk-4.0"},
		Step{"theme-licences", "30-theme.sh", "licence files and manifest entries"},
	)
	if p.Audio.Enabled {
		s = append(s, Step{"audio-profile", "40-audio.sh", "packages, limits, sysctl, PipeWire, governor, group unit"})
		if p.Audio.Rtcqs {
			s = append(s, Step{"rtcqs", "40-audio.sh", "install the pinned rtcqs release"})
		}
	}
	s = append(s, Step{"legacy-profile", "45-legacy.sh", "adaptive effects, zram"})
	if p.Wine.Enabled {
		s = append(s, Step{"wine", "50-wine.sh", "WineHQ repository with the pinned key, exact versions, hold"})
		if p.Wine.WindowsApps {
			s = append(s, Step{"windows-apps", "50-wine.sh", ".exe/.msi/.lnk open with Wine, binfmt_misc for ./program.exe, msix-install for .msix/.appx (D-032)"})
		}
		if p.Wine.Win32Subsystem {
			s = append(s, Step{"win32-subsystem", "50-wine.sh", "NT sync driver at boot, win32-subsystem tool, kernel32/user32 function check (D-043)"})
		}
		if p.Wine.WineASIO {
			s = append(s, Step{"wineasio", "50-wine.sh", "compile the WineASIO driver in a throw-away copy and register it with Wine (D-047)"})
		}
		if p.Windows.Used() {
			s = append(s, Step{"windows-software", "52-windows.sh", "your Windows installers, programs and parts, and the window that installs them (D-047)"})
		}
		if p.Wine.Yabridge || p.Wine.ILok {
			what := "yabridge release, iLok first-login script"
			if p.Wine.ILok {
				what = "yabridge release, Wine " + wine.ILokWineVersion + " built from source for iLok, iLok first-login script"
			}
			s = append(s, Step{"yabridge-ilok", "55-yabridge-ilok.sh", what})
		}
	}
	if p.System != (system.Options{}) {
		s = append(s, Step{"system-identity", "57-system.sh", "the system's name, logo, language, keyboard and time zone (D-049)"})
	}
	s = append(s,
		Step{"apps", "58-apps.sh", "Ubuntu apps, GitHub bundles, removals, extra files, shell steps"},
		Step{"overlay-files", "58-apps.sh", "install every generated overlay file"},
		Step{"chroot-down", "59-chroot-down.sh", "release binds and temporary files"},
		Step{"manifest", "60-manifest.sh", "dpkg manifests, sizes, component manifest"},
		Step{"live-layer", "65-live-layer.sh", "apply defaults to the live layer"},
		Step{"boot", "70-boot.sh", "kernel parameters in grub.cfg and loopback.cfg"},
		Step{"squash", "80-squash.sh", "mksquashfs the layers and rewrite install-sources.yaml"},
		Step{"iso", "90-iso.sh", "md5sum.txt and xorriso with the source ISO's boot setup"},
		Step{"verify", "95-verify.sh", "ISO structure checks"},
	)
	return s
}

// Marshal renders the recipe as YAML with LF line endings and a header comment.
func Marshal(r Recipe) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("# build-recipe.yml generated by ISO Builder. Written only after the confirmation gate.\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(r); err != nil {
		return nil, err
	}
	enc.Close()
	return buf.Bytes(), nil
}

// Unmarshal parses a recipe, rejecting unknown fields.
func Unmarshal(b []byte) (Recipe, error) {
	var r Recipe
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	err := dec.Decode(&r)
	return r, err
}

var (
	idRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	versionRe = regexp.MustCompile(`^[0-9]{4}\.[0-9]{2}\.[0-9]{2}(\.[0-9]+)?$`)
	labelRe   = regexp.MustCompile(`^[A-Za-z0-9 ._-]+$`)
	stepIDRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	hex64Re   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// MaxLabel is the ISO volume label limit (section 4).
const MaxLabel = 32

// Validate checks a recipe. All problems are returned together.
func Validate(r Recipe) error {
	var errs []string
	add := func(f string, a ...any) { errs = append(errs, fmt.Sprintf(f, a...)) }
	if r.Schema != SchemaID {
		add("schema: %q, want %q", r.Schema, SchemaID)
	}
	if strings.TrimSpace(r.OS.Name) == "" || utf8.RuneCountInString(r.OS.Name) > 64 {
		add("os.name: 1–64 characters")
	}
	if !idRe.MatchString(r.OS.ID) {
		add("os.id %q: lower-case letters, digits and '-', starting with a letter or digit, at most 63", r.OS.ID)
	} else if err := validate.FileName(r.OS.ID); err != nil {
		add("os.id: %v", err)
	}
	if !versionRe.MatchString(r.OS.Version) {
		add("os.version %q: use a date like 2026.12.13 (optionally .N)", r.OS.Version)
	}
	if len(r.OS.ISOLabel) == 0 || len(r.OS.ISOLabel) > MaxLabel || !labelRe.MatchString(r.OS.ISOLabel) {
		add("os.iso_label %q: 1–%d characters from A–Z, a–z, 0–9, space, '.', '_' and '-'", r.OS.ISOLabel, MaxLabel)
	} else if strings.HasSuffix(r.OS.ISOLabel, " ") || strings.HasSuffix(r.OS.ISOLabel, ".") {
		add("os.iso_label %q: no trailing space or dot (Windows)", r.OS.ISOLabel)
	}
	if _, ok := release.Get(r.Source.Release); !ok {
		add("source.release %q: only %s are supported", r.Source.Release, release.SupportedList())
	}
	if !hex64Re.MatchString(r.Source.SHA256) {
		add("source.sha256: the ISO has not been verified")
	}
	if s := r.Packages.Snapshot; s != "" {
		// snapshot.ubuntu.com serves the archive from 2023-03-01 on (V3).
		if t, err := time.Parse(project.SnapshotFormat, s); err != nil || s < "20230301T000000Z" {
			add("packages.snapshot %q: a UTC time like 20261220T093000Z, from 20230301T000000Z on", s)
		} else if t.After(time.Now().Add(time.Hour)) {
			add("packages.snapshot %q: the time is in the future", s)
		}
	}
	locked := LockedLines(r.Source.Suite)
	n := 0
	for _, s := range r.Sources {
		if s.Locked {
			if n >= len(locked) || s.Line != locked[n] || s.Trust != "stable official" {
				add("apt_sources: locked line %d was changed", n+1)
			}
			n++
		} else if s.KeyFingerprint == "" {
			add("apt_sources: custom source %q has no signing key", s.Line)
		}
	}
	if n != len(locked) {
		add("apt_sources: the three locked official lines must be present")
	}
	seen := map[string]bool{}
	for _, st := range r.Steps {
		if !stepIDRe.MatchString(st.ID) || seen[st.ID] {
			add("steps: id %q is invalid or repeated", st.ID)
		}
		seen[st.ID] = true
	}
	for _, id := range []string{"whitesur-theme", "whitesur-icons", "whitesur-cursors", "gnome-user-themes", "ubuntu-dock-tuning", "theme-defaults", "theme-skel", "theme-licences"} {
		if !seen[id] {
			add("steps: theme step %q is missing (rule 2)", id)
		}
	}
	keys := map[string]bool{}
	for _, p := range r.Pins {
		if p.ID == "winehq-key" {
			keys[p.ID] = true
		}
	}
	for _, p := range r.Pins {
		if p.Kind == "aptrepo" {
			// Pinned by the signed index: a key pin, a suite and exact versions (D-031).
			if !keys[p.Key] || p.Suite == "" || len(p.Packages) == 0 {
				add("pins: %s needs a key pin, a suite and packages (rule 4)", p.ID)
			}
			for _, pk := range p.Packages {
				if n, v, ok := strings.Cut(pk, "="); !ok || n == "" || v == "" {
					add("pins: %s: %q has no exact version (rule 4)", p.ID, pk)
				}
			}
			continue
		}
		if p.Commit == "" && p.SHA256 == "" && p.ID != "winehq-key" {
			add("pins: %s has neither a commit SHA nor a sha256 (rule 4)", p.ID)
		}
	}
	if err := r.Theme.Options.Validate(); err != nil {
		add("%v", err)
	}
	if err := r.Audio.Options.Validate(); err != nil {
		add("%v", err)
	}
	if err := r.Legacy.Options.Validate(); err != nil {
		add("%v", err)
	}
	if r.System != nil {
		if err := r.System.Options.Validate(); err != nil {
			add("%v", err)
		}
	}
	if r.Windows != nil {
		if err := r.Windows.Validate(); err != nil {
			add("%v", err)
		}
	}
	for _, s := range r.ShellSteps {
		if !stepIDRe.MatchString(s.ID) || strings.TrimSpace(s.Run) == "" {
			add("shell_steps: %q needs an id and a command", s.ID)
		}
	}
	if len(errs) > 0 {
		return &ValidationError{Problems: errs}
	}
	return nil
}

// ValidationError lists every problem.
type ValidationError struct{ Problems []string }

func (e *ValidationError) Error() string {
	return "recipe is invalid:\n  - " + strings.Join(e.Problems, "\n  - ")
}

// Token proves the user confirmed exactly these bytes at the gate (page 10) or with --confirm.
type Token struct {
	SHA256 string
}

// Confirm issues a token for the bytes shown to the user.
func Confirm(shown []byte) Token {
	h := sha256.Sum256(shown)
	return Token{SHA256: hex.EncodeToString(h[:])}
}

// ErrNotConfirmed is returned when the gate was not passed or the bytes changed after it.
var ErrNotConfirmed = errors.New("build-recipe.yml was not written: the recipe was not confirmed at the gate (rule 3)")

// Write writes data to <projectDir>/<os-id>/build-recipe.yml atomically, keeping a .bak, only
// when tok matches data. It returns the path written.
func Write(projectDir, osID string, data []byte, tok *Token) (string, error) {
	if tok == nil || tok.SHA256 != Confirm(data).SHA256 {
		return "", ErrNotConfirmed
	}
	if bytes.Contains(data, []byte("\r")) {
		return "", errors.New("recipe contains a carriage return")
	}
	path := filepath.Join(projectDir, osID, FileName)
	return path, project.AtomicWrite(path, data, 0o644)
}
