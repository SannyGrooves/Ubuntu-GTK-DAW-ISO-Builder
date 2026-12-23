// Package windows is the user's own Windows software on the image (D-047): plug-in installers that
// run one after another, programs that get a menu entry, and Windows parts through winetricks. The
// files stay on the user's disk; the recipe names each by path and sha256, and engine/52-windows.sh
// copies them only when the hash still matches. In the image engine/windows does the work.
//
// Taken from Nix-DAW-OS (github.com/SannyGrooves/Nix-DAW-OS, commit 77c993d) and adapted to Ubuntu.
package windows

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"isobuilder/internal/overlay"
)

// Paths in the image; engine/windows/plugins.py reads ImageDir.
const (
	ToolDir       = "/usr/lib/windows-plugins"
	ImageDir      = "/usr/share/windows-programs"
	InstallersDir = ImageDir + "/installers"
	ProgramsDir   = ImageDir + "/programs"
)

// Item is one file of the user.
type Item struct {
	Name   string `yaml:"name" json:"name"`     // shown in the menu and the installer window
	File   string `yaml:"file" json:"file"`     // file name in the image
	Source string `yaml:"source" json:"source"` // host path
	SHA256 string `yaml:"sha256" json:"sha256"`
	Size   int64  `yaml:"size" json:"size"`
	// Installers only.
	Kind       string `yaml:"kind,omitempty" json:"kind"`              // what made the installer (Kinds)
	Switches   string `yaml:"switches,omitempty" json:"switches"`      // typed by the user; "" uses the kind's own
	FirstStart bool   `yaml:"first_start,omitempty" json:"firstStart"` // install by itself at the first sign-in
}

// Options is the project's Windows software. It needs Wine.
type Options struct {
	Window     bool     `yaml:"installer_window,omitempty" json:"window"` // "Install Windows plug-ins" in the menu
	Parts      []string `yaml:"parts,omitempty" json:"parts"`
	Installers []Item   `yaml:"installers,omitempty" json:"installers"`
	Programs   []Item   `yaml:"programs,omitempty" json:"programs"`
}

// Defaults for new projects: the installer window, and nothing to install yet.
func Defaults() Options { return Options{Window: true} }

// Used reports whether the image gets the installer tools. The window comes with every choice,
// because it is where a failed installation is tried again.
func (o Options) Used() bool {
	return o.Window || len(o.Parts)+len(o.Installers)+len(o.Programs) > 0
}

// Part is a Windows component winetricks downloads from its maker at the first sign-in.
type Part struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Why  string `json:"why"`
}

// Parts offered; plugins.py names the same ones.
var Parts = []Part{
	{"vcrun2022", "Visual C++ 2015-2022", "Most plug-ins and programs made since 2015 need it."},
	{"vcrun2013", "Visual C++ 2013", "Older plug-ins."},
	{"vcrun2010", "Visual C++ 2010", "Old plug-ins."},
	{"corefonts", "Microsoft fonts", "Arial, Times New Roman and others, for programs that look for them."},
	{"d3dcompiler_47", "Direct3D compiler", "Plug-ins that draw with Direct3D 11."},
	{"dxvk", "DXVK", "Direct3D 9 to 11 through Vulkan. Helps plug-in windows that stay black."},
}

// Kinds are the installer makers whose switches for an installation without questions are known.
var Kinds = map[string]string{"msi": "Windows Installer", "inno": "Inno Setup", "nsis": "NSIS", "burn": "WiX",
	"advanced": "Advanced Installer", "installshield": "InstallShield", "other": "unknown kind"}

var fileRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()+-]{0,119}$`)

var shaRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

func ending(file string) string { return strings.ToLower(filepath.Ext(file)) }

// Validate checks the options.
func (o Options) Validate() error {
	known := map[string]bool{}
	for _, p := range Parts {
		known[p.ID] = true
	}
	seen := map[string]bool{}
	for _, p := range o.Parts {
		if !known[p] || seen[p] {
			return fmt.Errorf("windows.parts: %q is not offered or listed twice", p)
		}
		seen[p] = true
	}
	check := func(list string, items []Item, endings ...string) error {
		files := map[string]bool{}
		for _, it := range items {
			if n := strings.TrimSpace(it.Name); n == "" || n != it.Name || len(n) > 80 || strings.ContainsFunc(n, func(r rune) bool { return r < ' ' || r == 0x7f }) {
				return fmt.Errorf("windows.%s: %q needs a name of 1 to 80 characters", list, it.File)
			}
			ok := false
			for _, e := range endings {
				ok = ok || ending(it.File) == e
			}
			if !ok || !fileRe.MatchString(it.File) {
				return fmt.Errorf("windows.%s: %q: the file name needs one of %v and only letters, digits, spaces and ._()+-", list, it.File, endings)
			}
			if k := strings.ToLower(it.File); files[k] {
				return fmt.Errorf("windows.%s: two files are named %s", list, it.File)
			} else {
				files[k] = true
			}
			if it.Source == "" || !shaRe.MatchString(it.SHA256) || it.Size <= 0 {
				return fmt.Errorf("windows.%s: %s has no path, size or sha256; add the file again", list, it.File)
			}
			if len(it.Switches) > 200 || strings.ContainsAny(it.Switches, "\r\n\x00") {
				return fmt.Errorf("windows.%s: %s: the switches must be one line of at most 200 characters", list, it.File)
			}
			if _, ok := Kinds[it.Kind]; list == "installers" && !ok {
				return fmt.Errorf("windows.installers: %s has the unknown kind %q; add the file again", it.File, it.Kind)
			}
		}
		return nil
	}
	if err := check("installers", o.Installers, ".exe", ".msi"); err != nil {
		return err
	}
	return check("programs", o.Programs, ".exe")
}

// NeedsQuestions lists the installers marked for the first sign-in that cannot run without
// questions: nobody knows their switches, and none are typed.
func (o Options) NeedsQuestions() []string {
	var l []string
	for _, it := range o.Installers {
		if it.FirstStart && it.Kind == "other" && it.Switches == "" {
			l = append(l, it.Name)
		}
	}
	return l
}

// Bytes is the size of every file the image gets.
func (o Options) Bytes() int64 {
	var n int64
	for _, it := range append(append([]Item(nil), o.Installers...), o.Programs...) {
		n += it.Size
	}
	return n
}

// Files returns the overlay files: the catalogue, the menu entries and the first-start entry.
func (o Options) Files(osID string) overlay.Set {
	var s overlay.Set
	if !o.Used() {
		return s
	}
	type entry struct {
		Name       string `json:"name"`
		File       string `json:"file"`
		SHA256     string `json:"sha256"`
		Switches   string `json:"switches,omitempty"`
		FirstStart bool   `json:"firstStart,omitempty"`
	}
	cat := struct {
		Installers []entry  `json:"installers"`
		Parts      []string `json:"parts"`
	}{[]entry{}, append([]string{}, o.Parts...)}
	first := len(o.Parts) > 0
	for _, it := range o.Installers {
		cat.Installers = append(cat.Installers, entry{it.Name, it.File, it.SHA256, it.Switches, it.FirstStart})
		first = first || it.FirstStart
	}
	b, _ := json.MarshalIndent(cat, "", "  ")
	s.Add(overlay.File{Path: ImageDir + "/catalog.json", Feature: "WIN-PLUGINS", Source: "Nix-DAW-OS", Content: string(b)})
	s.Add(overlay.File{Path: "/usr/share/applications/windows-plugins.desktop", Feature: "WIN-PLUGINS", Source: "Nix-DAW-OS",
		Content: "[Desktop Entry]\nType=Application\nName=Install Windows plug-ins\nComment=Run many .exe and .msi installers, one after another\n" +
			"Exec=/usr/bin/windows-plugins-window\nIcon=system-software-install\nCategories=AudioVideo;Audio;"})
	if first {
		// Skips itself in the live session, which forgets everything (plugins.py).
		s.Add(overlay.File{Path: "/etc/xdg/autostart/" + osID + "-windows-plugins.desktop", Feature: "WIN-FIRSTSTART", Source: "Nix-DAW-OS",
			Content: "[Desktop Entry]\nType=Application\nName=Install your Windows programs\nExec=/usr/bin/windows-plugins first-start\nNoDisplay=true"})
	}
	for _, it := range o.Programs {
		s.Add(overlay.File{Path: "/usr/share/applications/" + osID + "-windows-" + slug(it.File) + ".desktop", Feature: "WIN-PROGRAMS", Source: "user",
			Content: "[Desktop Entry]\nType=Application\nName=" + strings.ReplaceAll(it.Name, `\`, `\\`) + "\nComment=Windows program\n" +
				"Exec=wine \"" + ProgramsDir + "/" + it.File + "\"\nIcon=application-x-ms-dos-executable\nCategories=Utility;"})
	}
	return s
}

func slug(file string) string {
	return strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(file), "-"), "-")
}

// ErrNotWindows is returned for a file that is no Windows program.
var ErrNotWindows = errors.New("this is not a Windows program (.exe or .msi)")

// Inspect reads a file the user picked: name, size, sha256 and what made the installer.
func Inspect(path string) (Item, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return Item{}, err
	}
	f, err := os.Open(abs)
	if err != nil {
		return Item{}, err
	}
	defer f.Close()
	k, err := Kind(f)
	if err != nil {
		return Item{}, fmt.Errorf("%s: %w", filepath.Base(abs), err)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return Item{}, err
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return Item{}, err
	}
	base := filepath.Base(abs)
	want := ".exe"
	if k == "msi" {
		want = ".msi"
	}
	if ending(base) != want {
		return Item{}, fmt.Errorf("%s: %w", base, ErrNotWindows)
	}
	return Item{Name: DisplayName(base), File: safeFile(base), Source: abs, SHA256: hex.EncodeToString(h.Sum(nil)), Size: n, Kind: k}, nil
}

func safeFile(base string) string {
	ext := filepath.Ext(base)
	stem := regexp.MustCompile(`[^A-Za-z0-9 ._()+-]+`).ReplaceAllString(strings.TrimSuffix(base, ext), "_")
	stem = strings.TrimLeft(stem, " ._()+-")
	if len(stem) > 100 {
		stem = stem[:100]
	}
	if stem == "" {
		stem = "program"
	}
	return stem + strings.ToLower(ext)
}

// DisplayName turns "Surge_XT-1.3.4-Setup.exe" into "Surge XT 1.3.4".
func DisplayName(base string) string {
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	var words []string
	for _, w := range strings.FieldsFunc(stem, func(r rune) bool { return r == '_' || r == '-' || r == ' ' }) {
		switch strings.ToLower(w) {
		case "setup", "installer", "install", "win", "win64", "windows", "x64", "x86", "64bit", "amd64":
		default:
			words = append(words, strings.Map(func(r rune) rune {
				if r < ' ' || r == 0x7f {
					return -1
				}
				return r
			}, w))
		}
	}
	n := strings.Join(words, " ")
	if n == "" {
		n = "Windows program"
	}
	if r := []rune(n); len(r) > 60 {
		n = strings.TrimSpace(string(r[:60]))
	}
	return n
}
