package compat

import (
	"bufio"
	"strings"
)

// ParseAptSimulation turns `apt-get -s install` output into findings (section 11 check 2):
// unmet dependencies, conflicts and breaks, and removals the install would cause.
func ParseAptSimulation(out string, exitOK bool) []Finding {
	var fs []Finding
	var unmet, removed []string
	sc := bufio.NewScanner(strings.NewReader(out))
	inUnmet := false
	for sc.Scan() {
		l := sc.Text()
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "The following packages have unmet dependencies"):
			inUnmet = true
		case inUnmet && (strings.Contains(t, "Depends:") || strings.Contains(t, "Conflicts:") || strings.Contains(t, "Breaks:") || strings.Contains(t, "PreDepends:")):
			unmet = append(unmet, t)
		case strings.HasPrefix(t, "Remv "):
			removed = append(removed, strings.Fields(t)[1])
		case strings.HasPrefix(t, "E: "):
			inUnmet = false
			if !strings.Contains(t, "Unable to correct problems") {
				unmet = append(unmet, t)
			}
		}
	}
	if len(unmet) > 0 || !exitOK {
		fs = append(fs, Finding{ID: "CMP-APT-UNMET", Check: 2, Severity: Error, Items: unmet,
			Message: "apt cannot install the selection in the image: " + strings.Join(unmet, "; "),
			Fixes:   []string{"Remove the package named first in the list.", "Pick another version or an alternative package."}})
	}
	if len(removed) > 0 {
		sev := Warning
		for _, r := range removed {
			if heldName(r) {
				sev = Error
			}
		}
		fs = append(fs, Finding{ID: "CMP-APT-REMOVES", Check: 13, Severity: sev, Items: removed,
			Message: "Installing the selection would remove: " + strings.Join(removed, ", "),
			Fixes:   []string{"Remove the app that conflicts with these packages."}})
	}
	return fs
}

// VirtualPackage reports a name apt says is virtual and offers its providers.
func VirtualPackage(name string, providers []string) Finding {
	return Finding{ID: "CMP-APT-VIRTUAL", Check: 2, Severity: Warning, Items: append([]string{name}, providers...),
		Message: name + " is a virtual package; apt will pick one of: " + strings.Join(providers, ", "),
		Fixes:   []string{"Select one provider explicitly on page 3."}}
}
