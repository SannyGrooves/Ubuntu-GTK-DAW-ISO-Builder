// Package hosttest provides a scripted fake host.Adapter for tests on both CI hosts.
package hosttest

import (
	"context"
	"fmt"
	"io"
	"path"
	"strings"
	"sync"

	"isobuilder/internal/host"
)

// Response is what the fake returns for a command.
type Response struct {
	Stdout string
	Stderr string
	Code   int
	Err    error
	// Func, when set, is called instead and may write to the command's writers.
	Func func(cmd host.Command) (int, error)
}

// Fake is a host.Adapter whose commands are answered from a table.
// Keys are the space-joined argument list; a key ending in "*" matches by prefix.
type Fake struct {
	mu        sync.Mutex
	Responses map[string]Response
	Calls     []host.Command
	Work      string
	Caps      host.Capabilities
	// Default answers unknown commands; zero value means exit 127.
	Default *Response
}

// New returns an empty fake with work dir /home/test/.cache/isobuilder/work.
func New() *Fake {
	return &Fake{Responses: map[string]Response{}, Work: "/home/test/.cache/isobuilder/work"}
}

// On registers a response.
func (f *Fake) On(cmdline string, r Response) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Responses[cmdline] = r
	return f
}

// Name implements host.Adapter.
func (f *Fake) Name() string { return "fake" }

// Run implements host.Adapter.
func (f *Fake) Run(ctx context.Context, cmd host.Command) (int, error) {
	f.mu.Lock()
	f.Calls = append(f.Calls, cmd)
	key := strings.Join(cmd.Args, " ")
	r, ok := f.Responses[key]
	if !ok {
		best := ""
		for k, v := range f.Responses {
			if strings.HasSuffix(k, "*") && strings.HasPrefix(key, strings.TrimSuffix(k, "*")) && len(k) > len(best) {
				best, r, ok = k, v, true
			}
		}
	}
	if !ok && f.Default != nil {
		r, ok = *f.Default, true
	}
	f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return -1, err
	}
	if !ok {
		if cmd.Stderr != nil {
			fmt.Fprintf(cmd.Stderr, "fake: no response for %q\n", key)
		}
		return 127, nil
	}
	if r.Func != nil {
		return r.Func(cmd)
	}
	if cmd.Stdout != nil {
		io.WriteString(cmd.Stdout, r.Stdout)
	}
	if cmd.Stderr != nil {
		io.WriteString(cmd.Stderr, r.Stderr)
	}
	return r.Code, r.Err
}

// CommandLines returns every call as a joined string.
func (f *Fake) CommandLines() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.Calls))
	for i, c := range f.Calls {
		out[i] = strings.Join(c.Args, " ")
	}
	return out
}

// ToLinuxPath returns p unchanged when absolute.
func (f *Fake) ToLinuxPath(p string) (string, error) {
	// Windows absolute paths map like WSL does (C:\x -> /mnt/c/x), so tests run on both hosts.
	if len(p) >= 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') {
		p = "/mnt/" + strings.ToLower(p[:1]) + "/" + strings.ReplaceAll(p[3:], "\\", "/")
	}
	if !strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("fake: not absolute: %q", p)
	}
	return path.Clean(p), nil
}

// ToHostPath returns p unchanged.
func (f *Fake) ToHostPath(p string) (string, error) { return p, nil }

// WorkDir implements host.Adapter.
func (f *Fake) WorkDir(context.Context) (string, error) { return f.Work, nil }

// CopyIn records a cp call.
func (f *Fake) CopyIn(ctx context.Context, h, l string) error {
	return host.Check(ctx, f, "cp", "-a", h, l)
}

// CopyOut records a cp call.
func (f *Fake) CopyOut(ctx context.Context, l, h string) error {
	return host.Check(ctx, f, "cp", l, h)
}

// Capabilities implements host.Adapter.
func (f *Fake) Capabilities(context.Context) (host.Capabilities, error) { return f.Caps, nil }

var _ host.Adapter = (*Fake)(nil)
