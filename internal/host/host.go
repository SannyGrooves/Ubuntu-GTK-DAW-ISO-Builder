// Package host defines the HostAdapter contract (brief section 4): one shared engine, two thin
// adapters. Every command the engine runs goes through an Adapter, so the engine never knows
// whether it talks to a WSL2 distro or to the Linux host it runs on.
package host

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
)

// Command is one process to run in the Linux build environment.
type Command struct {
	Args   []string  // program and arguments; Args[0] is looked up on the Linux PATH
	Dir    string    // Linux working directory; empty means the adapter's default
	Env    []string  // extra KEY=VALUE pairs for this command only
	Stdin  io.Reader // optional
	Stdout io.Writer // optional; nil discards
	Stderr io.Writer // optional; nil discards
	// Root runs the command as root: through sudo on a Linux host, as the distro's root user
	// on WSL2 (wsl.exe -u root). Only engine scripts ask for it (U3).
	Root bool
}

// Capabilities describes what the build environment can do.
type Capabilities struct {
	KVM       bool   // /dev/kvm is writable
	KVMDetail string // human-readable reason when KVM is false
}

// Adapter is implemented by WindowsWSL2 and LinuxNative.
type Adapter interface {
	// Name is "windows-wsl2" or "linux-native".
	Name() string
	// Run runs cmd and returns its exit code. err is non-nil only if the command could not be
	// started, or the context ended; a non-zero exit is reported through the code alone.
	Run(ctx context.Context, cmd Command) (int, error)
	// ToLinuxPath converts a host path to the path the build environment sees.
	ToLinuxPath(hostPath string) (string, error)
	// ToHostPath converts a build-environment path to a host path.
	ToHostPath(linuxPath string) (string, error)
	// WorkDir is the Linux work directory. It is always on the Linux file system.
	WorkDir(ctx context.Context) (string, error)
	// CopyIn copies a host file or directory into the build environment.
	CopyIn(ctx context.Context, hostPath, linuxPath string) error
	// CopyOut copies a build-environment file to the host.
	CopyOut(ctx context.Context, linuxPath, hostPath string) error
	// Capabilities probes KVM and similar features.
	Capabilities(ctx context.Context) (Capabilities, error)
}

// ErrNonZero is returned by Output and Check when a command exits non-zero.
var ErrNonZero = errors.New("command exited non-zero")

// ExitError carries the exit code and stderr of a failed command.
type ExitError struct {
	Args   []string
	Code   int
	Stderr string
}

func (e *ExitError) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if len(msg) > 400 {
		// Keep the end (where tools put the cause), starting at a word boundary.
		msg = msg[len(msg)-400:]
		if i := strings.IndexAny(msg, " \n"); i >= 0 && i < 60 {
			msg = msg[i+1:]
		}
		msg = "…" + msg
	}
	return strings.Join(e.Args, " ") + ": exit " + itoa(e.Code) + ": " + msg
}

func (e *ExitError) Unwrap() error { return ErrNonZero }

// Output runs args and returns trimmed stdout. A non-zero exit returns *ExitError.
func Output(ctx context.Context, a Adapter, args ...string) (string, error) {
	var out, errb bytes.Buffer
	code, err := a.Run(ctx, Command{Args: args, Stdout: &out, Stderr: &errb})
	if err != nil {
		return "", err
	}
	if code != 0 {
		msg := errb.String()
		if strings.TrimSpace(msg) == "" {
			msg = out.String() // some tools, wsl.exe among them, print errors on stdout
		}
		return strings.TrimSpace(out.String()), &ExitError{Args: args, Code: code, Stderr: msg}
	}
	return strings.TrimSpace(out.String()), nil
}

// Check runs args and returns *ExitError on a non-zero exit.
func Check(ctx context.Context, a Adapter, args ...string) error {
	_, err := Output(ctx, a, args...)
	return err
}

// RunLocal runs a process on the machine this program runs on and returns its exit code.
// Adapters use it; the engine never calls it directly.
func RunLocal(ctx context.Context, name string, args []string, dir string, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	c := exec.CommandContext(ctx, name, args...)
	c.Dir = dir
	if len(env) > 0 {
		c.Env = append(c.Environ(), env...)
	}
	c.Stdin = stdin
	c.Stdout = stdout
	c.Stderr = stderr
	err := c.Run()
	if err == nil {
		return 0, nil
	}
	if ctx.Err() != nil {
		return -1, ctx.Err()
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), nil
	}
	return -1, err
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
