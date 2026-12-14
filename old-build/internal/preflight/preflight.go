// Package preflight checks the build environment before anything is generated or built
// (brief sections 4 and 8). A check that cannot run is reported as Skipped, never as Pass (rule 6).
package preflight

import (
	"bufio"
	"context"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"isobuilder/internal/host"
	"isobuilder/internal/runner"
)

// Status of one check.
type Status string

const (
	Pass    Status = "pass"
	Warn    Status = "warn"
	Fail    Status = "fail"
	Skipped Status = "skipped"
)

// Result of one check.
type Result struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status Status `json:"status"`
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
}

// Thresholds are provisional (decision D-007) until the Phase 0 spike measures a real build.
type Thresholds struct {
	DiskGiB int
	RAMGiB  int
	CPUs    int
}

// Defaults returns the D-007 thresholds.
func Defaults() Thresholds { return Thresholds{DiskGiB: 60, RAMGiB: 8, CPUs: 4} }

// SupportedVib is the Vib minor version the generator targets (decisions H4).
const SupportedVib = "1.1"

// Report is the full preflight outcome.
type Report struct {
	Host    string   `json:"host"`
	WorkDir string   `json:"workDir"`
	Engine  string   `json:"engine,omitempty"`
	Results []Result `json:"results"`
}

// Failed reports whether any check failed.
func (r Report) Failed() bool {
	for _, c := range r.Results {
		if c.Status == Fail {
			return true
		}
	}
	return false
}

// checkIDs lists every check after PF-REACH, in report order, with its title. When the build
// environment cannot be reached they are all reported as Skipped, so nothing claims a tool is
// missing when it was never looked for.
var checkIDs = [][2]string{
	{"PF-WORKDIR", "Work directory on the Linux file system"},
	{"PF-ENGINE", "Container engine"},
	{"PF-VIB", "Vib " + SupportedVib + ".x"},
	{"PF-ISO-TOOLS", "ISO tools"},
	{"PF-GIT", "git"},
	{"PF-QEMU", "QEMU and UEFI firmware for the boot test"},
	{"PF-DISK", "Free disk space"},
	{"PF-RAM", "Memory"},
	{"PF-CPU", "CPU threads"},
	{"PF-KVM", "Hardware virtualization for the boot test"},
	{"PF-NET", "Network name resolution"},
}

// Run executes every check against the build environment.
func Run(ctx context.Context, a host.Adapter, th Thresholds) Report {
	rep := Report{Host: a.Name()}
	add := func(r Result) { rep.Results = append(rep.Results, r) }

	kernel, err := host.Output(ctx, a, "uname", "-sr")
	if err != nil {
		fix := "Open a terminal in the build environment and fix the error it shows."
		if a.Name() == "windows-wsl2" {
			fix = "Run `wsl -d <distro>` in a terminal to see the error. If it says the disk is in use " +
				"(ERROR_SHARING_VIOLATION), run `wsl --shutdown`; if that does not help, restart Windows."
		}
		add(Result{ID: "PF-REACH", Title: "Build environment starts", Status: Fail, Detail: err.Error(), Fix: fix})
		for _, c := range checkIDs {
			add(Result{ID: c[0], Title: c[1], Status: Skipped, Detail: "not checked: the build environment did not start"})
		}
		return rep
	}
	add(Result{ID: "PF-REACH", Title: "Build environment starts", Status: Pass, Detail: kernel})

	wd, err := a.WorkDir(ctx)
	if err != nil {
		add(Result{ID: "PF-WORKDIR", Title: "Work directory on the Linux file system", Status: Fail, Detail: err.Error(),
			Fix: "Use a WSL2 distro whose home directory is on its own ext4 disk."})
	} else {
		rep.WorkDir = wd
		if err := host.Check(ctx, a, "mkdir", "-p", wd); err != nil {
			add(Result{ID: "PF-WORKDIR", Title: "Work directory on the Linux file system", Status: Fail, Detail: err.Error()})
		} else {
			add(Result{ID: "PF-WORKDIR", Title: "Work directory on the Linux file system", Status: Pass, Detail: wd})
		}
	}

	add(checkEngine(ctx, a, &rep))
	add(checkVib(ctx, a))
	add(checkTools(ctx, a, "PF-ISO-TOOLS", "ISO tools", Fail,
		[]string{"sqfstar", "xorriso", "mkfs.vfat", "mcopy", "mmd"},
		"Install squashfs-tools (4.6 or later), xorriso, dosfstools and mtools in the build environment."))
	add(checkTools(ctx, a, "PF-GIT", "git", Fail, []string{"git"}, "Install git in the build environment."))
	add(checkTools(ctx, a, "PF-QEMU", "QEMU and UEFI firmware for the boot test", Warn,
		[]string{"qemu-system-x86_64"}, "Install qemu-system-x86 and ovmf; without them the boot test is skipped."))
	if wd != "" {
		add(checkDisk(ctx, a, wd, th.DiskGiB))
	} else {
		add(Result{ID: "PF-DISK", Title: "Free disk space", Status: Skipped, Detail: "no work directory"})
	}
	add(checkRAM(ctx, a, th.RAMGiB))
	add(checkCPU(ctx, a, th.CPUs))
	add(checkKVM(ctx, a))
	add(checkDNS(ctx, a))
	return rep
}

func checkEngine(ctx context.Context, a host.Adapter, rep *Report) Result {
	r := Result{ID: "PF-ENGINE", Title: "Container engine"}
	eng, ver, err := runner.DetectEngine(ctx, a)
	if err != nil {
		r.Status, r.Detail = Fail, err.Error()
		r.Fix = "Install Podman in the build environment (sudo apt install podman)."
		return r
	}
	rep.Engine = string(eng)
	r.Detail = ver
	if eng == runner.Docker {
		r.Status = Warn
		r.Detail += " (Docker fallback; Podman is preferred)"
		return r
	}
	rootless, err := host.Output(ctx, a, "podman", "info", "--format", "{{.Host.Security.Rootless}}")
	switch {
	case err != nil:
		r.Status = Fail
		r.Detail = "podman info failed: " + err.Error()
		r.Fix = "Run `podman info` in the build environment and fix the reported problem (often missing subuid/subgid entries)."
	case strings.TrimSpace(rootless) != "true":
		r.Status = Warn
		r.Detail += " (running as root; rootless is preferred)"
	default:
		r.Status = Pass
		r.Detail += " (rootless)"
	}
	return r
}

var semver = regexp.MustCompile(`\b(\d+)\.(\d+)\.(\d+)\b`)

func checkVib(ctx context.Context, a host.Adapter) Result {
	r := Result{ID: "PF-VIB", Title: "Vib " + SupportedVib + ".x"}
	if _, err := host.Output(ctx, a, "sh", "-c", "command -v vib"); err != nil {
		r.Status, r.Detail = Fail, "vib not found on PATH"
		r.Fix = "Install Vib v1.1.0 from its GitHub release into ~/.local/bin (see the user guide)."
		return r
	}
	// The exact version flag is not documented (S2); try the usual forms and parse what comes back.
	var out string
	for _, args := range [][]string{{"vib", "--version"}, {"vib", "version"}} {
		o, err := host.Output(ctx, a, args...)
		if err == nil && semver.MatchString(o) {
			out = o
			break
		}
	}
	m := semver.FindStringSubmatch(out)
	if m == nil {
		r.Status, r.Detail = Warn, "vib found, but its version could not be read"
		return r
	}
	got := m[1] + "." + m[2]
	if got != SupportedVib {
		r.Status, r.Detail = Fail, fmt.Sprintf("vib %s found; this app generates Vib %s recipes", m[0], SupportedVib)
		r.Fix = "Install Vib v1.1.0."
		return r
	}
	r.Status, r.Detail = Pass, "vib "+m[0]
	return r
}

func checkTools(ctx context.Context, a host.Adapter, id, title string, missing Status, tools []string, fix string) Result {
	r := Result{ID: id, Title: title}
	var absent []string
	for _, t := range tools {
		if _, err := host.Output(ctx, a, "sh", "-c", "command -v "+t); err != nil {
			if ctx.Err() != nil {
				return Result{ID: id, Title: title, Status: Skipped, Detail: ctx.Err().Error()}
			}
			absent = append(absent, t)
		}
	}
	if len(absent) > 0 {
		r.Status, r.Detail, r.Fix = missing, "missing: "+strings.Join(absent, ", "), fix
		return r
	}
	r.Status, r.Detail = Pass, strings.Join(tools, ", ")
	return r
}

func checkDisk(ctx context.Context, a host.Adapter, wd string, needGiB int) Result {
	r := Result{ID: "PF-DISK", Title: fmt.Sprintf("Free disk space (at least %d GiB)", needGiB)}
	out, err := host.Output(ctx, a, "df", "-Pk", wd)
	if err != nil {
		r.Status, r.Detail = Skipped, "df failed: "+err.Error()
		return r
	}
	kb, err := parseDfAvail(out)
	if err != nil {
		r.Status, r.Detail = Skipped, err.Error()
		return r
	}
	gib := float64(kb) / (1024 * 1024)
	r.Detail = fmt.Sprintf("%.1f GiB free in %s", gib, path.Dir(wd))
	if gib < float64(needGiB) {
		r.Status = Fail
		r.Fix = "Free space in the build environment, or move the WSL2 distro to a larger drive."
		return r
	}
	r.Status = Pass
	return r
}

// parseDfAvail reads the "Available" column of POSIX `df -P` output.
func parseDfAvail(out string) (int64, error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 2 {
		return 0, fmt.Errorf("unexpected df output")
	}
	f := strings.Fields(lines[len(lines)-1])
	if len(f) < 4 {
		return 0, fmt.Errorf("unexpected df output")
	}
	return strconv.ParseInt(f[3], 10, 64)
}

func checkRAM(ctx context.Context, a host.Adapter, needGiB int) Result {
	r := Result{ID: "PF-RAM", Title: fmt.Sprintf("Memory (at least %d GiB)", needGiB)}
	out, err := host.Output(ctx, a, "cat", "/proc/meminfo")
	if err != nil {
		r.Status, r.Detail = Skipped, err.Error()
		return r
	}
	kb := meminfo(out, "MemTotal")
	if kb <= 0 {
		r.Status, r.Detail = Skipped, "MemTotal not found"
		return r
	}
	gib := float64(kb) / (1024 * 1024)
	r.Detail = fmt.Sprintf("%.1f GiB", gib)
	if gib < float64(needGiB)-0.5 { // the kernel reserves some memory; allow half a GiB
		r.Status = Warn
		r.Fix = "Give the WSL2 VM more memory in %UserProfile%\\.wslconfig ([wsl2] memory=...), or close other programs."
		return r
	}
	r.Status = Pass
	return r
}

func meminfo(s, key string) int64 {
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if ok && k == key {
			f := strings.Fields(v)
			if len(f) > 0 {
				n, _ := strconv.ParseInt(f[0], 10, 64)
				return n
			}
		}
	}
	return 0
}

func checkCPU(ctx context.Context, a host.Adapter, need int) Result {
	r := Result{ID: "PF-CPU", Title: fmt.Sprintf("CPU threads (at least %d)", need)}
	out, err := host.Output(ctx, a, "nproc")
	if err != nil {
		r.Status, r.Detail = Skipped, err.Error()
		return r
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		r.Status, r.Detail = Skipped, "unexpected nproc output"
		return r
	}
	r.Detail = strconv.Itoa(n)
	if n < need {
		r.Status = Warn
		r.Fix = "Builds will be slow. Raise processors= in .wslconfig on Windows."
		return r
	}
	r.Status = Pass
	return r
}

func checkKVM(ctx context.Context, a host.Adapter) Result {
	r := Result{ID: "PF-KVM", Title: "Hardware virtualization for the boot test"}
	caps, err := a.Capabilities(ctx)
	if err != nil {
		r.Status, r.Detail = Skipped, err.Error()
		return r
	}
	if !caps.KVM {
		r.Status, r.Detail = Warn, caps.KVMDetail
		r.Fix = "The boot test still runs, slowly, with software emulation."
		return r
	}
	r.Status, r.Detail = Pass, "/dev/kvm usable"
	return r
}

func checkDNS(ctx context.Context, a host.Adapter) Result {
	r := Result{ID: "PF-NET", Title: "Network name resolution"}
	if _, err := host.Output(ctx, a, "getent", "hosts", "deb.debian.org"); err != nil {
		r.Status, r.Detail = Warn, "deb.debian.org did not resolve; builds need the network unless every input is cached"
		r.Fix = "Check the build environment's DNS (on WSL2: /etc/resolv.conf, or networkingMode in .wslconfig)."
		return r
	}
	r.Status, r.Detail = Pass, "deb.debian.org resolves"
	return r
}
