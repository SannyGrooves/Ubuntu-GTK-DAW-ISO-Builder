// Package release is the one table of Ubuntu releases the builder accepts as a source ISO
// (decision D-027). Everything that used to ask "is this 24.04 or 26.04?" asks here instead:
// the source check, the recipe check, the compatibility findings, the theme resolver and the
// Wine table. engine/lib/analyze.py keeps its own list because the engine runs in the build
// environment without Go (D-030); a test keeps the two in step.
package release

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Info describes one Ubuntu release.
type Info struct {
	Version string `json:"version"` // as .disk/info writes it: 24.04 (the point release is dropped)
	Suite   string `json:"suite"`   // archive suite: noble
	Name    string `json:"name"`    // Noble Numbat
	Shell   string `json:"shell"`   // GNOME Shell major of the stock desktop ISO
	LTS     bool   `json:"lts"`     // long-term support; the others are interim ("normal") releases
	// Tier 1 and 2 are the releases the builder was built and booted on (24.04 LTS and 26.04 LTS).
	// Tier 3 runs through the same engine but has never been booted by the authors: experimental.
	Tier int `json:"tier"`
	// EOL is the month standard support ends (YYYY-MM) for interim releases, which get nine months.
	// It is empty for an LTS: look up the exact date at ubuntu.com/about/release-cycle.
	EOL string `json:"eol,omitempty"`
	// UserThemesPackage is the archive package that carries the User Themes extension.
	UserThemesPackage string `json:"-"`
}

// all lists the releases from 24.04 to 26.10, oldest first.
var all = []Info{
	{Version: "24.04", Suite: "noble", Name: "Noble Numbat", Shell: "46", LTS: true, Tier: 1, UserThemesPackage: "gnome-shell-extensions"},
	{Version: "24.10", Suite: "oracular", Name: "Oracular Oriole", Shell: "47", Tier: 3, EOL: "2025-07", UserThemesPackage: "gnome-shell-extension-user-theme"},
	{Version: "25.04", Suite: "plucky", Name: "Plucky Puffin", Shell: "48", Tier: 3, EOL: "2026-01", UserThemesPackage: "gnome-shell-extension-user-theme"},
	{Version: "25.10", Suite: "questing", Name: "Questing Quokka", Shell: "49", Tier: 3, EOL: "2026-07", UserThemesPackage: "gnome-shell-extension-user-theme"},
	{Version: "26.04", Suite: "resolute", Name: "Resolute Raccoon", Shell: "50", LTS: true, Tier: 2, UserThemesPackage: "gnome-shell-extension-user-theme"},
	{Version: "26.10", Suite: "stonking", Name: "Stonking Stingray", Shell: "51", Tier: 3, EOL: "2027-07", UserThemesPackage: "gnome-shell-extension-user-theme"},
}

// All returns every known release, oldest first. The slice is a copy.
func All() []Info { return append([]Info(nil), all...) }

// Get looks a release up by its version ("24.04"). A point release such as "24.04.5" is accepted.
func Get(version string) (Info, bool) {
	if p := strings.Split(version, "."); len(p) > 2 {
		version = p[0] + "." + p[1]
	}
	for _, r := range all {
		if r.Version == version {
			return r, true
		}
	}
	return Info{}, false
}

// Experimental reports whether the release is outside the two tested LTS releases.
func (i Info) Experimental() bool { return i.Tier >= 3 }

// Kind is "LTS" or "interim".
func (i Info) Kind() string {
	if i.LTS {
		return "LTS"
	}
	return "interim"
}

// Label is how the release is written for people: "24.04 LTS" or "26.10 (interim)".
func (i Info) Label() string {
	if i.LTS {
		return i.Version + " LTS"
	}
	return i.Version + " (interim)"
}

// EOLReached reports whether standard support has ended at the given time. An LTS never reports
// true here: its date is not stored (see Info.EOL).
func (i Info) EOLReached(now time.Time) bool {
	if i.EOL == "" {
		return false
	}
	p := strings.SplitN(i.EOL, "-", 2)
	if len(p) != 2 {
		return false
	}
	y, err1 := strconv.Atoi(p[0])
	m, err2 := strconv.Atoi(p[1])
	if err1 != nil || err2 != nil {
		return false
	}
	return !now.Before(time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC))
}

// Ptyxis reports whether the release's own terminal is Ptyxis (from 25.10) and not GNOME Terminal.
func Ptyxis(version string) bool { return version >= "25.10" } // YY.MM sorts as text

// SupportedList is the list of accepted releases for an error message.
func SupportedList() string {
	var s []string
	for _, r := range all {
		s = append(s, r.Label())
	}
	return strings.Join(s, ", ")
}

// UnsupportedError is the message for a release that is not in the table.
func UnsupportedError(version string) error {
	return fmt.Errorf("Ubuntu %q is not supported; use a stock Ubuntu Desktop ISO of: %s", version, SupportedList())
}
