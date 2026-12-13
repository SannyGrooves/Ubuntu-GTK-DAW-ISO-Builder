// Package wsl2 implements the WindowsWSL2 host adapter (brief section 4, S22).
// The UI runs on Windows; every build command runs inside a WSL2 distro through wsl.exe.
// The work directory is always on the distro's ext4 file system, never under the automount
// root (/mnt/c): NTFS is slow there and loses permissions and symlinks.
package wsl2

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"
	"unicode/utf16"

	"isobuilder/internal/host"
)

// ExecFunc runs wsl.exe. Tests replace it.
type ExecFunc func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) (int, error)

// Adapter runs commands in one WSL2 distro.
type Adapter struct {
	Distro        string
	AutomountRoot string // default "/mnt"
	Exe           string // default "wsl.exe"
	Exec          ExecFunc
	workDir       string
}

// New returns an adapter for distro.
func New(distro string) *Adapter {
	a := &Adapter{Distro: distro, AutomountRoot: "/mnt", Exe: "wsl.exe"}
	a.Exec = a.localExec
	return a
}

func (a *Adapter) localExec(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	// WSL_UTF8=1 makes wsl.exe print its own messages in UTF-8 instead of UTF-16 (S22).
	code, err := host.RunLocal(ctx, a.Exe, args, "", []string{"WSL_UTF8=1"}, stdin, stdout, stderr)
	// Windows exit codes are unsigned 32-bit; wsl.exe reports its own failures as 0xFFFFFFFF.
	return int(int32(uint32(code))), err
}

// Name implements host.Adapter.
func (a *Adapter) Name() string { return "windows-wsl2" }

// CommandArgs builds the wsl.exe argument list for a command. Exported for tests.
func (a *Adapter) CommandArgs(cmd host.Command) []string {
	args := []string{"-d", a.Distro}
	if cmd.Root {
		args = append(args, "-u", "root")
	}
	if cmd.Dir != "" {
		args = append(args, "--cd", cmd.Dir)
	}
	args = append(args, "--exec")
	if len(cmd.Env) > 0 {
		// wsl.exe does not forward the Windows environment; set variables with env(1).
		args = append(args, "env")
		args = append(args, cmd.Env...)
	}
	return append(args, cmd.Args...)
}

// Run implements host.Adapter.
func (a *Adapter) Run(ctx context.Context, cmd host.Command) (int, error) {
	if len(cmd.Args) == 0 {
		return -1, errors.New("wsl2: empty command")
	}
	return a.Exec(ctx, a.CommandArgs(cmd), cmd.Stdin, orDiscard(cmd.Stdout), orDiscard(cmd.Stderr))
}

var drivePath = regexp.MustCompile(`^([A-Za-z]):(?:[\\/](.*))?$`)
var uncWSL = regexp.MustCompile(`^(?i)\\\\wsl(?:\.localhost|\$)\\([^\\]+)(\\.*)?$`)

// ToLinuxPath converts C:\a\b to /mnt/c/a/b and \\wsl.localhost\<distro>\x to /x.
func (a *Adapter) ToLinuxPath(hostPath string) (string, error) {
	if m := drivePath.FindStringSubmatch(hostPath); m != nil {
		rest := strings.ReplaceAll(m[2], `\`, "/")
		p := path.Join(a.automount(), strings.ToLower(m[1]), rest)
		return p, nil
	}
	if m := uncWSL.FindStringSubmatch(hostPath); m != nil {
		if !strings.EqualFold(m[1], a.Distro) {
			return "", fmt.Errorf("wsl2: %q belongs to distro %q, not %q", hostPath, m[1], a.Distro)
		}
		rest := strings.ReplaceAll(m[2], `\`, "/")
		if rest == "" {
			rest = "/"
		}
		return path.Clean(rest), nil
	}
	return "", fmt.Errorf("wsl2: cannot convert %q: use an absolute drive path such as C:\\Users\\name\\folder", hostPath)
}

// ToHostPath converts /mnt/c/a to C:\a and other Linux paths to \\wsl.localhost\<distro>\...
func (a *Adapter) ToHostPath(linuxPath string) (string, error) {
	if !strings.HasPrefix(linuxPath, "/") {
		return "", fmt.Errorf("wsl2: %q is not an absolute Linux path", linuxPath)
	}
	clean := path.Clean(linuxPath)
	root := a.automount() + "/"
	if strings.HasPrefix(clean, root) {
		rest := strings.TrimPrefix(clean, root)
		drive, tail, _ := strings.Cut(rest, "/")
		if len(drive) == 1 {
			p := strings.ToUpper(drive) + `:\` + strings.ReplaceAll(tail, "/", `\`)
			return p, nil
		}
	}
	return `\\wsl.localhost\` + a.Distro + strings.ReplaceAll(clean, "/", `\`), nil
}

// IsOnWindowsDrive reports whether a Linux path is under the automount root (NTFS).
func (a *Adapter) IsOnWindowsDrive(linuxPath string) bool {
	clean := path.Clean(linuxPath)
	return clean == a.automount() || strings.HasPrefix(clean, a.automount()+"/")
}

// WorkDir returns $HOME/.cache/isobuilder/work inside the distro and refuses NTFS locations.
func (a *Adapter) WorkDir(ctx context.Context) (string, error) {
	if a.workDir != "" {
		return a.workDir, nil
	}
	home, err := host.Output(ctx, a, "sh", "-c", `printf %s "$HOME"`)
	if err != nil {
		return "", fmt.Errorf("wsl2: reading $HOME: %w", err)
	}
	if home == "" || !strings.HasPrefix(home, "/") {
		return "", fmt.Errorf("wsl2: unexpected $HOME %q", home)
	}
	wd := path.Join(home, ".cache", "isobuilder", "work")
	if a.IsOnWindowsDrive(wd) {
		return "", fmt.Errorf("wsl2: work directory %s is on a Windows drive; it must be on the Linux file system", wd)
	}
	a.workDir = wd
	return wd, nil
}

// CopyIn copies a Windows file or folder into the distro with cp -a.
func (a *Adapter) CopyIn(ctx context.Context, hostPath, linuxPath string) error {
	src, err := a.ToLinuxPath(hostPath)
	if err != nil {
		return err
	}
	if err := host.Check(ctx, a, "mkdir", "-p", path.Dir(linuxPath)); err != nil {
		return err
	}
	return host.Check(ctx, a, "cp", "-a", src, linuxPath)
}

// CopyOut copies one file from the distro to Windows. Only results leave the distro.
func (a *Adapter) CopyOut(ctx context.Context, linuxPath, hostPath string) error {
	dst, err := a.ToLinuxPath(hostPath)
	if err != nil {
		return err
	}
	if err := host.Check(ctx, a, "mkdir", "-p", path.Dir(dst)); err != nil {
		return err
	}
	return host.Check(ctx, a, "cp", linuxPath, dst)
}

// Capabilities reports whether /dev/kvm is usable inside the distro.
func (a *Adapter) Capabilities(ctx context.Context) (host.Capabilities, error) {
	code, err := a.Run(ctx, host.Command{Args: []string{"test", "-w", "/dev/kvm"}})
	if err != nil {
		return host.Capabilities{}, err
	}
	if code == 0 {
		return host.Capabilities{KVM: true}, nil
	}
	return host.Capabilities{KVMDetail: "/dev/kvm is missing or not writable in the WSL2 distro (nested virtualization off?)"}, nil
}

func (a *Adapter) automount() string {
	if a.AutomountRoot == "" {
		return "/mnt"
	}
	return strings.TrimSuffix(a.AutomountRoot, "/")
}

func orDiscard(w io.Writer) io.Writer {
	if w == nil {
		return io.Discard
	}
	return w
}

// Distro is one row of `wsl.exe -l -v`.
type Distro struct {
	Name    string
	State   string
	Version int
	Default bool
}

// ListDistros runs `wsl.exe -l -v` and parses it.
func ListDistros(ctx context.Context, exec ExecFunc) ([]Distro, error) {
	var out, errb bytes.Buffer
	code, err := exec(ctx, []string{"-l", "-v"}, nil, &out, &errb)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("wsl.exe -l -v: exit %d: %s", code, strings.TrimSpace(DecodeOutput(errb.Bytes())+" "+DecodeOutput(out.Bytes())))
	}
	return ParseDistroList(DecodeOutput(out.Bytes())), nil
}

// ParseDistroList parses `wsl.exe -l -v` output. The header is localized, so it is skipped by
// position; each row is "[*] NAME STATE VERSION".
func ParseDistroList(s string) []Distro {
	var res []Distro
	lines := strings.Split(strings.ReplaceAll(s, "\r", ""), "\n")
	for i, ln := range lines {
		if i == 0 || strings.TrimSpace(ln) == "" {
			continue
		}
		def := false
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "*") {
			def = true
			t = strings.TrimSpace(t[1:])
		}
		f := strings.Fields(t)
		if len(f) < 3 {
			continue
		}
		v := 0
		fmt.Sscanf(f[len(f)-1], "%d", &v)
		res = append(res, Distro{
			Name:    strings.Join(f[:len(f)-2], " "),
			State:   f[len(f)-2],
			Version: v,
			Default: def,
		})
	}
	return res
}

// DecodeOutput decodes wsl.exe output, which is UTF-16LE unless WSL_UTF8=1 took effect.
func DecodeOutput(b []byte) string {
	if len(b) >= 2 && (bytes.HasPrefix(b, []byte{0xFF, 0xFE}) || looksUTF16LE(b)) {
		if bytes.HasPrefix(b, []byte{0xFF, 0xFE}) {
			b = b[2:]
		}
		if len(b)%2 == 1 {
			b = b[:len(b)-1]
		}
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
		}
		return string(utf16.Decode(u))
	}
	return string(b)
}

func looksUTF16LE(b []byte) bool {
	n := len(b)
	if n > 64 {
		n = 64
	}
	zeros := 0
	for i := 1; i < n; i += 2 {
		if b[i] == 0 {
			zeros++
		}
	}
	return n >= 4 && zeros*2 >= n/2
}
