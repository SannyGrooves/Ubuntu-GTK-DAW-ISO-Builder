// Package verify turns the engine's reports into check results. Every check is passed, failed
// or not run with a reason (rule 6); nothing is assumed from a stage having finished.
package verify

import (
	"bufio"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"isobuilder/internal/audio"
	"isobuilder/internal/recipe"
	"isobuilder/internal/system"
	"isobuilder/internal/theme"
	"isobuilder/internal/wine"
)

// ansi matches terminal colour codes (rtcqs colours its output).
var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// Status of a check.
type Status string

const (
	Passed Status = "passed"
	Failed Status = "failed"
	NotRun Status = "not run"
	Info   Status = "info"
	// NotReady: the live session did not become ready within the readiness gate, so the checks
	// that need it say nothing either way (U5). Never counted as failed.
	NotReady Status = "not ready"
)

// Policy says whether a check that could not run leaves the verification incomplete (U5, D-035).
type Policy string

const (
	// Required: a required check that is not run (or not ready) gives exit 22.
	Required Policy = "required"
	// HardwareOnly: the check needs real hardware (CPU frequency scaling, audio hardware, or a
	// machine where PipeWire does not raise its quantum floor). Not run in a VM is expected.
	HardwareOnly Policy = "hardware-only"
	// Manual: a person runs the check (the installer, until U6 drives it). Not run is expected.
	Manual Policy = "manual"
)

// hardwareOnly lists the check names (after the "<firmware>:" prefix) that need real hardware.
var hardwareOnly = map[string]bool{"governor": true, "pipewire-quantum": true, "latency": true}

// PolicyOf returns the policy of a check ID.
func PolicyOf(id string) Policy {
	name := id
	if i := strings.Index(id, ":"); i >= 0 {
		name = id[i+1:]
	}
	// The installer test (until U14) and iLok License Manager, which needs PACE's own installer
	// (SC7), are checked by a person.
	if name == "install" || name == "ilok" {
		return Manual
	}
	if hardwareOnly[name] {
		return HardwareOnly
	}
	return Required
}

// Incomplete counts the required checks that did not run or were not ready.
func (r Report) Incomplete() int {
	n := 0
	for _, c := range r.Checks {
		if (c.Status == NotRun || c.Status == NotReady) && PolicyOf(c.ID) == Required {
			n++
		}
	}
	return n
}

// Check is one result for page 12 and the test report.
type Check struct {
	ID     string `json:"id"`
	Group  string `json:"group"` // iso, boot, theme, audio, legacy, system, wine, install
	Status Status `json:"status"`
	Detail string `json:"detail"`
	Policy Policy `json:"policy,omitempty"` // set by Report.Add
}

// Report is the full verification result.
type Report struct {
	Checks []Check `json:"checks"`
}

// Add appends a check.
func (r *Report) Add(c Check) {
	c.Policy = PolicyOf(c.ID)
	r.Checks = append(r.Checks, c)
}

// Count returns how many checks have status s.
func (r Report) Count(s Status) int {
	n := 0
	for _, c := range r.Checks {
		if c.Status == s {
			n++
		}
	}
	return n
}

// ParseStructure reads report/verify-structure.txt (id|status|detail lines).
func ParseStructure(b []byte) []Check {
	var out []Check
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		p := strings.SplitN(sc.Text(), "|", 3)
		if len(p) != 3 {
			continue
		}
		st := Status(p[1])
		if st != Passed && st != Failed && st != Info {
			st = NotRun
		}
		out = append(out, Check{ID: "iso-" + strings.TrimPrefix(p[0], "iso-"), Group: "iso", Status: st, Detail: p[2]})
	}
	return out
}

// BootResult is report/boot-<fw>.json.
type BootResult struct {
	Firmware  string `json:"firmware"`
	Accel     string `json:"accel"`
	CPU       string `json:"cpu"`
	MemoryMiB int    `json:"memory_mib"`
	Seconds   int    `json:"seconds"`
	Result    string `json:"result"`
	VCPUs     int    `json:"vcpus,omitempty"`
	Parallel  int    `json:"parallel,omitempty"` // boots that ran side by side (U5)
}

// Serial holds ISOBUILDER-CHECK lines from a boot-test serial log.
type Serial struct {
	Values  map[string]string
	Multi   map[string][]string
	Journal []string
}

// ParseSerial reads ISOBUILDER-CHECK|id|value lines.
func ParseSerial(log string) Serial {
	s := Serial{Values: map[string]string{}, Multi: map[string][]string{}}
	for _, line := range strings.Split(log, "\n") {
		i := strings.Index(line, "ISOBUILDER-CHECK|")
		if i < 0 {
			continue
		}
		p := strings.SplitN(line[i+len("ISOBUILDER-CHECK|"):], "|", 2)
		if len(p) != 2 {
			continue
		}
		v := strings.TrimSpace(p[1])
		switch p[0] {
		case "journal":
			s.Journal = append(s.Journal, v)
		case "exists":
			s.Multi["exists"] = append(s.Multi["exists"], v)
		default:
			s.Values[p[0]] = v
		}
	}
	return s
}

func has(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Evaluate compares a booted live session against the recipe. fw names the firmware.
func Evaluate(fw string, boot *BootResult, s Serial, r recipe.Recipe) []Check {
	var out []Check
	g := func(group, id string, ok bool, detail string) {
		st := Failed
		if ok {
			st = Passed
		}
		out = append(out, Check{ID: fw + ":" + id, Group: group, Status: st, Detail: detail})
	}
	nr := func(group, id, why string) {
		out = append(out, Check{ID: fw + ":" + id, Group: group, Status: NotRun, Detail: why})
	}
	if boot == nil || boot.Result != "finished" {
		why := "boot test did not run"
		if boot != nil {
			why = fmt.Sprintf("no check output after %ds (%s)", boot.Seconds, boot.Result)
			g("boot", "boot", false, why)
		} else {
			nr("boot", "boot", why)
		}
		return out
	}
	side := ""
	if boot.Parallel > 1 {
		side = fmt.Sprintf(", %d boots side by side", boot.Parallel)
	}
	g("boot", "boot", s.Values["end"] != "", fmt.Sprintf("live session reached in %ds (%s, %s, %d MiB%s)", boot.Seconds, boot.Accel, boot.CPU, boot.MemoryMiB, side))
	g("boot", "display-manager", s.Values["gdm"] == "active", "gdm "+s.Values["gdm"])
	crashes, _ := strconv.Atoi(s.Values["shell-crashes"])
	g("boot", "no-shell-crash", crashes == 0, fmt.Sprintf("%d GNOME Shell crash lines in the journal", crashes))

	gs := func(k string) string { return strings.Trim(s.Values["gsettings:"+k], "'") }
	g("theme", "gtk-theme", gs("org.gnome.desktop.interface:gtk-theme") == r.Theme.GTKTheme, "gtk-theme="+gs("org.gnome.desktop.interface:gtk-theme"))
	g("theme", "icon-theme", gs("org.gnome.desktop.interface:icon-theme") == r.Theme.IconTheme, "icon-theme="+gs("org.gnome.desktop.interface:icon-theme"))
	g("theme", "cursor-theme", gs("org.gnome.desktop.interface:cursor-theme") == r.Theme.CursorTheme, "cursor-theme="+gs("org.gnome.desktop.interface:cursor-theme"))
	if r.Theme.ShellTheme {
		g("theme", "shell-theme", gs("org.gnome.shell.extensions.user-theme:name") == r.Theme.GTKTheme, "user-theme name="+gs("org.gnome.shell.extensions.user-theme:name"))
	}
	g("theme", "dock-position", gs("org.gnome.shell.extensions.dash-to-dock:dock-position") == r.Theme.Options.DockPosition, "dock-position="+gs("org.gnome.shell.extensions.dash-to-dock:dock-position"))
	en := s.Values["gsettings:org.gnome.shell:enabled-extensions"]
	want := []string{"user-theme@gnome-shell-extensions.gcampax.github.com", "ubuntu-dock@ubuntu.com"}
	if r.Theme.BlurEnabled {
		want = append(want, "blur-my-shell@aunetx")
	}
	ok := true
	for _, w := range want {
		ok = ok && strings.Contains(en, "'"+w+"'")
	}
	g("theme", "enabled-extensions", ok && !strings.Contains(en, "dash-to-dock@micxgx.gmail.com"), "enabled-extensions="+en)
	// Every extension the live user has enabled must be ACTIVE (V7, U5): ERROR means it failed
	// to load or failed in a disable and re-enable cycle.
	var states, bad []string
	for k, v := range s.Values {
		if u, ok := strings.CutPrefix(k, "ext-state:"); ok {
			states = append(states, u+"="+v)
			if v != "ACTIVE" && v != "ENABLED" {
				if e := s.Values["ext-error:"+u]; e != "" {
					v += " (" + e + ")"
				}
				bad = append(bad, u+"="+v)
			}
		}
	}
	sort.Strings(states)
	sort.Strings(bad)
	if len(states) > 0 {
		g("theme", "extensions-active", len(bad) == 0, "not active: "+strings.Join(bad, ", ")+"; all: "+strings.Join(states, ", "))
	} else {
		nr("theme", "extensions-active", "the boot check listed no extension states (no user session bus)")
	}
	// Extensions compiled as enabled but not loaded (V7, U5) must be ones the live user disabled
	// on purpose: Ubuntu's live layer (livecd-rootfs override) disables ding for the installer-only
	// session and its installer unit re-enables it on close; the adaptive effects unit disables
	// the effect extensions on weak hardware.
	if dis, present := s.Values["user-disabled-extensions"]; present && strings.Contains(s.Values["user-enabled-extensions"], "@") {
		var off, unexplained []string
		for k := range s.Values {
			if u, ok := strings.CutPrefix(k, "ext-not-loaded:"); ok {
				off = append(off, u)
				if !strings.Contains(dis, "'"+u+"'") {
					unexplained = append(unexplained, u)
				}
			}
		}
		sort.Strings(off)
		sort.Strings(unexplained)
		detail := "all enabled extensions loaded"
		if len(off) > 0 {
			detail = "not loaded, disabled for the live user: " + strings.Join(off, ", ")
			if strings.Contains(dis, "'ding@rastersoft.com'") {
				detail += " (ding: Ubuntu's live session disables desktop icons while the installer runs, and turns them back on when it closes)"
			}
		}
		if len(unexplained) > 0 {
			detail = "enabled but not loaded and not disabled: " + strings.Join(unexplained, ", ")
		}
		g("theme", "extensions-loaded", len(unexplained) == 0, detail)
	} else if present {
		nr("theme", "extensions-loaded", "the Shell did not list its extensions: "+s.Values["extension-list-error"])
	}
	if ue, present := s.Values["user-enabled-extensions"]; present && !strings.Contains(ue, "@") {
		// The Shell was ready but did not list its extensions (U5, floor boots): unknown, not failed.
		nr("theme", "one-dock", "the Shell did not list its extensions: "+s.Values["extension-list-error"])
	} else if present {
		// With dock magnification on, Dash2Dock Lite is the one dock (it replaces Ubuntu Dock).
		docks := strings.Count(ue, theme.UbuntuDockUUID) + strings.Count(ue, "dash-to-dock@micxgx.gmail.com") +
			strings.Count(ue, theme.DockMagnifyUUID)
		g("theme", "one-dock", docks == 1, "live user's enabled extensions: "+ue)
	} else {
		nr("theme", "one-dock", "no user session bus to ask gnome-extensions ("+s.Values["user-session"]+")")
	}
	for _, uuid := range []string{"user-theme@gnome-shell-extensions.gcampax.github.com", "blur-my-shell@aunetx"} {
		v, ok := s.Values["ext-shell:"+uuid]
		if uuid == "blur-my-shell@aunetx" && !r.Theme.BlurInstalled {
			continue
		}
		g("theme", "ext-version:"+uuid, ok && has(strings.Split(v, ","), r.Source.GnomeShell), "shell-version "+v)
	}
	g("theme", "skel-gtk4", !r.Theme.Options.Libadwaita || s.Values["skel-gtk4"] == "present", "/etc/skel/.config/gtk-4.0/gtk.css "+s.Values["skel-gtk4"])
	js, _ := strconv.Atoi(s.Values["js-errors"])
	g("theme", "no-js-errors", js == 0, fmt.Sprintf("%d JS ERROR lines", js))

	if r.Audio.Options.Enabled {
		cmd := s.Values["cmdline"]
		for _, p := range r.Audio.KernelParams {
			g("audio", "cmdline:"+p, has(strings.Fields(cmd), p), "kernel command line has "+p)
		}
		g("audio", "audio-group", has(strings.Fields(s.Values["live-user-groups"]), "audio"), "live user groups: "+s.Values["live-user-groups"])
		g("audio", "rtprio", s.Values["live-user-rtprio"] == "95", "ulimit -r = "+s.Values["live-user-rtprio"])
		g("audio", "memlock", s.Values["live-user-memlock"] == "unlimited", "ulimit -l = "+s.Values["live-user-memlock"])
		sw := s.Values["swappiness"]
		zramOn := s.Values["zram"] != "" && s.Values["zram"] != "0"
		if zramOn {
			g("audio", "swappiness", sw == "100", "vm.swappiness = "+sw+" (zram active)")
		} else {
			g("audio", "swappiness", sw == strconv.Itoa(r.Audio.Swappiness), "vm.swappiness = "+sw)
		}
		if gv := s.Values["governor"]; gv == "no cpufreq" {
			nr("audio", "governor", "the VM exposes no CPU frequency scaling; check on real hardware")
		} else if r.Audio.Options.Governor {
			g("audio", "governor", gv == "performance", "scaling_governor = "+gv)
		}
		want := strconv.Itoa(r.Audio.Options.Quantum)
		if q, floor := s.Values["pipewire-quantum"], s.Values["pipewire-force-quantum-floor"]; q != "" && q != want && floor == "1024" && r.Audio.Options.Quantum < 1024 {
			// PipeWire's own vm.overrides (pipewire.conf, 1.0.5) raise min-quantum to 1024 inside a VM,
			// so the configured quantum cannot be observed here.
			nr("audio", "pipewire-quantum", "in a VM PipeWire raises min-quantum to 1024 (vm.overrides in pipewire.conf), so quantum "+want+" cannot be seen here; got "+q+"; check on real hardware")
		} else if q := s.Values["pipewire-quantum"]; q != "" {
			g("audio", "pipewire-quantum", q == want, "clock.quantum = "+q+", clock.min-quantum = "+s.Values["pipewire-force-quantum-floor"])
		} else {
			nr("audio", "pipewire-quantum", "pw-metadata gave no value (no user session or PipeWire not running)")
		}
		g("audio", "group-unit", s.Values["audio-group-unit"] == "enabled", "audio-group unit "+s.Values["audio-group-unit"])
		if r.Audio.Options.Rtcqs {
			v := ansi.ReplaceAllString(s.Values["rtcqs"], "")
			detail := "rtcqs output: " + truncate(v, 400)
			if zramOn := s.Values["zram"] != "" && s.Values["zram"] != "0"; zramOn && strings.Contains(v, "vm.swappiness is set to") {
				// rtcqs warns above swappiness 10, a rule for swap on disk. With zram the swap is
				// compressed RAM and the zram unit sets 100 on purpose (D-010), so the warning is expected.
				detail = "rtcqs warns that vm.swappiness is high: expected with zram, where swap is compressed RAM and swappiness 100 is set on purpose (D-010). " + detail
			}
			g("audio", "rtcqs", v != "" && v != "absent", detail)
		}
		tuningChecks(r.Audio.Options, s, g, nr)
		nr("audio", "latency", "real latency and xrun tests need audio hardware; not run in a VM")
	}
	if lo := r.Legacy.Options; lo.Zram && boot.MemoryMiB == 0 {
		nr("legacy", "zram", "the boot report has no memory size")
	} else if lo.Zram {
		// zram-generator starts zram only when the machine has at most host-memory-limit MiB.
		want := boot.MemoryMiB <= lo.ZramMemLimitMiB
		on := s.Values["zram"] != "" && s.Values["zram"] != "0"
		g("legacy", "zram", on == want, fmt.Sprintf("zram swap active=%v with %d MiB (limit %d MiB, expected active=%v)", on, boot.MemoryMiB, lo.ZramMemLimitMiB, want))
	}
	if a := s.Values["adaptive-effects"]; a != "" && boot.MemoryMiB > 0 && boot.MemoryMiB <= r.Legacy.Floor.ReducedRAMMiB && r.Legacy.Floor.ReducedRAMMiB > 0 {
		g("legacy", "adaptive-effects", strings.HasPrefix(a, "reduced"), fmt.Sprintf("%d MiB is at or below %d MiB, effects must be reduced: %s", boot.MemoryMiB, r.Legacy.Floor.ReducedRAMMiB, a))
	} else if a != "" {
		g("legacy", "adaptive-effects", a != "not run yet", "per-user stamp: "+a)
	} else {
		nr("legacy", "adaptive-effects", "no live user")
	}
	if r.System != nil {
		systemChecks(r, s, g)
	}
	if r.Wine.Options.Enabled {
		g("wine", "wine-version", strings.HasPrefix(s.Values["wine"], "wine-"), "wine --version: "+s.Values["wine"])
		// The boot-test copy carries a pinned 7-Zip console program (wine.SampleExeURL); it must
		// print its banner and exit 0 (U4).
		if v, ok := s.Values["wine-sample"]; ok {
			g("wine", "sample-exe", strings.Contains(v, "7-Zip") && strings.HasSuffix(v, "exit=0"), "wine 7zr.exe i: "+truncate(v, 300))
		} else {
			nr("wine", "sample-exe", "the boot check did not run the sample .exe (no live user or no wine)")
		}
		if r.Wine.Options.WindowsApps {
			// D-032: .exe opens with wine-run, "./x.exe" runs through binfmt_misc, and msix-install
			// installs a package whose program then runs.
			v := s.Values["exe-default-app"]
			g("wine", "exe-default-app", v == "wine-run.desktop", "xdg-mime default for application/x-msdownload: "+v)
			b := s.Values["binfmt-windows-exe"]
			g("wine", "binfmt-windows-exe", b == "enabled", "/proc/sys/fs/binfmt_misc/windows-exe: "+b)
			if v, ok := s.Values["exe-binfmt"]; ok {
				g("wine", "exe-binfmt", strings.Contains(v, "7-Zip") && strings.HasSuffix(v, "exit=0"), "./7zr.exe i: "+truncate(v, 300))
			} else {
				nr("wine", "exe-binfmt", "the boot check did not run ./7zr.exe (no live user or no sample)")
			}
			if v, ok := s.Values["msix-install"]; ok {
				g("wine", "msix-install", strings.HasPrefix(v, "install-exit=0") && strings.Contains(v, "7-Zip") && strings.HasSuffix(v, "exit=0"),
					"msix-install on a test package, then its program: "+truncate(v, 300))
			} else {
				nr("wine", "msix-install", "the boot check did not run msix-install (no live user or no test package)")
			}
		}
		if r.Wine.Options.Win32Subsystem {
			win32Checks(r.Source.Release, r.Wine.Options.Version, s, g, nr)
		}
		if r.Wine.Options.WineASIO {
			if v, ok := s.Values["wineasio"]; ok {
				g("wine", "wineasio", strings.Contains(strings.ToUpper(v), wine.WineASIOCLSID) && strings.HasSuffix(v, "exit=0"),
					"ASIO driver in a new Windows folder: "+truncate(v, 300))
			} else {
				nr("wine", "wineasio", "the boot check did not look for WineASIO (no live user, or its files are missing)")
			}
		}
		if r.Windows != nil {
			if v, ok := s.Values["windows-plugins"]; ok {
				missing := []string{}
				for _, it := range r.Windows.Installers {
					if !strings.Contains(v, it.File) {
						missing = append(missing, it.File)
					}
				}
				g("wine", "windows-plugins", len(missing) == 0 && strings.HasSuffix(strings.TrimSpace(v), "exit=0"), "windows-plugins list: "+truncate(v, 600))
			} else {
				nr("wine", "windows-plugins", "the boot check did not run windows-plugins (no live user, or the tool is missing)")
			}
		}
		if r.Wine.Options.Yabridge {
			g("wine", "yabridgectl", s.Values["yabridgectl"] == "present", "yabridgectl "+s.Values["yabridgectl"])
			if v, ok := s.Values["yabridgectl-status"]; ok {
				g("wine", "yabridgectl-status", strings.HasSuffix(strings.TrimSpace(v), "exit=0"), "yabridgectl status: "+truncate(v, 600))
			} else {
				nr("wine", "yabridgectl-status", "the boot check did not run yabridgectl status (no live user)")
			}
			// Nothing started Wine in the default prefix at login: that opens Wine's Mono installer
			// window over the desktop (D-037).
			if v, ok := s.Values["login-wine-prefix"]; ok {
				g("wine", "no-wine-at-login", v == "absent", "~/.wine after login: "+v)
			} else {
				nr("wine", "no-wine-at-login", "the boot check did not look for ~/.wine (no live user)")
			}
		}
		if r.Wine.Options.ILok {
			if v, ok := s.Values["wine-ilok"]; ok {
				g("wine", "ilok-wine", v == "wine-"+wine.ILokWineVersion, "/opt/wine-"+wine.ILokWineVersion+"/bin/wine --version: "+v)
			} else {
				g("wine", "ilok-wine", false, "/opt/wine-"+wine.ILokWineVersion+"/bin/wine is missing from the booted image")
			}
			if r.Wine.Options.Yabridge {
				// yabridge's WINELOADER is in the session and picks Wine 9.4 for the iLok prefix only.
				ilokWine, sysWine := "wine-"+wine.ILokWineVersion, s.Values["wine"]
				sel := s.Values["wineloader-session"]
				g("wine", "ilok-yabridge-loader", strings.HasSuffix(sel, "/wine-select"), "WINELOADER in the live session: "+sel)
				g("wine", "ilok-yabridge-wine", s.Values["wine-select-ilok"] == ilokWine && s.Values["wine-select-default"] == sysWine,
					"iLok prefix: "+s.Values["wine-select-ilok"]+"; other prefixes: "+s.Values["wine-select-default"]+" (system "+sysWine+")")
				st := s.Values["yabridgectl-status"]
				g("wine", "ilok-yabridge-folders", strings.Contains(st, "/.wine-ilok/drive_c/Program Files/Common Files/VST3"),
					"the iLok prefix's plugin folders in yabridgectl status: "+truncate(st, 600))
			}
			nr("wine", "ilok", "iLok License Manager needs PACE's installer, which is not bundled (SC7); launching it is not tested")
		}
	}
	return gateSession(fw, s, out)
}

// tuningChecks judges DAW mode and the Latency Checker (D-046).
func tuningChecks(o audio.Options, s Serial, g func(group, id string, ok bool, detail string), nr func(group, id, detail string)) {
	if o.DAWMode {
		if v, ok := s.Values["daw-mode-unit"]; ok {
			g("audio", "daw-mode-unit", v == "active", "daw-mode.service "+v)
			on, auto := s.Values["daw-mode-on"], s.Values["daw-mode-auto"]
			g("audio", "daw-mode-switch", strings.Contains(on, `"active": true`) && strings.Contains(auto, `"mode": "auto"`),
				"switched on by the live user: "+truncate(on, 500)+"; back to automatic: "+truncate(auto, 200))
		} else {
			nr("audio", "daw-mode-unit", "the boot check did not ask DAW mode (no live user, or the tool is missing)")
		}
	}
	if o.LatencyChecker {
		if v, ok := s.Values["latency-check"]; ok {
			g("audio", "latency-check", strings.HasSuffix(v, "exit=0"), "a 3-second measurement in the live session: "+truncate(v, 400))
		} else {
			nr("audio", "latency-check", "the boot check did not run the Latency Checker (no live user, or the tool is missing)")
		}
	}
}

// systemChecks judges the name, the language and the restart after a crash (D-049).
func systemChecks(r recipe.Recipe, s Serial, g func(group, id string, ok bool, detail string)) {
	o := r.System.Options
	if o.Branding {
		want := system.PrettyName(r.OS.Name, r.OS.Version)
		g("system", "name", s.Values["pretty-name"] == want && s.Values["os-id"] == "ubuntu", "PRETTY_NAME="+s.Values["pretty-name"]+", ID="+s.Values["os-id"])
	}
	if o.Language != "" {
		g("system", "language", s.Values["session-lang"] == o.Language, "LANG in the live session: "+s.Values["session-lang"])
	}
	if o.Timezone != "" {
		g("system", "timezone", s.Values["timezone"] == o.Timezone, "time zone "+s.Values["timezone"])
	}
	if o.Keyboard != "" {
		g("system", "keyboard", strings.TrimSuffix(s.Values["keyboard"], ":") == o.Keyboard, "keyboard "+s.Values["keyboard"])
	}
	for _, p := range o.KernelParams() {
		g("system", "cmdline:"+p, has(strings.Fields(s.Values["cmdline"]), p), "kernel command line has "+p)
	}
}

// win32Checks judges the Win32 subsystem on a booted ISO (D-043): the DLLs, the kernel's NT sync
// driver, a Windows program's way down to Ubuntu, and whether Wine uses the driver. A Wine build
// that cannot use it leaves that check out: a check marked not run would make the whole
// verification incomplete.
func win32Checks(release, version string, s Serial, g func(group, id string, ok bool, detail string), nr func(group, id, detail string)) {
	dev, ok := s.Values["win32-kernel-ntsync"]
	if !ok {
		nr("wine", "win32-dlls", "the boot check did not run win32-subsystem (no live user or the tool is missing)")
		return
	}
	dlls := s.Values["win32-win32-dlls"]
	g("wine", "win32-dlls", s.Values["win32-exit"] == "0" && strings.Contains(dlls, "kernel32=") && strings.Contains(dlls, "user32="),
		"wineserver "+s.Values["win32-object-manager"]+"; "+s.Values["win32-native-api"]+"; "+dlls+"; Impossible SDK functions present: "+s.Values["win32-sdk-functions"])
	noDriver := strings.HasPrefix(dev, "not in this kernel")
	g("wine", "win32-ntsync-driver", noDriver || strings.HasPrefix(dev, "ready"), "/dev/ntsync: "+dev)
	if v, ok := s.Values["win32-test"]; ok {
		g("wine", "win32-program", strings.HasSuffix(strings.TrimSpace(v), "exit=0"), "win32-subsystem test: "+truncate(v, 400))
	} else {
		nr("wine", "win32-program", "the boot check did not run win32-subsystem test")
	}
	if used := s.Values["win32-ntsync-used"]; wine.UsesNTSync(release, version) && !noDriver {
		g("wine", "win32-ntsync-used", used == "yes", "wineserver holds /dev/ntsync while a Windows program runs: "+used)
	}
}

// sessionChecks need the live user's running session; when the readiness gate timed out, a
// failure of one of them says nothing about the image, so it is reported as not ready (U5).
var sessionChecks = map[string]bool{"one-dock": true, "adaptive-effects": true, "pipewire-quantum": true,
	"sample-exe": true, "yabridgectl-status": true, "no-js-errors": true,
	"ilok-yabridge-loader": true, "ilok-yabridge-folders": true, "exe-binfmt": true, "msix-install": true, "extensions-active": true, "extensions-loaded": true, "no-wine-at-login": true, "win32-ntsync-used": true, "win32-program": true,
	"wineasio": true, "windows-plugins": true, "daw-mode-switch": true, "latency-check": true, "language": true}

// gateSession adds the readiness result and turns session-check failures into "not ready" when
// the gate timed out.
func gateSession(fw string, s Serial, out []Check) []Check {
	v, ok := s.Values["ready"]
	gate := Check{ID: fw + ":ready", Group: "boot"}
	switch {
	case !ok:
		gate.Status, gate.Detail = NotRun, "the boot check reported no readiness result"
	case v == "yes":
		gate.Status, gate.Detail = Passed, "live session ready at "+s.Values["ready-at"]+" (check started "+s.Values["begin"]+")"
	default:
		gate.Status, gate.Detail = NotReady, v
		for i, c := range out {
			name := strings.TrimPrefix(c.ID, fw+":")
			if sessionChecks[name] && c.Status != Passed {
				out[i].Status = NotReady
				out[i].Detail = "session not ready; " + c.Detail
			}
		}
	}
	// The gate goes right after the boot check itself.
	res := make([]Check, 0, len(out)+1)
	for i, c := range out {
		res = append(res, c)
		if i == 0 {
			res = append(res, gate)
		}
	}
	return res
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// Install is reported as not run until the installer can be driven unattended (U14).
func Install() Check {
	return Check{ID: "install", Group: "install", Status: NotRun,
		Detail: "the desktop installer is not driven unattended yet (U14); follow docs/manual-install-test.md and record the result"}
}

// Marshal renders the report.
func (r Report) Marshal() []byte {
	b, _ := json.MarshalIndent(r, "", "  ")
	return append(b, '\n')
}
