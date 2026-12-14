// Package linuxnative implements the LinuxNative host adapter (brief section 4): the app and
// the build run on the same Linux machine, so paths are identical and commands run directly.
package linuxnative

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"isobuilder/internal/host"
)

// Adapter runs commands on the local Linux host.
type Adapter struct {
	// Base overrides the work directory root (default: $XDG_CACHE_HOME or ~/.cache).
	Base string
}

// New returns a LinuxNative adapter.
func New() *Adapter { return &Adapter{} }

// Name implements host.Adapter.
func (a *Adapter) Name() string { return "linux-native" }

// Run implements host.Adapter.
func (a *Adapter) Run(ctx context.Context, cmd host.Command) (int, error) {
	if len(cmd.Args) == 0 {
		return -1, errors.New("linuxnative: empty command")
	}
	args := cmd.Args
	if cmd.Root && os.Geteuid() != 0 {
		// Ask for root once (sudo caches the credential) and say why in the prompt (section 4).
		pre := []string{"sudo", "-p", "ISO Builder needs root for chroot and mounts. Password for %u: ", "--"}
		if len(cmd.Env) > 0 {
			pre = append(pre, "env")
			pre = append(pre, cmd.Env...)
			cmd.Env = nil
		}
		args = append(pre, args...)
	}
	return host.RunLocal(ctx, args[0], args[1:], cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr)
}

// ToLinuxPath returns the cleaned absolute path.
func (a *Adapter) ToLinuxPath(p string) (string, error) { return absLinux(p) }

// ToHostPath returns the cleaned absolute path.
func (a *Adapter) ToHostPath(p string) (string, error) { return absLinux(p) }

func absLinux(p string) (string, error) {
	if !strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("linuxnative: %q is not an absolute path", p)
	}
	return path.Clean(p), nil
}

// WorkDir returns <cache>/isobuilder/work.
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
	return path.Join(base, "isobuilder", "work"), nil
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

// Capabilities checks /dev/kvm.
func (a *Adapter) Capabilities(ctx context.Context) (host.Capabilities, error) {
	code, err := a.Run(ctx, host.Command{Args: []string{"test", "-w", "/dev/kvm"}})
	if err != nil {
		return host.Capabilities{}, err
	}
	if code == 0 {
		return host.Capabilities{KVM: true}, nil
	}
	return host.Capabilities{KVMDetail: "/dev/kvm is missing or your user cannot write it (add yourself to the kvm group)"}, nil
}
