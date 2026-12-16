package linuxnative

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strings"
	"time"

	"isobuilder/internal/host"
	"isobuilder/internal/host/wsl2"
)

// WSL describes the WSL distro this process runs in. The zero value means "not WSL".
//
// This is not a third host (brief rule 1): the machine is a Linux x64 machine and the same
// LinuxNative adapter drives it. WSL only changes how root is obtained, which paths a user may
// type, and which extra facts the preflight reports.
type WSL struct {
	Active    bool   // the kernel is a WSL kernel
	Version   int    // 1 or 2; 0 when not WSL
	Distro    string // WSL_DISTRO_NAME, or asked of wslpath when a session does not have it
	Automount string // root of the Windows drives, "/mnt" unless /etc/wsl.conf says otherwise
	Interop   bool   // Windows programs can be started from here
	WSLExe    string // wsl.exe, when Interop
	WSLg      bool   // a display server is reachable
	Systemd   bool
}

// Probe reads the machine. Tests replace the functions.
type Probe struct {
	ReadFile func(string) ([]byte, error)
	Getenv   func(string) string
	Exists   func(string) bool
	LookPath func(string) (string, error)
	// RootPath returns the Windows form of "/" (wslpath -w /): \\wsl.localhost\<distro>\.
	RootPath func() (string, error)
}

// OSProbe reads the real machine.
func OSProbe() Probe {
	return Probe{
		ReadFile: os.ReadFile,
		Getenv:   os.Getenv,
		Exists:   func(p string) bool { _, err := os.Stat(p); return err == nil },
		LookPath: exec.LookPath,
		RootPath: func() (string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, "wslpath", "-w", "/").Output()
			return string(out), err
		},
	}
}

var distroRoot = regexp.MustCompile(`^(?i:\\\\wsl(?:\.localhost|\$))\\([^\\]+)\\?$`)

// distroName reads the distro's name from the Windows form of "/". A desktop started by a system
// service (xrdp, a VNC server) has no WSL_DISTRO_NAME, and without the name the app cannot call
// wsl.exe for root and falls back to a sudo password nobody can type.
func distroName(p Probe) string {
	if p.RootPath == nil {
		return ""
	}
	root, err := p.RootPath()
	if err != nil {
		return ""
	}
	if m := distroRoot.FindStringSubmatch(strings.TrimSpace(root)); m != nil {
		return m[1]
	}
	return ""
}

// DetectWSL reports whether the machine is a WSL distro and what it offers.
func DetectWSL(p Probe) WSL {
	var w WSL
	kernel := ""
	for _, f := range []string{"/proc/sys/kernel/osrelease", "/proc/version"} {
		if b, err := p.ReadFile(f); err == nil && len(b) > 0 {
			kernel = strings.ToLower(string(b))
			break
		}
	}
	isWSLKernel := strings.Contains(kernel, "microsoft") || strings.Contains(kernel, "wsl")
	w.Distro = p.Getenv("WSL_DISTRO_NAME")
	if !isWSLKernel && w.Distro == "" {
		return WSL{}
	}
	w.Active = true
	if w.Distro == "" {
		w.Distro = distroName(p)
	}
	// WSL2 kernels say "microsoft-standard-WSL2" (older ones "microsoft-standard"); WSL 1 says
	// "Microsoft" with no "-standard".
	w.Version = 1
	if strings.Contains(kernel, "wsl2") || strings.Contains(kernel, "microsoft-standard") {
		w.Version = 2
	}
	w.Automount = automountRoot(p)
	w.Systemd = strings.TrimSpace(readString(p, "/proc/1/comm")) == "systemd"
	registered := p.Exists("/proc/sys/fs/binfmt_misc/WSLInterop") || p.Exists("/proc/sys/fs/binfmt_misc/WSLInterop-late")
	if registered {
		if exe, err := p.LookPath("wsl.exe"); err == nil && exe != "" {
			w.WSLExe = exe
		} else if c := w.Automount + "/c/Windows/System32/wsl.exe"; p.Exists(c) {
			w.WSLExe = c
		}
		w.Interop = w.WSLExe != ""
	}
	w.WSLg = p.Exists("/mnt/wslg") && (p.Getenv("WAYLAND_DISPLAY") != "" || p.Getenv("DISPLAY") != "")
	return w
}

func readString(p Probe, name string) string {
	b, err := p.ReadFile(name)
	if err != nil {
		return ""
	}
	return string(b)
}

// automountRoot reads [automount] root from /etc/wsl.conf; the default is /mnt.
func automountRoot(p Probe) string {
	root := "/mnt"
	sc := bufio.NewScanner(strings.NewReader(readString(p, "/etc/wsl.conf")))
	section := ""
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";"):
		case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			section = strings.ToLower(strings.Trim(line, "[]"))
		case section == "automount":
			k, v, ok := strings.Cut(line, "=")
			if ok && strings.EqualFold(strings.TrimSpace(k), "root") {
				if v = strings.Trim(strings.TrimSpace(v), `"`); strings.HasPrefix(v, "/") {
					root = path.Clean(v)
				}
			}
		}
	}
	return root
}

// paths returns the path converter for this distro. Its methods do not start any process.
func (w WSL) paths() *wsl2.Adapter {
	a := wsl2.New(w.Distro)
	a.AutomountRoot = w.Automount
	return a
}

var windowsStyle = regexp.MustCompile(`^(?:[A-Za-z]:(?:[\\/]|$)|\\\\)`)

// IsWindowsPath reports whether p looks like a Windows path (C:\x, C:/x or \\server\share).
func IsWindowsPath(p string) bool { return windowsStyle.MatchString(p) }

// FromWindows converts a Windows path typed or pasted by the user to the Linux path in this
// distro: C:\Users\me\a.iso -> /mnt/c/Users/me/a.iso and \\wsl.localhost\<distro>\x -> /x.
// Linux paths pass through unchanged. Outside WSL the path is returned as given.
func (w WSL) FromWindows(p string) (string, error) {
	if !w.Active || !IsWindowsPath(p) {
		return p, nil
	}
	return w.paths().ToLinuxPath(p)
}

// ToWindows returns the Windows form of a Linux path for display and for Windows programs:
// /mnt/c/x -> C:\x, any other path -> \\wsl.localhost\<distro>\... Outside WSL it returns p.
func (w WSL) ToWindows(linuxPath string) string {
	if !w.Active || !strings.HasPrefix(linuxPath, "/") {
		return linuxPath
	}
	s, err := w.paths().ToHostPath(linuxPath)
	if err != nil {
		return linuxPath
	}
	return s
}

// OnWindowsDrive reports whether a Linux path is on a Windows drive (the 9P mount).
func (w WSL) OnWindowsDrive(linuxPath string) bool {
	return w.Active && w.paths().IsOnWindowsDrive(linuxPath)
}

// windowsHome asks Windows for %USERPROFILE% and returns it as a Linux path, or "".
func (a *Adapter) windowsHome(ctx context.Context, w WSL) string {
	if !w.Active || !w.Interop {
		return ""
	}
	cmdExe, err := a.lookPath("cmd.exe")
	if err != nil {
		cmdExe = w.Automount + "/c/Windows/System32/cmd.exe"
	}
	var out strings.Builder
	// cmd.exe refuses a UNC working directory, so start it on the C: drive.
	code, err := a.run(ctx, cmdExe, []string{"/D", "/C", "echo %USERPROFILE%"}, w.Automount+"/c", nil, nil, &out, nil)
	if err != nil || code != 0 {
		return ""
	}
	win := strings.TrimSpace(strings.ReplaceAll(out.String(), "\r", ""))
	if !windowsStyle.MatchString(win) || strings.Contains(win, "%") {
		return ""
	}
	lin, err := w.FromWindows(win)
	if err != nil || !a.isDir(lin) {
		return ""
	}
	return lin
}

// Environment implements host.Environmental.
func (a *Adapter) Environment(ctx context.Context) host.EnvInfo {
	w := a.WSL()
	if !w.Active {
		return host.EnvInfo{}
	}
	kind := "wsl2"
	if w.Version != 2 {
		kind = "wsl1"
	}
	a.mu.Lock()
	if !a.homeKnown {
		a.winHome, a.homeKnown = a.windowsHome(ctx, w), true
	}
	home := a.winHome
	a.mu.Unlock()
	return host.EnvInfo{Kind: kind, Distro: w.Distro, Automount: w.Automount, Interop: w.Interop,
		GUI: w.WSLg, Systemd: w.Systemd, WindowsHome: home}
}

var _ host.Environmental = (*Adapter)(nil)
