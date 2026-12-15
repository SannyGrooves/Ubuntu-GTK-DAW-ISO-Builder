package linuxnative

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"isobuilder/internal/host"
)

// machine builds a Probe for a pretend Linux machine.
type machine struct {
	files   map[string]string
	env     map[string]string
	exists  map[string]bool
	onPath  map[string]string
	missing map[string]bool
}

func (m machine) probe() Probe {
	return Probe{
		ReadFile: func(p string) ([]byte, error) {
			if s, ok := m.files[p]; ok {
				return []byte(s), nil
			}
			return nil, os.ErrNotExist
		},
		Getenv: func(k string) string { return m.env[k] },
		Exists: func(p string) bool { _, ok := m.files[p]; return ok || m.exists[p] },
		LookPath: func(n string) (string, error) {
			if p, ok := m.onPath[n]; ok {
				return p, nil
			}
			return "", errors.New("not found")
		},
	}
}

func wsl2Machine() machine {
	return machine{
		files: map[string]string{
			"/proc/sys/kernel/osrelease": "6.18.54.1-microsoft-standard-WSL2\n",
			"/proc/1/comm":               "systemd\n",
			"/etc/wsl.conf":              "[boot]\nsystemd=true\n\n[user]\ndefault=user\n",
		},
		env:    map[string]string{"WSL_DISTRO_NAME": "Ubuntu-26.04", "DISPLAY": ":0", "WAYLAND_DISPLAY": "wayland-0"},
		exists: map[string]bool{"/proc/sys/fs/binfmt_misc/WSLInterop": true, "/mnt/wslg": true},
		onPath: map[string]string{"wsl.exe": "/mnt/c/WINDOWS/system32/wsl.exe", "cmd.exe": "/mnt/c/WINDOWS/system32/cmd.exe"},
	}
}

func TestDetectWSL2(t *testing.T) {
	w := DetectWSL(wsl2Machine().probe())
	want := WSL{Active: true, Version: 2, Distro: "Ubuntu-26.04", Automount: "/mnt", Interop: true,
		WSLExe: "/mnt/c/WINDOWS/system32/wsl.exe", WSLg: true, Systemd: true}
	if !reflect.DeepEqual(w, want) {
		t.Fatalf("got  %+v\nwant %+v", w, want)
	}
}

func TestDetectPlainLinux(t *testing.T) {
	m := machine{files: map[string]string{"/proc/sys/kernel/osrelease": "6.8.0-45-generic\n"}, env: map[string]string{"DISPLAY": ":0"}}
	if w := DetectWSL(m.probe()); w.Active || w.Version != 0 || w.Interop || w.WSLg {
		t.Fatalf("plain Linux detected as %+v", w)
	}
}

func TestDetectWSL1(t *testing.T) {
	m := wsl2Machine()
	m.files["/proc/sys/kernel/osrelease"] = "4.4.0-19041-Microsoft\n"
	w := DetectWSL(m.probe())
	if !w.Active || w.Version != 1 {
		t.Fatalf("got %+v", w)
	}
}

// Old WSL2 kernels do not say "WSL2" in their release string.
func TestDetectOldWSL2Kernel(t *testing.T) {
	m := wsl2Machine()
	m.files["/proc/sys/kernel/osrelease"] = "5.10.16.3-microsoft-standard\n"
	if w := DetectWSL(m.probe()); w.Version != 2 {
		t.Fatalf("got %+v", w)
	}
}

func TestDetectWSLFallsBackToProcVersion(t *testing.T) {
	m := wsl2Machine()
	delete(m.files, "/proc/sys/kernel/osrelease")
	m.files["/proc/version"] = "Linux version 6.6.36.3-microsoft-standard-WSL2 (root@x) (gcc)"
	if w := DetectWSL(m.probe()); !w.Active || w.Version != 2 {
		t.Fatalf("got %+v", w)
	}
}

func TestInteropOffMeansNoInterop(t *testing.T) {
	m := wsl2Machine()
	delete(m.exists, "/proc/sys/fs/binfmt_misc/WSLInterop")
	if w := DetectWSL(m.probe()); !w.Active || w.Interop || w.WSLExe != "" {
		t.Fatalf("got %+v", w)
	}
}

func TestInteropNeedsWSLExe(t *testing.T) {
	m := wsl2Machine()
	m.onPath = nil // appendWindowsPath=false: wsl.exe is not on PATH and /mnt/c is not mounted
	if w := DetectWSL(m.probe()); w.Interop {
		t.Fatalf("interop without wsl.exe: %+v", w)
	}
	m.exists["/mnt/c/Windows/System32/wsl.exe"] = true // found by its full path
	if w := DetectWSL(m.probe()); !w.Interop || w.WSLExe != "/mnt/c/Windows/System32/wsl.exe" {
		t.Fatalf("got %+v", w)
	}
}

func TestInteropLateRegistration(t *testing.T) {
	m := wsl2Machine()
	delete(m.exists, "/proc/sys/fs/binfmt_misc/WSLInterop")
	m.exists["/proc/sys/fs/binfmt_misc/WSLInterop-late"] = true
	if w := DetectWSL(m.probe()); !w.Interop {
		t.Fatalf("got %+v", w)
	}
}

func TestCustomAutomountRoot(t *testing.T) {
	m := wsl2Machine()
	m.files["/etc/wsl.conf"] = "# mine\n[automount]\nenabled = true\nroot = \"/windir/\"\n[interop]\nenabled=true\n"
	m.onPath = nil
	m.exists["/windir/c/Windows/System32/wsl.exe"] = true
	w := DetectWSL(m.probe())
	if w.Automount != "/windir" || !w.Interop {
		t.Fatalf("got %+v", w)
	}
	if got, _ := w.FromWindows(`D:\isos\a.iso`); got != "/windir/d/isos/a.iso" {
		t.Errorf("FromWindows = %q", got)
	}
	if got := w.ToWindows("/windir/d/isos/a.iso"); got != `D:\isos\a.iso` {
		t.Errorf("ToWindows = %q", got)
	}
}

func TestNoDisplayMeansNoWSLg(t *testing.T) {
	m := wsl2Machine()
	m.env = map[string]string{"WSL_DISTRO_NAME": "Ubuntu-26.04"}
	if w := DetectWSL(m.probe()); w.WSLg {
		t.Fatalf("WSLg without a display: %+v", w)
	}
}

func TestPathConversion(t *testing.T) {
	w := DetectWSL(wsl2Machine().probe())
	from := map[string]string{
		`C:\Users\me\Downloads\ubuntu.iso`: "/mnt/c/Users/me/Downloads/ubuntu.iso",
		`c:/Users/me/x`:                    "/mnt/c/Users/me/x",
		`D:\`:                              "/mnt/d",
		`\\wsl.localhost\Ubuntu-26.04\home\user\p`: "/home/user/p",
		`\\wsl$\Ubuntu-26.04\home\user\p`:          "/home/user/p",
		"/home/user/already":                       "/home/user/already",
		"relative/dir":                             "relative/dir",
	}
	for in, want := range from {
		got, err := w.FromWindows(in)
		if err != nil || got != want {
			t.Errorf("FromWindows(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := w.FromWindows(`\\wsl.localhost\Debian\home\x`); err == nil {
		t.Error("a path in another distro must be refused")
	}
	if _, err := w.FromWindows(`\\fileserver\share\a.iso`); err == nil {
		t.Error("a network share must be refused")
	}
	to := map[string]string{
		"/mnt/c/Users/me/a.iso": `C:\Users\me\a.iso`,
		"/home/user/p":          `\\wsl.localhost\Ubuntu-26.04\home\user\p`,
		"/mnt/wslg/x":           `\\wsl.localhost\Ubuntu-26.04\mnt\wslg\x`,
	}
	for in, want := range to {
		if got := w.ToWindows(in); got != want {
			t.Errorf("ToWindows(%q) = %q; want %q", in, got, want)
		}
	}
	if !w.OnWindowsDrive("/mnt/c/x") || w.OnWindowsDrive("/home/user") {
		t.Error("OnWindowsDrive is wrong")
	}
	// Outside WSL nothing is converted.
	var none WSL
	if got, _ := none.FromWindows(`C:\x`); got != `C:\x` {
		t.Errorf("non-WSL FromWindows changed the path: %q", got)
	}
	if got := none.ToWindows("/mnt/c/x"); got != "/mnt/c/x" {
		t.Errorf("non-WSL ToWindows changed the path: %q", got)
	}
}

func TestIsWindowsPath(t *testing.T) {
	for p, want := range map[string]bool{`C:\x`: true, `c:/x`: true, `C:`: true, `\\srv\s`: true, "/mnt/c": false, "a:b": false, "": false, "relative": false} {
		if got := IsWindowsPath(p); got != want {
			t.Errorf("IsWindowsPath(%q) = %v", p, got)
		}
	}
}

// ---- adapter ----

type call struct {
	name  string
	args  []string
	dir   string
	env   []string
	stdin io.Reader
}

type recorder struct {
	calls []call
	code  int
	out   string
}

func (r *recorder) run(ctx context.Context, name string, args []string, dir string, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	r.calls = append(r.calls, call{name, args, dir, env, stdin})
	if stdout != nil && r.out != "" {
		io.WriteString(stdout, r.out)
	}
	return r.code, nil
}

func adapterOn(m machine, euid int, terminal bool) (*Adapter, *recorder) {
	p := m.probe()
	rec := &recorder{}
	return &Adapter{Probe: &p, RunProc: rec.run, Euid: func() int { return euid }, Terminal: func() bool { return terminal }}, rec
}

func TestRootMethodChoice(t *testing.T) {
	wsl1 := wsl2Machine()
	wsl1.files["/proc/sys/kernel/osrelease"] = "4.4.0-19041-Microsoft"
	nointerop := wsl2Machine()
	delete(nointerop.exists, "/proc/sys/fs/binfmt_misc/WSLInterop")
	plain := machine{files: map[string]string{"/proc/sys/kernel/osrelease": "6.8.0-generic"}}
	cases := []struct {
		name     string
		m        machine
		euid     int
		terminal bool
		want     string
	}{
		{"already root in WSL2", wsl2Machine(), 0, false, "root"},
		{"WSL2 uses wsl.exe even without a terminal", wsl2Machine(), 1000, false, "wsl-interop"},
		{"WSL2 uses wsl.exe in a terminal too", wsl2Machine(), 1000, true, "wsl-interop"},
		{"WSL1 cannot", wsl1, 1000, true, "sudo"},
		{"WSL2 with interop off falls back to sudo", nointerop, 1000, true, "sudo"},
		{"plain Linux in a terminal", plain, 1000, true, "sudo"},
		{"plain Linux without a terminal", plain, 1000, false, "sudo"},
	}
	for _, c := range cases {
		a, _ := adapterOn(c.m, c.euid, c.terminal)
		id, detail := a.RootMethod(context.Background())
		if id != c.want || detail == "" {
			t.Errorf("%s: got %q (%s), want %q", c.name, id, detail, c.want)
		}
	}
	a, _ := adapterOn(plain, 1000, false)
	if _, d := a.RootMethod(context.Background()); !strings.Contains(d, "no terminal") {
		t.Errorf("sudo without a terminal must say so: %q", d)
	}
}

func TestRunAsRootThroughWSLInterop(t *testing.T) {
	a, rec := adapterOn(wsl2Machine(), 1000, false)
	code, err := a.Run(context.Background(), host.Command{Args: []string{"bash", "-c", "echo $0 $1", "tag", "/work dir"},
		Dir: "/home/user", Env: []string{"A=1"}, Root: true, Stdin: strings.NewReader("x")})
	if err != nil || code != 0 {
		t.Fatalf("Run = %d, %v", code, err)
	}
	if len(rec.calls) != 1 {
		t.Fatalf("calls: %+v", rec.calls)
	}
	c := rec.calls[0]
	if c.name != "/mnt/c/WINDOWS/system32/wsl.exe" {
		t.Errorf("program = %q", c.name)
	}
	wantArgs := []string{"-d", "Ubuntu-26.04", "-u", "root", "--cd", "/home/user", "--exec", "env", "A=1", "bash", "-c", "echo $0 $1", "tag", "/work dir"}
	if !reflect.DeepEqual(c.args, wantArgs) {
		t.Errorf("args\n got %q\nwant %q", c.args, wantArgs)
	}
	joined := strings.Join(c.env, " ")
	if !strings.Contains(joined, "WSL_UTF8=1") || !strings.Contains(joined, "WSLENV=") || !strings.HasSuffix(joined, "WSL_UTF8") {
		t.Errorf("env = %q: WSL_UTF8 must be set and listed in WSLENV", joined)
	}
	if c.stdin == nil {
		t.Error("stdin was not passed on (the sandbox keeper waits on it)")
	}
}

func TestRunAsRootInheritsExistingWSLENV(t *testing.T) {
	t.Setenv("WSLENV", "FOO/p")
	a, rec := adapterOn(wsl2Machine(), 1000, false)
	a.Run(context.Background(), host.Command{Args: []string{"id"}, Root: true})
	if env := strings.Join(rec.calls[0].env, " "); !strings.Contains(env, "WSLENV=FOO/p:WSL_UTF8") {
		t.Errorf("env = %q", env)
	}
}

func TestPlainCommandsRunDirectly(t *testing.T) {
	a, rec := adapterOn(wsl2Machine(), 1000, false)
	a.Run(context.Background(), host.Command{Args: []string{"uname", "-sr"}, Dir: "/tmp", Env: []string{"B=2"}})
	c := rec.calls[0]
	if c.name != "uname" || !reflect.DeepEqual(c.args, []string{"-sr"}) || c.dir != "/tmp" || !reflect.DeepEqual(c.env, []string{"B=2"}) {
		t.Errorf("call = %+v", c)
	}
}

func TestRootCommandsAsRootRunDirectly(t *testing.T) {
	a, rec := adapterOn(wsl2Machine(), 0, false)
	a.Run(context.Background(), host.Command{Args: []string{"id", "-u"}, Root: true})
	if c := rec.calls[0]; c.name != "id" {
		t.Errorf("call = %+v", c)
	}
}

// Off WSL the behaviour is unchanged: sudo with the reason in its prompt.
func TestSudoPathIsUnchangedOffWSL(t *testing.T) {
	plain := machine{files: map[string]string{"/proc/sys/kernel/osrelease": "6.8.0-generic"}}
	a, rec := adapterOn(plain, 1000, true)
	a.Run(context.Background(), host.Command{Args: []string{"id", "-u"}, Root: true, Env: []string{"A=1"}})
	c := rec.calls[0]
	want := []string{"-p", "ISO Builder needs root for chroot and mounts. Password for %u: ", "--", "env", "A=1", "id", "-u"}
	if c.name != "sudo" || !reflect.DeepEqual(c.args, want) || c.env != nil {
		t.Errorf("call = %+v", c)
	}
}

func TestCapabilitiesProbeAsRootWhenRootIsFree(t *testing.T) {
	a, rec := adapterOn(wsl2Machine(), 1000, false)
	caps, err := a.Capabilities(context.Background())
	if err != nil || !caps.KVM {
		t.Fatalf("caps = %+v, %v", caps, err)
	}
	if rec.calls[0].name != "/mnt/c/WINDOWS/system32/wsl.exe" {
		t.Errorf("KVM was probed as the user, not as root: %+v", rec.calls[0])
	}
}

func TestCapabilitiesWithoutKVMExplainsNestedVirtualization(t *testing.T) {
	a, rec := adapterOn(wsl2Machine(), 1000, false)
	rec.code = 1
	caps, _ := a.Capabilities(context.Background())
	if caps.KVM || !strings.Contains(caps.KVMDetail, "nestedVirtualization") {
		t.Fatalf("caps = %+v", caps)
	}
}

func TestToLinuxPathConvertsWindowsPathsOnlyInWSL(t *testing.T) {
	a, _ := adapterOn(wsl2Machine(), 1000, false)
	if got, err := a.ToLinuxPath(`C:\Users\me\a.iso`); err != nil || got != "/mnt/c/Users/me/a.iso" {
		t.Errorf("WSL: %q, %v", got, err)
	}
	if got, err := a.ToLinuxPath("/home/user/a.iso"); err != nil || got != "/home/user/a.iso" {
		t.Errorf("WSL Linux path: %q, %v", got, err)
	}
	plain := machine{files: map[string]string{"/proc/sys/kernel/osrelease": "6.8.0-generic"}}
	b, _ := adapterOn(plain, 1000, false)
	if _, err := b.ToLinuxPath(`C:\Users\me\a.iso`); err == nil {
		t.Error("plain Linux must not guess at Windows paths")
	}
	// ToHostPath stays a Linux path: the app reads these files itself.
	if got, _ := a.ToHostPath("/mnt/c/x/../y"); got != "/mnt/c/y" {
		t.Errorf("ToHostPath = %q", got)
	}
}

func TestWorkDirRefusesAWindowsDrive(t *testing.T) {
	a, _ := adapterOn(wsl2Machine(), 1000, false)
	a.Base = "/mnt/c/Users/me/cache"
	if _, err := a.WorkDir(context.Background()); err == nil || !strings.Contains(err.Error(), "Windows drive") {
		t.Fatalf("err = %v", err)
	}
	a.Base = "/home/user/.cache"
	if wd, err := a.WorkDir(context.Background()); err != nil || wd != "/home/user/.cache/isobuilder/work" {
		t.Fatalf("wd = %q, %v", wd, err)
	}
}

func TestEnvironmentFindsTheWindowsProfile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a Linux-style temporary directory to stand in for the automount root")
	}
	dir := t.TempDir()
	m := wsl2Machine()
	m.files["/etc/wsl.conf"] = "[automount]\nroot=" + filepath.ToSlash(dir) + "\n"
	if err := os.MkdirAll(filepath.Join(dir, "c", "Users", "me"), 0o755); err != nil {
		t.Fatal(err)
	}
	m.exists[filepath.ToSlash(dir)+"/c/Windows/System32/wsl.exe"] = true
	m.onPath = nil
	a, rec := adapterOn(m, 1000, false)
	rec.out = "C:\\Users\\me\r\n"
	env := a.Environment(context.Background())
	if env.Kind != "wsl2" || env.Distro != "Ubuntu-26.04" || !env.Interop || !env.GUI || !env.Systemd {
		t.Fatalf("env = %+v", env)
	}
	if want := filepath.ToSlash(dir) + "/c/Users/me"; env.WindowsHome != want {
		t.Fatalf("WindowsHome = %q, want %q", env.WindowsHome, want)
	}
	if n := len(rec.calls); n != 1 || !strings.HasSuffix(rec.calls[0].name, "cmd.exe") {
		t.Fatalf("calls = %+v", rec.calls)
	}
	a.Environment(context.Background()) // cached: no second cmd.exe
	if len(rec.calls) != 1 {
		t.Errorf("the Windows profile was asked for twice")
	}
}

func TestEnvironmentIgnoresAnUnexpandedProfile(t *testing.T) {
	a, rec := adapterOn(wsl2Machine(), 1000, false)
	rec.out = "%USERPROFILE%\r\n"
	if env := a.Environment(context.Background()); env.WindowsHome != "" {
		t.Fatalf("WindowsHome = %q", env.WindowsHome)
	}
}

func TestEnvironmentOnPlainLinuxIsEmpty(t *testing.T) {
	plain := machine{files: map[string]string{"/proc/sys/kernel/osrelease": "6.8.0-generic"}}
	a, rec := adapterOn(plain, 1000, true)
	if env := a.Environment(context.Background()); env.Kind != "" || len(rec.calls) != 0 {
		t.Fatalf("env = %+v, calls = %v", env, rec.calls)
	}
}

// A desktop started by a system service (xrdp, TigerVNC) has no WSL variables and no Windows
// folders in PATH. The app must still find the distro name, or root falls back to sudo.
func TestDetectWSLWithoutDistroVariable(t *testing.T) {
	m := wsl2Machine()
	m.env = map[string]string{"DISPLAY": ":10.0"}
	m.onPath = nil
	m.exists["/mnt/c/Windows/System32/wsl.exe"] = true
	for in, want := range map[string]string{
		`\\wsl.localhost\Ubuntu-26.04\` + "\n": "Ubuntu-26.04",
		`\\wsl$\Debian\`:                       "Debian",
		`C:\`:                                  "",
		"":                                     "",
	} {
		p := m.probe()
		p.RootPath = func() (string, error) { return in, nil }
		if w := DetectWSL(p); w.Distro != want || !w.Interop {
			t.Errorf("wslpath %q: distro %q interop %v, want %q", in, w.Distro, w.Interop, want)
		}
	}
	// WSL_DISTRO_NAME still wins, and wslpath is not asked then.
	p := wsl2Machine().probe()
	p.RootPath = func() (string, error) { t.Error("wslpath asked although WSL_DISTRO_NAME is set"); return "", nil }
	if w := DetectWSL(p); w.Distro != "Ubuntu-26.04" {
		t.Errorf("distro %q", w.Distro)
	}
}
