// Package linuxnative implements the LinuxNative host adapter (brief section 4): the app and
// the build run on the same Linux machine, so paths are identical and commands run directly.
//
// When that machine is a WSL2 distro (the app runs under WSLg) the adapter adds three things,
// all in wsl.go and below: root comes from `wsl.exe -u root` instead of a sudo prompt that a
// GUI cannot show, Windows paths typed by the user are converted, and the preflight gets the
// WSL facts it needs. Nothing else changes; WSL2 here is still the Linux host, not a third one.
package linuxnative

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"strings"
	"sync"

	"isobuilder/internal/host"
)

// Adapter runs commands on the local Linux host.
type Adapter struct {
	// Base overrides the work directory root (default: $XDG_CACHE_HOME or ~/.cache).
	Base string

	// The fields below exist for tests; the zero value uses the real machine.
	Probe    *Probe
	RunProc  func(ctx context.Context, name string, args []string, dir string, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error)
	Euid     func() int
	Terminal func() bool

	mu         sync.Mutex
	wsl        *WSL
	rootID     string
	rootDetail string
	winHome    string
	homeKnown  bool
}

// New returns a LinuxNative adapter.
func New() *Adapter { return &Adapter{} }

// Name implements host.Adapter.
func (a *Adapter) Name() string { return "linux-native" }

// WSL returns what the machine is, detected once.
func (a *Adapter) WSL() WSL {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.wsl == nil {
		p := OSProbe()
		if a.Probe != nil {
			p = *a.Probe
		}
		w := DetectWSL(p)
		a.wsl = &w
	}
	return *a.wsl
}

func (a *Adapter) run(ctx context.Context, name string, args []string, dir string, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	if a.RunProc != nil {
		return a.RunProc(ctx, name, args, dir, env, stdin, stdout, stderr)
	}
	return host.RunLocal(ctx, name, args, dir, env, stdin, stdout, stderr)
}

func (a *Adapter) euid() int {
	if a.Euid != nil {
		return a.Euid()
	}
	return os.Geteuid()
}

func (a *Adapter) terminal() bool {
	if a.Terminal != nil {
		return a.Terminal()
	}
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func (a *Adapter) lookPath(name string) (string, error) {
	if a.Probe != nil && a.Probe.LookPath != nil {
		return a.Probe.LookPath(name)
	}
	return exec.LookPath(name)
}

func (a *Adapter) isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// RootMethod implements host.Elevator. The choice is made once per adapter:
//
//	root         the app already runs as root: commands run as they are.
//	wsl-interop  inside WSL2: wsl.exe -d <distro> -u root. No password and no terminal, which
//	             is what a GUI under WSLg needs. It is also what the Windows host's adapter
//	             does, so the trust is the same: whoever can run wsl.exe owns the distro.
//	sudo         everywhere else: sudo, asking once in the terminal (brief section 4).
func (a *Adapter) RootMethod(ctx context.Context) (string, string) {
	w := a.WSL()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.rootID != "" {
		return a.rootID, a.rootDetail
	}
	switch {
	case a.euid() == 0:
		a.rootID, a.rootDetail = "root", "running as root"
	case w.Active && w.Version == 2 && w.Interop && w.Distro != "":
		a.rootID, a.rootDetail = "wsl-interop", fmt.Sprintf("wsl.exe -d %s -u root (no password needed)", w.Distro)
	case a.terminal():
		a.rootID, a.rootDetail = "sudo", "sudo, asks for your password in this terminal"
	default:
		a.rootID, a.rootDetail = "sudo", "sudo, but there is no terminal to type a password in: needs passwordless sudo"
	}
	return a.rootID, a.rootDetail
}

// Run implements host.Adapter.
func (a *Adapter) Run(ctx context.Context, cmd host.Command) (int, error) {
	if len(cmd.Args) == 0 {
		return -1, errors.New("linuxnative: empty command")
	}
	args := cmd.Args
	if cmd.Root && a.euid() != 0 {
		if id, _ := a.RootMethod(ctx); id == "wsl-interop" {
			return a.runWSLRoot(ctx, cmd)
		}
		// Ask for root once (sudo caches the credential) and say why in the prompt (section 4).
		pre := []string{"sudo", "-p", "ISO Builder needs root for chroot and mounts. Password for %u: "}
		if !a.terminal() {
			pre = append(pre, "-n") // no terminal to type in: fail at once instead of waiting for a password
		}
		pre = append(pre, "--")
		if len(cmd.Env) > 0 {
			pre = append(pre, "env")
			pre = append(pre, cmd.Env...)
			cmd.Env = nil
		}
		args = append(pre, args...)
	}
	return a.run(ctx, args[0], args[1:], cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr)
}

// WSLRootArgs builds the wsl.exe argument list that runs cmd as root in this distro. It is the
// same shape the Windows host's adapter uses. Exported for tests.
func (a *Adapter) WSLRootArgs(cmd host.Command) []string {
	w := a.WSL()
	args := []string{"-d", w.Distro, "-u", "root"}
	if cmd.Dir != "" {
		args = append(args, "--cd", cmd.Dir)
	}
	args = append(args, "--exec")
	if len(cmd.Env) > 0 {
		// wsl.exe does not forward the caller's environment; set variables with env(1).
		args = append(args, "env")
		args = append(args, cmd.Env...)
	}
	return append(args, cmd.Args...)
}

func (a *Adapter) runWSLRoot(ctx context.Context, cmd host.Command) (int, error) {
	w := a.WSL()
	// WSL_UTF8=1 makes wsl.exe print its own messages in UTF-8 instead of UTF-16. Windows
	// programs started from Linux only see variables named in WSLENV, so name it there too.
	wslenv := os.Getenv("WSLENV")
	if wslenv != "" {
		wslenv += ":"
	}
	env := []string{"WSL_UTF8=1", "WSLENV=" + wslenv + "WSL_UTF8"}
	// wsl.exe copes with a Linux working directory, but start it on a Windows drive anyway:
	// it avoids the "UNC path not supported" notices some Windows programs print.
	dir := ""
	if c := w.Automount + "/c"; a.isDir(c) {
		dir = c
	}
	return a.run(ctx, w.WSLExe, a.WSLRootArgs(cmd), dir, env, cmd.Stdin, cmd.Stdout, cmd.Stderr)
}

// ToLinuxPath returns the cleaned absolute path. Inside WSL a Windows path (C:\x) is converted.
func (a *Adapter) ToLinuxPath(p string) (string, error) {
	if w := a.WSL(); w.Active && IsWindowsPath(p) {
		return w.FromWindows(p)
	}
	return absLinux(p)
}

// ToHostPath returns the cleaned absolute path. The app and the build share one file system,
// so this stays a Linux path even inside WSL; use WSL.ToWindows to show a Windows path.
func (a *Adapter) ToHostPath(p string) (string, error) { return absLinux(p) }

func absLinux(p string) (string, error) {
	if !strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("linuxnative: %q is not an absolute path", p)
	}
	return path.Clean(p), nil
}

// WorkDir returns <cache>/isobuilder/work. Inside WSL it refuses a Windows drive: NTFS through
// 9P is slow and loses permissions, symlinks and device nodes the build needs.
func (a *Adapter) WorkDir(ctx context.Context) (string, error) {
	base := a.Base
	if base == "" {
		if x := os.Getenv("XDG_CACHE_HOME"); strings.HasPrefix(x, "/") {
			base = x
		} else {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = path.Join(home, ".cache")
		}
	}
	wd := path.Join(base, "isobuilder", "work")
	if w := a.WSL(); w.OnWindowsDrive(wd) {
		return "", fmt.Errorf("linuxnative: work directory %s is on a Windows drive; it must be on the Linux file system (unset XDG_CACHE_HOME or point it into your Linux home)", wd)
	}
	return wd, nil
}

// CopyIn copies with cp -a, which keeps modes, symlinks and timestamps.
func (a *Adapter) CopyIn(ctx context.Context, hostPath, linuxPath string) error {
	if err := host.Check(ctx, a, "mkdir", "-p", path.Dir(linuxPath)); err != nil {
		return err
	}
	return host.Check(ctx, a, "cp", "-a", hostPath, linuxPath)
}

// CopyOut copies one file.
func (a *Adapter) CopyOut(ctx context.Context, linuxPath, hostPath string) error {
	if err := host.Check(ctx, a, "mkdir", "-p", path.Dir(hostPath)); err != nil {
		return err
	}
	return host.Check(ctx, a, "cp", linuxPath, hostPath)
}

// Capabilities checks /dev/kvm. The boot test runs as root, so when root is available without
// a prompt the probe runs as root too: a user outside the kvm group would otherwise get a
// false "no KVM" although the build can use it.
func (a *Adapter) Capabilities(ctx context.Context) (host.Capabilities, error) {
	id, _ := a.RootMethod(ctx)
	asRoot := id == "root" || id == "wsl-interop"
	code, err := a.Run(ctx, host.Command{Args: []string{"test", "-w", "/dev/kvm"}, Root: asRoot})
	if err != nil {
		return host.Capabilities{}, err
	}
	if code == 0 {
		return host.Capabilities{KVM: true}, nil
	}
	if a.WSL().Active {
		return host.Capabilities{KVMDetail: "/dev/kvm is missing in this WSL2 distro: turn on nested virtualization ([wsl2] nestedVirtualization=true in %UserProfile%\\.wslconfig, then run wsl --shutdown)"}, nil
	}
	return host.Capabilities{KVMDetail: "/dev/kvm is missing or your user cannot write it (add yourself to the kvm group)"}, nil
}

var (
	_ host.Adapter  = (*Adapter)(nil)
	_ host.Elevator = (*Adapter)(nil)
)
