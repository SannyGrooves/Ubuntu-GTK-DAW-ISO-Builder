// Package compat finds every section 11 problem before the confirmation gate. Each finding has a
// severity, the items involved, a plain message and at least one fix; errors block the gate.
// Static runs on the project alone (plus the package index when one is loaded); Simulate adds
// apt's own dependency resolution inside the extracted root.
package compat

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"isobuilder/internal/legacy"
	"isobuilder/internal/project"
	"isobuilder/internal/recipe"
	"isobuilder/internal/release"
	"isobuilder/internal/theme"
	"isobuilder/internal/windows"
	"isobuilder/internal/wine"
)

// Now is the clock the end-of-life check reads; tests replace it.
var Now = time.Now

// Severity of a finding.
type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
	Info    Severity = "info"
)

// Finding is one result.
type Finding struct {
	ID       string   `json:"id"`
	Check    int      `json:"check"` // section 11 item number
	Severity Severity `json:"severity"`
	Items    []string `json:"items,omitempty"`
	Message  string   `json:"message"`
	Fixes    []string `json:"fixes"`
	// FixAction names a one-click fix the wizard can apply (see Apply).
	FixAction string `json:"fixAction,omitempty"`
}

// PackageInfo is what the archive index says about a package (internal/archive fills it).
type PackageInfo struct {
	Name, Version, Component string
	InstalledSizeKB          int64
	Depends                  string
}

// Index answers package lookups; nil means no index is loaded (check 1 is then not run).
type Index interface {
	Lookup(name string) (PackageInfo, bool)
}

// Options for Static.
type Options struct {
	Index Index
}

// HasErrors reports whether any finding blocks the gate.
func HasErrors(fs []Finding) bool {
	for _, f := range fs {
		if f.Severity == Error {
			return true
		}
	}
	return false
}

// Static runs every check that does not need the extracted root.
func Static(p project.Project, res recipe.Result, opt ...Options) []Finding {
	var o Options
	if len(opt) > 0 {
		o = opt[0]
	}
	var out []Finding
	add := func(f Finding) {
		if len(f.Fixes) == 0 {
			f.Fixes = []string{"No change needed."}
		}
		out = append(out, f)
	}
	for _, pr := range res.Problems {
		_ = pr // reported through the specific checks below
	}

	// 1. Packages exist in the suite; restricted and multiverse flagged for redistribution.
	if o.Index == nil {
		if len(p.UbuntuApps) > 0 {
			add(Finding{ID: "CMP-PKG-INDEX", Check: 1, Severity: Warning, Message: "The Ubuntu package index is not loaded, so selected apps were not checked against the archive.",
				Fixes: []string{"Refresh the package index on page 3 (needs network once; cached afterwards)."}})
		}
	} else {
		for _, a := range p.UbuntuApps {
			info, ok := o.Index.Lookup(a.Name)
			if !ok {
				add(Finding{ID: "CMP-PKG-MISSING", Check: 1, Severity: Error, Items: []string{a.Name},
					Message: fmt.Sprintf("%s is not in %s, %s-updates or %s-security for amd64.", a.Name, p.Source.Suite, p.Source.Suite, p.Source.Suite),
					Fixes:   []string{"Remove it from Selected apps.", "Pick a package with a similar name from the search."}, FixAction: "remove-app:" + a.Name})
				continue
			}
			if info.Component == "restricted" || info.Component == "multiverse" {
				add(Finding{ID: "CMP-PKG-REDIST", Check: 11, Severity: Warning, Items: []string{a.Name},
					Message: fmt.Sprintf("%s is in %s: its licence may not allow redistributing it on an ISO.", a.Name, info.Component),
					Fixes:   []string{"Keep it if the ISO is for your own use.", "Remove it before sharing the ISO."}})
			}
			if strings.HasSuffix(a.Name, "-dkms") || strings.Contains(info.Depends, "dkms") {
				add(Finding{ID: "CMP-DKMS", Check: 5, Severity: Warning, Items: []string{a.Name},
					Message: fmt.Sprintf("%s builds a kernel module with DKMS; in the chroot the running kernel is not the image's kernel, so the build may fail or target the wrong kernel.", a.Name),
					Fixes:   []string{"Install it after first boot instead.", "Keep it and check the build log for DKMS errors."}})
			}
		}
	}
	for _, a := range p.UbuntuApps {
		if o.Index == nil && strings.HasSuffix(a.Name, "-dkms") {
			add(Finding{ID: "CMP-DKMS", Check: 5, Severity: Warning, Items: []string{a.Name},
				Message: a.Name + " builds a kernel module with DKMS in the chroot (heuristic).", Fixes: []string{"Install it after first boot instead."}})
		}
	}

	// 3. Release and sources match.
	if rel, ok := release.Get(p.Source.Release); ok {
		if rel.Experimental() {
			add(Finding{ID: "CMP-RELEASE-EXPERIMENTAL", Check: 3, Severity: Warning,
				Message: fmt.Sprintf("Ubuntu %s (%s, GNOME Shell %s) is an experimental source: the builder's engine accepts it, but only 24.04 LTS and 26.04 LTS have been built and booted by its authors (D-027).", rel.Label(), rel.Name, rel.Shell),
				Fixes:   []string{"Build from 24.04 LTS or 26.04 LTS for a tested result.", "Keep going and boot-test the ISO before using it (the verification step runs the same boot tests)."}})
		}
		if rel.EOLReached(Now()) {
			add(Finding{ID: "CMP-RELEASE-EOL", Check: 3, Severity: Warning,
				Message: fmt.Sprintf("Ubuntu %s reached end of life in %s. The build takes its packages from old-releases.ubuntu.com when archive.ubuntu.com no longer serves %s, and the installed system will not get security updates.", rel.Version, rel.EOL, rel.Suite),
				Fixes:   []string{"Use 24.04 LTS or 26.04 LTS, or the newest interim release.", "Keep going only for a machine you will not expose to a network."}})
		}
	}
	for _, c := range p.CustomSources {
		if c.Suite != p.Source.Suite && !strings.HasPrefix(c.Suite, p.Source.Suite+"-") {
			add(Finding{ID: "CMP-SUITE-MISMATCH", Check: 3, Severity: Warning, Items: []string{c.URI + " " + c.Suite},
				Message: fmt.Sprintf("Custom source suite %q does not match the ISO's release (%s). Mixing releases can break upgrades.", c.Suite, p.Source.Suite),
				Fixes:   []string{"Use the " + p.Source.Suite + " suite of that repository.", "Remove the source."}})
		}
	}

	// 4 and 13. Installer safety and held packages.
	for _, n := range append(append([]string(nil), p.RemovePackages...), p.Legacy.RemovePackages...) {
		if legacy.Protected(n) || heldName(n) {
			add(Finding{ID: "CMP-INSTALLER-REMOVE", Check: 4, Severity: Error, Items: []string{n},
				Message: n + " is needed by the installer, the kernel or the boot loader and cannot be removed.", Fixes: []string{"Take it off the removal list."}, FixAction: "unremove:" + n})
		}
	}
	for _, n := range append(append([]string(nil), p.RemoveSnaps...), p.Legacy.RemoveSnaps...) {
		if legacy.Protected(n) {
			add(Finding{ID: "CMP-SNAP-SEED", Check: 4, Severity: Error, Items: []string{n},
				Message: "The " + n + " snap is part of the installer seed and must stay.", Fixes: []string{"Take it off the snap removal list."}, FixAction: "unremove-snap:" + n})
		}
	}
	if p.Source.Release >= "26.04" { // YY.MM sorts as text; an informational note, nothing here removes the kernel
		add(Finding{ID: "CMP-OFFLINE-KERNEL", Check: 4, Severity: Info, Message: p.Source.Release + ": linux-generic and its headers stay in the image so an offline install does not crash (Cubic wiki note).",
			Fixes: []string{"No change needed: nothing in this recipe removes them."}})
	}

	// 6. Penguins' Eggs.
	if p.PenguinsEggs {
		add(Finding{ID: "CMP-EGGS", Check: 6, Severity: Error, Message: "Penguins' Eggs has not passed a booted-ISO check on Ubuntu " + p.Source.Release + " (SC8, U12).",
			Fixes: []string{"Leave Penguins' Eggs out.", "Install it from its own release after first boot."}, FixAction: "eggs-off"})
	}

	// 7. Wine.
	wr := wine.Resolve(p.Source.Release, p.Wine)
	if !wr.OK {
		var fixes []string
		for _, c := range wr.Choices {
			fixes = append(fixes, c.Label)
		}
		add(Finding{ID: "CMP-WINE", Check: 7, Severity: Error, Message: wr.Problem, Fixes: fixes, FixAction: "wine-proposal"})
	}
	// WineHQ's winehq-* packages declare Conflicts with Ubuntu's own Wine, so apt cannot install
	// both, and the build would only find out at the apps stage.
	if p.Wine.Enabled {
		for _, a := range p.UbuntuApps {
			switch a.Name {
			case "wine", "wine-amd64", "wine-i386":
				add(Finding{ID: "CMP-WINE-UBUNTU", Check: 7, Severity: Error, Items: []string{a.Name},
					Message: "Ubuntu's " + a.Name + " package cannot be installed next to the WineHQ Wine that the Wine feature installs.",
					Fixes:   []string{"Remove " + a.Name + " from the Ubuntu apps; you still get Wine."}, FixAction: "remove-app:" + a.Name})
			}
		}
	}
	if p.Wine.Enabled && p.Wine.Win32Subsystem {
		if f, ok := ntsyncFinding(p); ok {
			add(f)
		}
	}
	if p.Wine.Enabled && p.Wine.ILok && !wine.ILokSupported(p.Source.Release) {
		add(Finding{ID: "CMP-ILOK-RELEASE", Check: 7, Severity: Error, Message: "iLok installation is not available on Ubuntu " + p.Source.Release + ". " + wine.ILokNotice,
			Fixes: []string{"Switch iLok off.", "Start a project from an Ubuntu 24.04 or 25.04 ISO."}, FixAction: "ilok-off"})
	}
	if p.Wine.Enabled && p.Wine.ILok {
		add(Finding{ID: "CMP-ILOK", Check: 7, Severity: Warning, Message: "iLok License Manager is experimental and not known to work under Wine (SC7).",
			Fixes: []string{"Keep it to try at first login.", "Switch it off."}})
	}

	windowsFindings(p, add)

	// 8. Theme stack.
	pins, _ := theme.LoadPins()
	pl := theme.Resolve(pins, p.Source.Release, p.Source.ShellMajor, p.Theme)
	for _, tf := range pl.Findings {
		sev := Severity(tf.Severity)
		f := Finding{ID: "CMP-" + tf.ID, Check: 8, Severity: sev, Message: tf.Message, Fixes: tf.Fixes}
		switch tf.ID {
		case "THM-BLUR-SHELL":
			f.FixAction = "omit-blur"
		case "THM-LOGIN":
			f.FixAction = "login-screen-off"
		}
		add(f)
	}
	if p.Theme.Wallpaper && p.Theme.Backdrop() == theme.BackgroundCustom && p.Theme.CustomExt() == "" {
		add(Finding{ID: "CMP-BACKGROUND", Check: 8, Severity: Error, Message: "\"My own picture\" is chosen as the background, but no JPG or PNG file is given.",
			Fixes: []string{"Pick a picture on page 6.", "Choose another background."}})
	}
	if p.Theme.IconPack == "custom" && p.Theme.IconZip == "" {
		add(Finding{ID: "CMP-ICON-ZIP", Check: 8, Severity: Error, Message: "\"My own icons\" is chosen as the icon pack, but no zip file is given.",
			Fixes: []string{"Pick the zip file on page 6.", "Choose another icon pack."}, FixAction: "icons-default"})
	}
	if err := p.System.Validate(); err != nil {
		add(Finding{ID: "CMP-SYSTEM-OPTION", Check: 8, Severity: Error, Message: err.Error(), Fixes: []string{"Correct it on page 6, Look and feel."}})
	}
	if err := p.Theme.Validate(); err != nil {
		add(Finding{ID: "CMP-THEME-OPTION", Check: 8, Severity: Error, Message: err.Error(), Fixes: []string{"Pick one of the listed values on page 6."}})
	}
	if p.Source.ShellMajor == "" {
		add(Finding{ID: "CMP-NO-SHELL", Check: 8, Severity: Error, Message: "No GNOME Shell was found in the ISO; the theme stack needs a GNOME desktop.",
			Fixes: []string{"Use an Ubuntu Desktop ISO (not Server or a flavour)."}})
	}

	// 9. Audio.
	if p.Audio.Enabled {
		if err := p.Audio.Validate(); err != nil {
			add(Finding{ID: "CMP-AUDIO-OPTION", Check: 9, Severity: Error, Message: err.Error(), Fixes: []string{"Correct the option on page 8, Kernel adjustments."}})
		}
		if p.Audio.PreemptFull && !p.Source.PreemptDynamic {
			add(Finding{ID: "CMP-PREEMPT", Check: 9, Severity: Warning, Message: "The ISO's kernel has no CONFIG_PREEMPT_DYNAMIC, so preempt=full is left out (U4).",
				Fixes: []string{"No change needed: threadirqs is still applied."}})
		}
		if p.Audio.MitigationsOff {
			add(Finding{ID: "CMP-MITIGATIONS", Check: 9, Severity: Warning, Message: "mitigations=off disables CPU security mitigations; the system becomes easier to attack (rule 11).",
				Fixes: []string{"Switch mitigations=off off (recommended).", "Keep it only on a machine that runs no untrusted code."}, FixAction: "mitigations-on"})
		}
		if p.Audio.CStateLimit {
			add(Finding{ID: "CMP-CSTATE", Check: 9, Severity: Warning, Message: "The C-state limit keeps the CPU out of deep idle: lower latency, but more power use and heat, and shorter battery life on laptops (S58).",
				Fixes: []string{"Switch the C-state limit off on laptops.", "Keep it on a desktop or studio machine that shows xruns."}, FixAction: "cstate-off"})
		}
		if p.Audio.SMTOff {
			add(Finding{ID: "CMP-SMT", Check: 9, Severity: Warning, Message: "nosmt turns off hyper-threading: steadier DSP load at high load, but fewer CPU threads for everything else (rtcqs, S49).",
				Fixes: []string{"Switch nosmt off unless you see DSP-load spikes.", "Keep it on a machine that shows spikes at high DSP load."}, FixAction: "smt-on"})
		}
		if p.Audio.IdlePoll {
			add(Finding{ID: "CMP-IDLEPOLL", Check: 9, Severity: Warning, Message: "idle=poll never lets the CPU rest: every core runs at full power all the time. The machine gets hot and loud, and a laptop battery empties quickly.",
				Fixes: []string{"Switch it off; DAW mode already keeps the CPU awake while you make music.", "Keep it only on a desktop with good cooling."}, FixAction: "idlepoll-off"})
		}
		if p.Audio.Tickless {
			add(Finding{ID: "CMP-TICKLESS", Check: 9, Severity: Info, Message: "nohz_full stops the timer tick on busy CPU cores. One core keeps the tick for all of them, so a machine with one or two cores gains nothing.",
				Fixes: []string{"No change needed: compare with and without it in the Latency Checker."}})
		}
		if p.Audio.Quantum < 64 {
			add(Finding{ID: "CMP-SMALL-QUANTUM", Check: 9, Severity: Info, Items: []string{"audio.quantum"},
				Message: fmt.Sprintf("%d samples leave the computer %.1f ms for each audio block. Many USB interfaces and larger projects crackle at this size.", p.Audio.Quantum, float64(p.Audio.Quantum)*1000/float64(p.Audio.Rate)),
				Fixes:   []string{"Start at 128 samples and go down while it stays clean."}, FixAction: "quantum-128"})
		}
		if p.Legacy.Lean && p.Audio.Quantum < 256 {
			add(Finding{ID: "CMP-INTERPLAY-QUANTUM", Check: 9, Severity: Warning, Items: []string{"audio.quantum", "legacy.lean"},
				Message: fmt.Sprintf("A lean legacy build targets weak CPUs, which often cannot sustain a %d-sample quantum (section 9).", p.Audio.Quantum),
				Fixes:   []string{"Start at 256 samples."}, FixAction: "quantum-256"})
		}
		if p.Legacy.Zram {
			add(Finding{ID: "CMP-INTERPLAY-SWAP", Check: 9, Severity: Info, Items: []string{"vm.swappiness", "zram"},
				Message: fmt.Sprintf("On machines where zram swap starts (up to %d MiB RAM), swappiness is set to %d instead of 10 (section 9).", p.Legacy.ZramMemLimitMiB, legacy.ZramSwappiness)})
		}
		if p.Source.Release == "24.04" {
			add(Finding{ID: "CMP-LOWLATENCY", Check: 9, Severity: Info, Message: "The lowlatency kernel is not offered on 24.04 (SC9, C1-3): the ISO's own kernel with threadirqs and preempt=full is used."})
		}
	}

	// 10. Legacy.
	if err := p.Legacy.Validate(); err != nil {
		add(Finding{ID: "CMP-LEGACY-OPTION", Check: 10, Severity: Error, Message: err.Error(), Fixes: []string{"Correct the legacy option on page 6."}})
	}
	add(Finding{ID: "CMP-FLOOR", Check: 10, Severity: Info, Message: fmt.Sprintf("Measured floor: CPU %s, live session tested with %d MiB RAM. Effects are reduced automatically below %d MiB or without GPU acceleration.",
		legacy.MeasuredFloor.CPUBaseline, legacy.MeasuredFloor.LiveRAMMiB, legacy.MeasuredFloor.ReducedRAMMiB)})

	// 11. Redistribution.
	if p.Redistribute {
		add(Finding{ID: "CMP-TRADEMARK", Check: 11, Severity: Warning, Message: recipe.RedistributionNotice,
			Fixes: []string{"Read the policy before sharing the ISO.", "Keep the ISO for your own use."}})
	}
	var lic []string
	for _, pin := range res.Recipe.Pins {
		lic = append(lic, pin.ID+": "+pin.Licence)
	}
	for _, g := range p.GitHubApps {
		l := g.Licence
		if l == "" {
			l = "none"
			add(Finding{ID: "CMP-GH-NOLICENCE", Check: 11, Severity: Warning, Items: []string{g.Repo}, Message: g.Repo + " has no licence: you may not be allowed to share it.",
				Fixes: []string{"Remove it before sharing the ISO."}})
		}
		lic = append(lic, g.Repo+": "+l)
	}
	sort.Strings(lic)
	add(Finding{ID: "CMP-LICENCES", Check: 11, Severity: Info, Items: lic, Message: "Licences of the bundled components (details in docs/licences.md)."})

	// 12. Size and time.
	add(Finding{ID: "CMP-ESTIMATE", Check: 12, Severity: Info, Message: Estimate(p, o.Index)})
	return out
}

func heldName(n string) bool {
	for _, p := range []string{"linux-image", "linux-modules", "linux-headers", "linux-generic", "linux-hwe", "linux-signed", "grub-", "shim-", "casper", "subiquity", "ubuntu-desktop-bootstrap", "ubuntu-desktop-provision", "snapd"} {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

// Phase 0 / Phase 11 measurements (docs/test-report.md): a 24.04 build took about 6.5 minutes on
// 4 vCPUs without KVM and produced 6.15 GB; the source ISO is 6.25 GB.
const (
	baseISOBytes   = 6_147_848_192
	baseBuildMins  = 7
	bootTestMins   = 17
	singleLayerDVD = 4_700_000_000
	dualLayerDVD   = 8_500_000_000
)

// Estimate returns the size and time estimate text.
func Estimate(p project.Project, idx Index) string {
	extraKB := int64(0)
	if idx != nil {
		for _, a := range p.UbuntuApps {
			if info, ok := idx.Lookup(a.Name); ok {
				extraKB += info.InstalledSizeKB
			}
		}
	}
	if p.Wine.Enabled {
		extraKB += 900_000 // WineHQ staging amd64+i386 installed size, approx. (Appendix B3)
	}
	// squashfs zstd compresses a desktop root to roughly 40 % of its installed size.
	size := int64(baseISOBytes) + extraKB*1024*40/100
	if p.Wine.Enabled {
		size += p.Windows.Bytes() // installers are compressed already
	}
	media := "fits a dual-layer DVD or a USB stick of 8 GB or more"
	if size <= singleLayerDVD {
		media = "fits a single-layer DVD"
	} else if size > dualLayerDVD {
		media = "needs a USB stick of 16 GB"
	}
	return fmt.Sprintf("Estimated ISO size %.2f GB (%s). Estimated build time %d min plus %d min for the two boot tests on 4 cores without KVM.",
		float64(size)/1e9, media, baseBuildMins+int(extraKB/400_000), bootTestMins)
}

// ntsyncFinding says when the Win32 subsystem's kernel part (D-043) will not be used. Windows
// programs run either way, so it is information and never blocks.
func ntsyncFinding(p project.Project) (Finding, bool) {
	f := Finding{ID: "CMP-WIN32-NTSYNC", Check: 7, Severity: Info}
	switch {
	case p.Source.NTSync == "no":
		f.Message = "Win32 subsystem: the ISO's kernel has no NT synchronisation driver, so Wine does that work itself. Windows programs still run."
		f.Fixes = []string{"No change needed.", "Use an Ubuntu 24.04.5 or 26.04 ISO to get the kernel part."}
	case p.Source.Release == "24.04":
		f.Message = "Win32 subsystem: WineHQ builds Wine for Ubuntu 24.04 without support for the kernel's NT synchronisation driver, so Wine does that work itself. Windows programs still run."
		f.Fixes = []string{"No change needed.", "Start a project from an Ubuntu 26.04 ISO to get the kernel part. yabridge is not offered there."}
	case !wine.UsesNTSync(p.Source.Release, p.Wine.Version):
		f.Message = "Win32 subsystem: Wine " + p.Wine.Version + " does not use the kernel's NT synchronisation driver; Wine " + wine.NTSyncMinWine + " or later does. Windows programs still run."
		to, ok := wine.NTSyncProposal(p.Source.Release, p.Wine)
		if !ok {
			f.Fixes = []string{"No change needed: Ubuntu " + p.Source.Release + " has no stable Wine that uses it."}
			break
		}
		f.FixAction = "win32-ntsync"
		f.Fixes = []string{"Apply the fix for Wine Stable " + to.Version + ".", "Keep Wine " + p.Wine.Version + "."}
	default:
		return f, false
	}
	return f, true
}

// windowsFindings covers the user's Windows software (D-047).
func windowsFindings(p project.Project, add func(Finding)) {
	w := p.Windows
	files := len(w.Installers) + len(w.Programs)
	if !p.Wine.Enabled {
		if files+len(w.Parts) > 0 {
			add(Finding{ID: "CMP-WINDOWS-NOWINE", Check: 7, Severity: Error, Message: "Your Windows programs, installers and parts need Wine, and Wine is off.",
				Fixes: []string{"Switch Wine on.", "Take them off page 5."}, FixAction: "wine-proposal"})
		}
		return
	}
	if err := w.Validate(); err != nil {
		add(Finding{ID: "CMP-WINDOWS-OPTION", Check: 7, Severity: Error, Message: err.Error(), Fixes: []string{"Correct it on page 5, Windows programs."}})
	}
	if q := w.NeedsQuestions(); len(q) > 0 {
		add(Finding{ID: "CMP-WINDOWS-QUESTIONS", Check: 7, Severity: Warning, Items: q,
			Message: "The builder does not know how to run these installers without questions, so they will open their own window at the first sign-in.",
			Fixes:   []string{"Type the maker's switches for a silent installation on page 5.", "Install them from the \"Install Windows plug-ins\" window instead of at the first sign-in."}, FixAction: "windows-ask-later"})
	}
	if len(w.Parts) > 0 {
		add(Finding{ID: "CMP-WINDOWS-PARTS", Check: 7, Severity: Info, Items: w.Parts,
			Message: "Windows parts are downloaded from their makers at the first sign-in, so the installed computer needs the internet then. Without it they are tried again at the next sign-ins."})
	}
	if files > 0 {
		var names []string
		for _, it := range append(append([]windows.Item(nil), w.Installers...), w.Programs...) {
			names = append(names, it.Name)
		}
		add(Finding{ID: "CMP-WINDOWS-REDIST", Check: 11, Severity: Warning, Items: names,
			Message: "Your own Windows files are copied onto the ISO. Most makers do not allow passing their installers on.",
			Fixes:   []string{"Keep the ISO for your own use.", "Remove the files before sharing the ISO."}})
	}
}

// Apply performs a one-click fix on the project.
func Apply(p *project.Project, action string) error {
	switch {
	case action == "omit-blur":
		p.Theme.OmitBlur, p.Theme.Blur = true, false
	case action == "login-screen-off":
		p.Theme.LoginScreen = false
	case action == "ilok-off":
		p.Wine.ILok = false
	case action == "eggs-off":
		p.PenguinsEggs = false
	case action == "mitigations-on":
		p.Audio.MitigationsOff = false
	case action == "smt-on":
		p.Audio.SMTOff = false
	case action == "cstate-off":
		p.Audio.CStateLimit = false
	case action == "idlepoll-off":
		p.Audio.IdlePoll = false
	case action == "quantum-128":
		p.Audio.Quantum = 128
	case action == "icons-default":
		p.Theme.IconPack = theme.DefaultOptions().IconPack
	case action == "windows-ask-later":
		for i, it := range p.Windows.Installers {
			if it.Kind == "other" && it.Switches == "" {
				p.Windows.Installers[i].FirstStart = false
			}
		}
	case action == "quantum-256":
		p.Audio.Quantum = 256
	case action == "wine-proposal":
		p.Wine = wine.Defaults(p.Source.Release)
	case action == "win32-ntsync":
		p.Wine, _ = wine.NTSyncProposal(p.Source.Release, p.Wine)
	case strings.HasPrefix(action, "remove-app:"):
		n := strings.TrimPrefix(action, "remove-app:")
		var keep []project.UbuntuApp
		for _, a := range p.UbuntuApps {
			if a.Name != n {
				keep = append(keep, a)
			}
		}
		p.UbuntuApps = keep
	case strings.HasPrefix(action, "unremove:"):
		n := strings.TrimPrefix(action, "unremove:")
		p.RemovePackages, p.Legacy.RemovePackages = without(p.RemovePackages, n), without(p.Legacy.RemovePackages, n)
	case strings.HasPrefix(action, "unremove-snap:"):
		n := strings.TrimPrefix(action, "unremove-snap:")
		p.RemoveSnaps, p.Legacy.RemoveSnaps = without(p.RemoveSnaps, n), without(p.Legacy.RemoveSnaps, n)
	default:
		return fmt.Errorf("unknown fix %q", action)
	}
	return nil
}

func without(l []string, n string) []string {
	var out []string
	for _, x := range l {
		if x != n {
			out = append(out, x)
		}
	}
	return out
}
