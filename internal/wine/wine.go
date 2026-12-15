// Package wine is the shared Wine install for "Windows .exe apps" and the audio profile
// (brief section 10, SC5–SC7). The version is a parameter; a version a release cannot install
// is never swapped silently (rule 7): Resolve returns the options instead.
//
// Evidence (Appendix B3 and docs/phases/phase-06-wine.md, 2026-12-13):
//   - WineHQ noble: amd64 + i386; wine-staging 9.8 … 12.0~rc2 (9.21~noble-1 included);
//     winehq-stable 10.0.0.0 and 11.0.0.0.
//   - WineHQ resolute: amd64 only; wine-staging 11.7 … 12.0~rc2; winehq-stable 11.0.0.0~resolute-1.
//   - Wine 5.8 is in neither suite (source build only).
//   - yabridge 5.1.1 (latest release): tested with Staging 9.21; 9.22 and 10.x do not work (S54).
//   - WineHQ key fingerprint D43F640145369C51D786DDEA76F1A20FF987672F (wine-bugs 54773, read 2026-12-13).
package wine

import (
	"fmt"
	"strconv"
	"strings"
)

// KeyFingerprint is WineHQ's repository signing key (S52). The engine refuses a key file whose
// fingerprint differs.
const KeyFingerprint = "D43F640145369C51D786DDEA76F1A20FF987672F"

// YabridgeVersion is the only yabridge release offered (SC6).
const YabridgeVersion = "5.1.1"

// YabridgeSHA256 is the release tarball's sha256 (yabridge-5.1.1.tar.gz, read 2026-12-13, U11).
const YabridgeSHA256 = "d11f0307412b5566b09a75ed4aa191266db56d22f4de4d20e4fbde6296cd1a47"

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
}

// Defaults returns the SC5 proposal for a release: Staging 9.21 with yabridge where WineHQ still
// carries 9.21 (24.04 only), otherwise the newest winehq-stable the suite has.
func Defaults(release string) Options {
	if release == "24.04" {
		return Options{Enabled: true, Branch: "staging", Version: "9.21", Source: "winehq", Yabridge: true}
	}
	if s, ok := Suites[release]; ok && len(s.Stable) > 0 {
		return Options{Enabled: true, Branch: "stable", Version: s.Stable[len(s.Stable)-1], Source: "winehq"}
	}
	return Options{Enabled: true, Branch: "staging", Version: "9.21", Source: "winehq", Yabridge: true}
}

// Suite facts per release.
type Suite struct {
	Codename   string
	I386       bool
	StagingMin string // inclusive
	StagingMax string
	Stable     []string
}

// Suites is the WineHQ availability table (Appendix B3).
var Suites = map[string]Suite{
	"24.04": {Codename: "noble", I386: true, StagingMin: "9.8", StagingMax: "12.0", Stable: []string{"10.0.0.0", "11.0.0.0"}},
	// 24.10 to 25.10 and 26.10 (D-027), read from dl.winehq.org/wine-builds/ubuntu/dists/<suite>/main/binary-<arch>/Packages on 2026-12-15.
	"24.10": {Codename: "oracular", I386: true, StagingMin: "9.20", StagingMax: "10.12", Stable: []string{"10.0.0.0"}},
	"25.04": {Codename: "plucky", I386: true, StagingMin: "10.6", StagingMax: "11.1", Stable: []string{"10.0.0.0", "11.0.0.0"}},
	"25.10": {Codename: "questing", I386: false, StagingMin: "10.17", StagingMax: "11.12", Stable: []string{"10.0.0.0", "11.0.0.0"}},
	"26.04": {Codename: "resolute", I386: false, StagingMin: "11.7", StagingMax: "12.0", Stable: []string{"11.0.0.0"}},
	"26.10": {Codename: "stonking", I386: false, StagingMin: "11.20", StagingMax: "12.0", Stable: []string{"11.0.0.0"}},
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
	Problem  string   `json:"problem,omitempty"`
	Choices  []Choice `json:"choices,omitempty"`
	Notes    []string `json:"notes,omitempty"`
}

// cmpVer compares dotted numeric versions ("9.21" < "9.22" < "10.0"); "~rcN" counts as before
// the release.
func cmpVer(a, b string) int {
	pa, pb := strings.Split(strings.SplitN(a, "~", 2)[0], "."), strings.Split(strings.SplitN(b, "~", 2)[0], ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// Available reports whether WineHQ's suite for the release carries branch/version.
func Available(release, branch, version string) bool {
	s, ok := Suites[release]
	if !ok {
		return false
	}
	switch branch {
	case "staging":
		return cmpVer(version, s.StagingMin) >= 0 && cmpVer(version, s.StagingMax) <= 0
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
	var pk, hold []string
	switch o.Branch {
	case "staging":
		pk = []string{"winehq-staging=" + pv, "wine-staging=" + pv, "wine-staging-amd64=" + pv}
		if s.I386 {
			pk = append(pk, "wine-staging-i386:i386="+pv)
		}
	case "stable":
		pk = []string{"winehq-stable=" + pv, "wine-stable=" + pv, "wine-stable-amd64=" + pv}
		if s.I386 {
			pk = append(pk, "wine-stable-i386:i386="+pv)
		}
	}
	for _, p := range pk {
		hold = append(hold, strings.SplitN(p, "=", 2)[0])
	}
	r := Resolution{OK: true, Packages: append(pk, "winetricks"), Hold: hold, I386: s.I386}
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
