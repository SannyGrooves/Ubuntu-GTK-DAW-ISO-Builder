// Package wine is the shared Wine install for "Windows .exe apps" and the audio profile
// (brief section 10, SC5–SC7). The version is a parameter; a version a release cannot install
// is never swapped silently (rule 7): Resolve returns the options instead.
//
// Evidence (Appendix B3 and docs/phases/phase-06-wine.md, 2026-12-13):
//   - WineHQ noble: amd64 + i386; wine-staging 9.8 … 12.0~rc2 (9.21~noble-1 included);
//     winehq-stable 10.0.0.0 and 11.0.0.0.
//   - WineHQ resolute: amd64 only, no "-amd64" split packages (questing and stonking alike);
//     wine-staging 11.7 … 12.0~rc2; winehq-stable 11.0.0.0~resolute-1.
//   - Wine 5.8 is in neither suite (source build only).
//   - yabridge 5.1.1 (latest release): tested with Staging 9.21; 9.22 and 10.x do not work (S54).
//   - WineHQ key fingerprint D43F640145369C51D786DDEA76F1A20FF987672F (wine-bugs 54773, read 2026-12-13).
package wine

import (
	"fmt"
	"slices"
	"strings"
)

// iLok License Manager gets its own Wine, built from the official 9.4 source tag (WineHQ has no
// 9.4 package for these releases) and installed next to the project's Wine.
const (
	ILokWineVersion = "9.4"
	ILokWineCommit  = "1719aef8cbc99994ec93848ae6e9e29e5c4beb78" // tag wine-9.4, gitlab.winehq.org/wine/wine, read 2026-12-15
	ILokNotice      = "Only Ubuntu 24.04 to 25.04 supports this: their Universe repository has Wine 9.0~repack-4build3. Higher versions of Ubuntu (newer than 25.04) won't work."
)

// ILokSupported reports whether iLok is offered on the release.
func ILokSupported(release string) bool { return release >= "24.04" && release <= "25.04" }

// KeyFingerprint is WineHQ's repository signing key (S52). The engine refuses a key file whose
// fingerprint differs.
const KeyFingerprint = "D43F640145369C51D786DDEA76F1A20FF987672F"

// RepoURL is WineHQ's Ubuntu repository (S52).
const RepoURL = "https://dl.winehq.org/wine-builds/ubuntu"

// YabridgeVersion is the only yabridge release offered (SC6).
const YabridgeVersion = "5.1.1"

// YabridgeSHA256 is the release tarball's sha256 (yabridge-5.1.1.tar.gz, read 2026-12-13, U11).
const YabridgeSHA256 = "d11f0307412b5566b09a75ed4aa191266db56d22f4de4d20e4fbde6296cd1a47"

// The sample .exe the boot test runs under Wine (U4): 7-Zip's reduced standalone console
// program, LGPL-2.1-or-later, a 32-bit console PE (read 2026-12-21). It goes only into the
// boot-test copy of the ISO, never into the product image.
const (
	SampleExeVersion = "26.00"
	SampleExeURL     = "https://github.com/ip7z/7zip/releases/download/" + SampleExeVersion + "/7zr.exe"
	SampleExeSHA256  = "4bec0bc59836a890a11568b58bd12a3e7b23a683557340562da211b6088058ba"
)

// YabridgeTestedWine is the Wine yabridge 5.1.1's README names as tested (S54, master README).
const YabridgeTestedWine = "9.21"

// Options of the Wine feature.
type Options struct {
	Enabled  bool   `yaml:"enabled" json:"enabled"`
	Branch   string `yaml:"branch" json:"branch"`   // staging | stable
	Version  string `yaml:"version" json:"version"` // upstream version, e.g. 9.21 or 11.0.0.0
	Source   string `yaml:"source" json:"source"`   // winehq | source-build
	Yabridge bool   `yaml:"yabridge" json:"yabridge"`
	ILok     bool   `yaml:"ilok" json:"ilok"` // experimental, off by default (SC7)
	// WindowsApps makes Windows programs work like native apps (D-032): .exe, .msi, .lnk and .bat
	// open with Wine from the file manager, "./setup.exe" runs through binfmt_misc, and .msix/.appx
	// packages install into Wine with msix-install. On by default; it needs Wine.
	WindowsApps bool `yaml:"windows_apps" json:"windowsApps"`
	// Win32Subsystem adds the layers below and around Wine's Windows DLLs (D-043): the kernel's NT
	// synchronisation driver at boot, the win32-subsystem tool, and a build check of kernel32,
	// user32 and the other DLLs against Impossible SDK's function list. On for new projects; a
	// project saved before it existed keeps it off, so its confirmed recipe does not change.
	Win32Subsystem bool `yaml:"win32_subsystem" json:"win32Subsystem"`
	// WineASIO is an ASIO driver for Windows DAWs that plays through PipeWire (D-047), built from
	// the pinned source against the installed Wine. On for new projects with the audio profile.
	WineASIO bool `yaml:"wineasio,omitempty" json:"wineasio"`
}

// WineASIO's source, the commit after 1.3.0 that Nix-DAW-OS's nixpkgs and both LTS releases build
// (read and compiled 2026-12-23 against Wine Staging 9.21 and Wine Stable 11.0.0.0).
const (
	WineASIOURL    = "https://github.com/wineasio/wineasio.git"
	WineASIOCommit = "b5e668103ad13e6f51f4118ed7090592213e5ca2"
	// WineASIOCLSID is the driver's class; its regsvr.c writes it to HKLM\Software\ASIO\WineASIO.
	WineASIOCLSID = "48D0C522-BFCC-45CC-8B84-17F25F33E6E8"
)

// Defaults returns the SC5 proposal for a release: Staging 9.21 with yabridge where WineHQ still
// carries 9.21 (24.04 only), otherwise the newest winehq-stable the suite has.
func Defaults(release string) Options {
	if release == "24.04" {
		return Options{Enabled: true, Branch: "staging", Version: "9.21", Source: "winehq", Yabridge: true, WindowsApps: true, Win32Subsystem: true, WineASIO: true}
	}
	if s, ok := Suites[release]; ok && len(s.Stable) > 0 {
		return Options{Enabled: true, Branch: "stable", Version: s.Stable[len(s.Stable)-1], Source: "winehq", WindowsApps: true, Win32Subsystem: true, WineASIO: true}
	}
	return Options{Enabled: true, Branch: "staging", Version: "9.21", Source: "winehq", Yabridge: true, WindowsApps: true, Win32Subsystem: true, WineASIO: true}
}

// NTSyncMinWine is the first Wine that uses the kernel's NT sync driver (Wine 10.16's release
// notes, read 2026-12-21). Older versions run the same programs through wineserver instead.
const NTSyncMinWine = "10.16"

// UsesNTSync reports whether WineHQ's build of a Wine version for a release uses /dev/ntsync.
// The version alone does not decide it: Wine must also be built against kernel headers that know
// the driver. WineHQ's noble builds are not (no /dev/ntsync in the wineserver of 10.16, 11.0.0.0,
// 11.23 and 12.0~rc2); its plucky, questing, resolute and stonking builds are (packages read
// 2026-12-21, docs/win32-subsystem.md). WineHQ writes stable releases as 11.0.0.0 and candidates
// as 11.0~rc1; only the first two numbers matter here.
func UsesNTSync(release, version string) bool {
	if s, ok := Suites[release]; !ok || s.Codename == "noble" {
		return false
	}
	var major, minor int
	base, _, _ := strings.Cut(version, "~")
	if n, _ := fmt.Sscanf(base, "%d.%d", &major, &minor); n != 2 {
		return false
	}
	return major > 10 || major == 10 && minor >= 16
}

// NTSyncProposal returns o with the newest stable Wine of the release that uses the NT sync
// driver. yabridge goes off, because it only works with Wine 9.21 (S54). ok is false when the
// release has no such version.
func NTSyncProposal(release string, o Options) (Options, bool) {
	stable := Suites[release].Stable
	for i := len(stable) - 1; i >= 0; i-- {
		if UsesNTSync(release, stable[i]) {
			o.Branch, o.Version, o.Source, o.Yabridge = "stable", stable[i], "winehq", false
			return o, true
		}
	}
	return o, false
}

// Suite facts per release.
type Suite struct {
	Codename   string
	I386       bool
	StagingMin string // inclusive
	StagingMax string
	Stable     []string
	// Staging and Devel are filled from the published table below.
	Staging []string
	Devel   []string
}

// VersionList is what the wizard offers for one release, newest first.
type VersionList struct {
	Stable  []string `json:"stable"`
	Staging []string `json:"staging"`
	Devel   []string `json:"devel"`
	// ILok says whether iLok installation is offered on the release; ILokNotice tells why.
	ILok       bool   `json:"ilok"`
	ILokNotice string `json:"ilokNotice"`
}

// Versions lists the Wine versions for a release.
func Versions(release string) VersionList {
	s, ok := Suites[release]
	if !ok {
		return VersionList{Stable: []string{}, Staging: []string{}, Devel: []string{}}
	}
	newestFirst := func(l []string) []string {
		out := append([]string{}, l...)
		slices.Reverse(out)
		return out
	}
	v := VersionList{Stable: newestFirst(s.Stable), Staging: newestFirst(s.Staging), Devel: newestFirst(s.Devel),
		ILok: ILokSupported(release), ILokNotice: ILokNotice}
	return v
}

// Suites is the WineHQ availability table (Appendix B3).
var Suites = map[string]Suite{
	"24.04": {Codename: "noble", I386: true, StagingMin: "9.8", StagingMax: "12.0~rc2", Stable: []string{"10.0.0.0", "11.0.0.0"}},
	// 24.10 to 25.10 and 26.10 (D-027), read from dl.winehq.org/wine-builds/ubuntu/dists/<suite>/main/binary-<arch>/Packages on 2026-12-15.
	"24.10": {Codename: "oracular", I386: true, StagingMin: "9.20", StagingMax: "10.12", Stable: []string{"10.0.0.0"}},
	"25.04": {Codename: "plucky", I386: true, StagingMin: "10.6", StagingMax: "11.1", Stable: []string{"10.0.0.0", "11.0.0.0"}},
	"25.10": {Codename: "questing", I386: false, StagingMin: "10.17", StagingMax: "11.12", Stable: []string{"10.0.0.0", "11.0.0.0"}},
	"26.04": {Codename: "resolute", I386: false, StagingMin: "11.7", StagingMax: "12.0~rc2", Stable: []string{"11.0.0.0"}},
	"26.10": {Codename: "stonking", I386: false, StagingMin: "11.20", StagingMax: "12.0~rc2", Stable: []string{"11.0.0.0"}},
}

// staging and devel: every version each suite publishes, oldest first (Packages indexes, 2026-12-15).
var published = map[string]struct{ staging, devel string }{
	"noble": {
		staging: "9.8 9.9 9.10 9.11 9.12 9.13 9.14 9.15 9.16 9.17 9.18 9.19 9.20 9.21 9.22 10.0~rc1 10.0~rc2 10.0~rc3 10.0~rc4 10.0~rc5 10.0~rc6 10.0.0 10.1 10.2 10.3 10.4 10.5 10.6 10.7 10.8 10.9 10.10 10.11 10.12 10.13 10.14 10.15 10.16 10.17 10.18 10.19 10.20 11.0~rc1 11.0~rc2 11.0~rc3 11.0~rc4 11.0~rc5 11.0.0 11.1 11.2 11.3 11.4 11.5 11.6 11.7 11.8 11.9 11.10 11.11 11.12 11.13 11.14 11.15 11.16 11.18 11.19 11.20 11.21 11.22 11.23 12.0~rc1 12.0~rc2",
		devel:   "9.8 9.9 9.10 9.11 9.12 9.13 9.14 9.15 9.16 9.17 9.18 9.19 9.20 9.21 9.22 10.0~rc1 10.0~rc2 10.0~rc3 10.0~rc4 10.0~rc5 10.0~rc6 10.0.0 10.1 10.2 10.3 10.4 10.5 10.6 10.7 10.8 10.9 10.10 10.11 10.12 10.13 10.14 10.15 10.16 10.17 10.18 10.19 10.20 11.0~rc1 11.0~rc2 11.0~rc3 11.0~rc4 11.0~rc5 11.0.0 11.1 11.2 11.3 11.4 11.5 11.6 11.7 11.8 11.9 11.10 11.11 11.12 11.13 11.14 11.15 11.16 11.17 11.18 11.19 11.20 11.21 11.22 11.23 12.0~rc1 12.0~rc2"},
	"oracular": {
		staging: "9.20 9.21 9.22 10.0~rc1 10.0~rc2 10.0~rc3 10.0~rc4 10.0~rc5 10.0~rc6 10.0.0 10.1 10.2 10.3 10.4 10.5 10.6 10.7 10.8 10.9 10.10 10.11 10.12",
		devel:   "9.20 9.21 9.22 10.0~rc1 10.0~rc2 10.0~rc3 10.0~rc4 10.0~rc5 10.0~rc6 10.0.0 10.1 10.2 10.3 10.4 10.5 10.6 10.7 10.8 10.9 10.10 10.11 10.12"},
	"plucky": {
		staging: "10.6 10.7 10.8 10.9 10.10 10.11 10.12 10.13 10.14 10.15 10.16 10.17 10.18 10.19 10.20 11.0~rc1 11.0~rc2 11.0~rc3 11.0~rc4 11.0~rc5 11.0.0 11.1",
		devel:   "10.6 10.7 10.8 10.9 10.10 10.11 10.12 10.13 10.14 10.15 10.16 10.17 10.18 10.19 10.20 11.0~rc1 11.0~rc2 11.0~rc3 11.0~rc4 11.0~rc5 11.0.0 11.1"},
	"questing": {
		staging: "10.17 10.18 10.19 10.20 11.0~rc1 11.0~rc2 11.0~rc3 11.0~rc4 11.0~rc5 11.0.0 11.1 11.2 11.3 11.4 11.5 11.6 11.7 11.8 11.9 11.10 11.11 11.12",
		devel:   "10.17 10.18 10.19 10.20 11.0~rc1 11.0~rc2 11.0~rc3 11.0~rc4 11.0~rc5 11.0.0 11.1 11.2 11.3 11.4 11.5 11.6 11.7 11.8 11.9 11.10 11.11 11.12"},
	"resolute": {
		staging: "11.7 11.8 11.9 11.10 11.11 11.12 11.13 11.14 11.15 11.16 11.18 11.19 11.20 11.21 11.22 11.23 12.0~rc1 12.0~rc2",
		devel:   "11.7 11.8 11.9 11.10 11.11 11.12 11.13 11.14 11.15 11.16 11.17 11.18 11.19 11.20 11.21 11.22 11.23 12.0~rc1 12.0~rc2"},
	"stonking": {
		staging: "11.20 11.21 11.22 11.23 12.0~rc1 12.0~rc2",
		devel:   "11.20 11.21 11.22 11.23 12.0~rc1 12.0~rc2"},
}

func init() {
	for release, s := range Suites {
		s.Staging, s.Devel = strings.Fields(published[s.Codename].staging), strings.Fields(published[s.Codename].devel)
		Suites[release] = s
	}
}

// Choice is an option shown when the requested version cannot be used (rule 7).
type Choice struct {
	Label   string  `json:"label"`
	Options Options `json:"options"`
	Note    string  `json:"note"`
}

// Resolution is the outcome of Resolve.
type Resolution struct {
	OK       bool     `json:"ok"`
	Packages []string `json:"packages"` // apt name=version pairs, held after install
	Hold     []string `json:"hold"`
	I386     bool     `json:"i386"`
	// BuildOnly is fetched with the packages but never installed in the image: Wine's headers and
	// winegcc, for WineASIO.
	BuildOnly []string `json:"buildOnly,omitempty"`
	Problem   string   `json:"problem,omitempty"`
	Choices   []Choice `json:"choices,omitempty"`
	Notes     []string `json:"notes,omitempty"`
}

// Available reports whether WineHQ's suite for the release carries branch/version.
func Available(release, branch, version string) bool {
	s, ok := Suites[release]
	if !ok {
		return false
	}
	switch branch {
	case "staging":
		return slices.Contains(s.Staging, version)
	case "devel":
		return slices.Contains(s.Devel, version)
	case "stable":
		for _, v := range s.Stable {
			if v == version {
				return true
			}
		}
	}
	return false
}

// Resolve checks the options against the release and returns packages or the choices.
func Resolve(release string, o Options) Resolution {
	if !o.Enabled {
		if o.Yabridge || o.ILok {
			return Resolution{Problem: "yabridge and iLok need the Wine feature; switch Wine on or switch them off."}
		}
		return Resolution{OK: true}
	}
	s, ok := Suites[release]
	if !ok {
		return Resolution{Problem: "no WineHQ suite is known for Ubuntu " + release}
	}
	def := Defaults(release)
	def.WindowsApps, def.Win32Subsystem, def.WineASIO = o.WindowsApps, o.Win32Subsystem, o.WineASIO // a proposal changes the Wine version, not the user's other choices
	if o.Source == "source-build" {
		return Resolution{Problem: fmt.Sprintf("Wine %s as a source build is an advanced option: about 1–2 h and 10 GB extra on a 4-core machine. It is not implemented in this version, so it cannot be built.", o.Version),
			Choices: choices(release, def, o)}
	}
	if !Available(release, o.Branch, o.Version) {
		return Resolution{Problem: fmt.Sprintf("Wine %s %s is not in WineHQ's %s suite.", o.Branch, o.Version, s.Codename),
			Choices: choices(release, def, o)}
	}
	if o.Yabridge {
		if release != "24.04" {
			return Resolution{Problem: "yabridge is offered only on 24.04: no released yabridge works with the Wine that " + release + " can install (SC6).",
				Choices: []Choice{{Label: "Build without yabridge", Options: withYabridge(o, false)}}}
		}
		if o.Branch != "staging" || o.Version != YabridgeTestedWine {
			return Resolution{Problem: fmt.Sprintf("yabridge %s was tested with Wine Staging %s; Wine 9.22 and 10.x do not work with it (S54).", YabridgeVersion, YabridgeTestedWine),
				Choices: []Choice{{Label: "Use Wine Staging " + YabridgeTestedWine, Options: def}, {Label: "Build without yabridge", Options: withYabridge(o, false)}}}
		}
	}
	pv := o.Version + "~" + s.Codename + "-1"
	// Suites with i386 split Wine into one package per architecture. From 25.10 on WineHQ builds
	// WoW64 only: wine-<branch> holds everything and there is no "-amd64" or "-i386" package.
	name := "wine-" + o.Branch
	pk := []string{"winehq-" + o.Branch + "=" + pv, name + "=" + pv}
	if s.I386 {
		pk = append(pk, name+"-amd64="+pv, name+"-i386:i386="+pv)
	}
	var hold []string
	for _, p := range pk {
		hold = append(hold, strings.SplitN(p, "=", 2)[0])
	}
	r := Resolution{OK: true, Packages: append(pk, "winetricks"), Hold: hold, I386: s.I386}
	if o.WineASIO {
		r.BuildOnly = []string{name + "-dev=" + pv}
		r.Packages = append(r.Packages, "pipewire-jack") // the JACK library the driver plays through
	}
	if o.ILok {
		r.Notes = append(r.Notes, "iLok License Manager is experimental (SC7): its installer is fetched with the user's consent at first login and is reported as not working until a booted-ISO launch check passes.")
	}
	return r
}

func withYabridge(o Options, on bool) Options { o.Yabridge = on; return o }

func choices(release string, def Options, o Options) []Choice {
	c := []Choice{{Label: fmt.Sprintf("Use the proposal: Wine %s %s", def.Branch, def.Version), Options: def}}
	newest := Suites[release].StagingMax
	if newest != def.Version {
		alt := def
		alt.Branch, alt.Version, alt.Yabridge = "staging", newest, false
		c = append(c, Choice{Label: "Use Wine Staging " + newest + " (no yabridge)", Options: alt})
	}
	off := o
	off.Enabled, off.Yabridge, off.ILok = false, false, false
	c = append(c, Choice{Label: "Build without Wine", Options: off})
	return c
}
