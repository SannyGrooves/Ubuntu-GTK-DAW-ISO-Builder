package preflight

// Checks added for the Linux app: the tools the engine and the theme step really call, how
// root is obtained, what file system the work directory is on, and, when the app itself runs
// inside a WSL2 distro, the WSL facts that decide whether a build and the GUI will work.

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"isobuilder/internal/host"
)

// windowsFS are file system types that mean "a Windows drive or a network share": the build
// needs symlinks, device nodes, ownership and xattrs there, and gets none of them reliably.
var windowsFS = map[string]bool{
	"v9fs": true, "9p": true, "drvfs": true, "ntfs": true, "ntfs3": true, "fuseblk": true,
	"msdos": true, "vfat": true, "exfat": true, "cifs": true, "smb2": true,
}

// checkWorkFS is the second half of PF-WORKDIR: the directory exists, and it is not on NTFS.
// When `stat` cannot tell, the check still passes and says so (the mkdir did succeed).
func checkWorkFS(ctx context.Context, a host.Adapter, wd string) Result {
	r := Result{ID: "PF-WORKDIR", Title: "Work directory on the Linux file system", Status: Pass, Detail: wd}
	t, err := host.Output(ctx, a, "stat", "-f", "-c", "%T", wd)
	if err != nil || t == "" {
		r.Detail = wd + " (file system type not checked)"
		return r
	}
	if windowsFS[strings.ToLower(t)] {
		r.Status = Fail
		r.Detail = fmt.Sprintf("%s is on a %s file system (a Windows drive or network share)", wd, t)
		r.Fix = "Keep the work directory on the Linux disk: unset XDG_CACHE_HOME, or point it at a folder in your Linux home (/home/<you>), never under /mnt/c."
		return r
	}
	r.Detail = fmt.Sprintf("%s (%s)", wd, t)
	return r
}

// checkEngineTools covers what the engine scripts call on the host besides the ISO tools:
// python3 with PyYAML (install-sources), curl (fetching pins) and util-linux (the build sandbox).
func checkEngineTools(ctx context.Context, a host.Adapter) Result {
	const id, title = "PF-ENGINE-TOOLS", "Engine tools"
	fix := "Install them in the build environment (sudo apt install python3 python3-yaml curl util-linux)."
	r := checkTools(ctx, a, id, title, Fail, []string{"python3", "curl", "unshare", "nsenter", "flock"}, fix)
	if r.Status == Skipped {
		return r
	}
	var absent []string
	if r.Status == Fail {
		absent = strings.Split(strings.TrimPrefix(r.Detail, "missing: "), ", ")
	}
	havePython := true
	for _, t := range absent {
		if t == "python3" {
			havePython = false
		}
	}
	if havePython { // PyYAML can only be probed when python3 exists
		if err := host.Check(ctx, a, "python3", "-c", "import yaml"); err != nil {
			if ctx.Err() != nil {
				return Result{ID: id, Title: title, Status: Skipped, Detail: ctx.Err().Error()}
			}
			absent = append(absent, "python3-yaml (PyYAML)")
		}
	}
	if len(absent) > 0 {
		return Result{ID: id, Title: title, Status: Fail, Detail: "missing: " + strings.Join(absent, ", "), Fix: fix}
	}
	return Result{ID: id, Title: title, Status: Pass, Detail: "python3 with PyYAML, curl, unshare, nsenter, flock"}
}

// checkRoot runs `id -u` the way the engine will run every stage and reports the result. It is
// the honest test: on WSL2 it goes through wsl.exe -u root, elsewhere through sudo.
func checkRoot(ctx context.Context, a host.Adapter) Result {
	r := Result{ID: "PF-ROOT", Title: "Root access for chroot and mounts"}
	method, how := "", ""
	if e, ok := a.(host.Elevator); ok {
		method, how = e.RootMethod(ctx)
	}
	// A sudo password prompt waits for the user; give it time, but not forever.
	rctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	var out, errb bytes.Buffer
	code, err := a.Run(rctx, host.Command{Args: []string{"id", "-u"}, Root: true, Stdout: &out, Stderr: &errb})
	got := strings.TrimSpace(out.String())
	switch {
	case ctx.Err() != nil:
		r.Status, r.Detail = Skipped, ctx.Err().Error()
		return r
	case err != nil || code != 0 || got != "0":
		r.Status = Fail
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = got
		}
		switch {
		case err != nil:
			msg = err.Error()
		case code == 0:
			msg = "id -u printed " + strconv.Quote(got) + ", expected 0"
		case msg == "":
			msg = fmt.Sprintf("exit %d", code)
		}
		if len(msg) > 300 {
			msg = "…" + msg[len(msg)-300:]
		}
		if how != "" {
			msg = how + ": " + msg
		}
		r.Detail, r.Fix = msg, rootFix(method)
		return r
	}
	r.Status = Pass
	r.Detail = "commands run as root"
	if how != "" {
		r.Detail += " through " + how
	}
	return r
}

func rootFix(method string) string {
	switch method {
	case "wsl-interop":
		return "Run `wsl.exe -u root id -u` in Windows Terminal to see the error. If it says the distro is busy or locked, run `wsl --shutdown` and start the app again."
	case "sudo":
		return "The build needs root for chroot and mounts. Start it from a terminal (isobuilder-cli) so sudo can ask for your password, or allow passwordless sudo for your user. Inside WSL2 the app uses wsl.exe -u root instead: check that Windows interop is on ([interop] enabled=true in /etc/wsl.conf)."
	}
	return "Run `wsl.exe -u root id -u` in Windows Terminal to see the error. If it says the distro is busy or locked, run `wsl --shutdown`."
}

// wslChecks reports the facts of a WSL distro when the adapter says the app runs inside one.
// A plain Linux machine and the Windows host's adapter return nothing here.
func wslChecks(ctx context.Context, a host.Adapter) []Result {
	e, ok := a.(host.Environmental)
	if !ok {
		return nil
	}
	env := e.Environment(ctx)
	if env.Kind == "" {
		return nil
	}
	var rs []Result

	wsl := Result{ID: "PF-WSL", Title: "WSL version"}
	switch {
	case env.Kind != "wsl2":
		wsl.Status = Fail
		wsl.Detail = fmt.Sprintf("distro %s runs as WSL 1, which has no mount namespaces and cannot run the build", env.Distro)
		wsl.Fix = fmt.Sprintf("In Windows Terminal run: wsl --set-version %s 2", env.Distro)
	default:
		wsl.Status = Pass
		wsl.Detail = "WSL2, distro " + env.Distro
		if env.Systemd {
			wsl.Detail += ", systemd on"
		}
	}
	rs = append(rs, wsl)

	gui := Result{ID: "PF-WSLG", Title: "WSLg display for the desktop app"}
	if env.GUI {
		gui.Status, gui.Detail = Pass, "a display server is reachable"
	} else {
		gui.Status = Warn
		gui.Detail = "no WSLg display found (DISPLAY and WAYLAND_DISPLAY are empty or /mnt/wslg is missing)"
		gui.Fix = "The command line (isobuilder-cli) still works. For the window: update WSL with `wsl --update`, run `wsl --shutdown`, and start the distro again."
	}
	rs = append(rs, gui)

	interop := Result{ID: "PF-WSL-INTEROP", Title: "Windows interop"}
	if env.Interop {
		interop.Status, interop.Detail = Pass, "Windows programs can be started (root through wsl.exe, Show in Explorer)"
	} else {
		interop.Status = Warn
		interop.Detail = "Windows interop is off: the build asks for sudo instead of wsl.exe -u root, and Show in Explorer is unavailable"
		interop.Fix = "Set [interop] enabled=true in /etc/wsl.conf (and appendWindowsPath=true), then run wsl --shutdown."
	}
	rs = append(rs, interop)

	rs = append(rs, checkWSLConfig(ctx, a, env))
	return rs
}

// checkWSLConfig reads %UserProfile%\.wslconfig. It explains a missing /dev/kvm and a small VM;
// PF-RAM and PF-KVM still measure the real values.
func checkWSLConfig(ctx context.Context, a host.Adapter, env host.EnvInfo) Result {
	r := Result{ID: "PF-WSLCONFIG", Title: ".wslconfig on Windows"}
	if env.WindowsHome == "" {
		r.Status, r.Detail = Skipped, "the Windows profile folder was not found (interop off?), so .wslconfig was not read"
		return r
	}
	file := env.WindowsHome + "/.wslconfig"
	text, err := host.Output(ctx, a, "cat", file)
	if err != nil {
		if ctx.Err() != nil {
			r.Status, r.Detail = Skipped, ctx.Err().Error()
			return r
		}
		r.Status, r.Detail = Pass, "no .wslconfig: WSL defaults apply (half of the RAM, all processors, nested virtualization on)"
		return r
	}
	kv := parseWSLConfig(text)
	var notes, warns []string
	if m, ok := kv["memory"]; ok {
		notes = append(notes, "memory="+m)
		if g, ok := parseSizeGiB(m); ok && g < 8 {
			warns = append(warns, fmt.Sprintf("memory=%s is below the 8 GiB a build needs", m))
		}
	}
	if p, ok := kv["processors"]; ok {
		notes = append(notes, "processors="+p)
	}
	if n, ok := kv["nestedvirtualization"]; ok {
		notes = append(notes, "nestedVirtualization="+n)
		if strings.EqualFold(n, "false") {
			warns = append(warns, "nestedVirtualization=false, so the boot test has no /dev/kvm and runs slowly")
		}
	}
	if len(warns) > 0 {
		r.Status = Warn
		r.Detail = strings.Join(warns, "; ")
		r.Fix = "Edit " + file + " ([wsl2] section), then run `wsl --shutdown` in Windows Terminal."
		return r
	}
	r.Status = Pass
	r.Detail = ".wslconfig read"
	if len(notes) > 0 {
		r.Detail += ": " + strings.Join(notes, ", ")
	}
	return r
}

// byteOrderMark is what Windows editors put at the start of a file. It is built from the rune,
// not written out, so no BOM ever sits in this source file (scripts/ci/hygiene).
var byteOrderMark = string(rune(0xFEFF))

// parseWSLConfig returns the keys of the [wsl2] section, lower-cased.
func parseWSLConfig(s string) map[string]string {
	kv := map[string]string{}
	section := ""
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), byteOrderMark))
		switch {
		case line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";"):
		case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			section = strings.ToLower(strings.Trim(line, "[] "))
		case section == "wsl2":
			if k, v, ok := strings.Cut(line, "="); ok {
				kv[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
			}
		}
	}
	return kv
}

// parseSizeGiB reads the sizes .wslconfig accepts: 8GB, 8G, 8192MB, 8589934592 (bytes).
func parseSizeGiB(s string) (float64, bool) {
	t := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(s), " ", ""))
	mult := 1.0 / (1 << 30) // a bare number is bytes
	// Longer suffixes first: "GB" must win over "B".
	for _, u := range []struct {
		suffix string
		gib    float64
	}{{"TB", 1024}, {"GB", 1}, {"MB", 1.0 / 1024}, {"KB", 1.0 / (1024 * 1024)}, {"T", 1024}, {"G", 1}, {"M", 1.0 / 1024}, {"K", 1.0 / (1024 * 1024)}, {"B", 1.0 / (1 << 30)}} {
		if strings.HasSuffix(t, u.suffix) {
			t, mult = strings.TrimSuffix(t, u.suffix), u.gib
			break
		}
	}
	n, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return 0, false
	}
	return n * mult, true
}
