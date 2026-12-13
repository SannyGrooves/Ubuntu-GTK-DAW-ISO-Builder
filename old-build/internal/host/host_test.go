package host_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"isobuilder/internal/host"
	"isobuilder/internal/host/hosttest"
	"isobuilder/internal/host/linuxnative"
	"isobuilder/internal/host/wsl2"
)

// The contract tests run against every adapter we can construct without a real distro.
func adapters(t *testing.T) map[string]host.Adapter {
	fake := hosttest.New()
	fake.On("sh -c printf %s \"$HOME\"", hosttest.Response{Stdout: "/home/test"})
	fake.On("echo hi", hosttest.Response{Stdout: "hi\n"})
	fake.On("false", hosttest.Response{Code: 1, Stderr: "nope"})

	w := wsl2.New("Ubuntu")
	w.Exec = func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
		// Delegate the part after --exec to the fake, so the wsl2 argument handling is exercised.
		for i, a := range args {
			if a == "--exec" {
				rest := args[i+1:]
				if len(rest) > 0 && rest[0] == "env" {
					j := 1
					for j < len(rest) && strings.Contains(rest[j], "=") {
						j++
					}
					rest = rest[j:]
				}
				return fake.Run(ctx, host.Command{Args: rest, Stdin: stdin, Stdout: stdout, Stderr: stderr})
			}
		}
		return -1, errors.New("no --exec")
	}
	return map[string]host.Adapter{"fake": fake, "wsl2": w}
}

func TestAdapterContract(t *testing.T) {
	for name, a := range adapters(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			out, err := host.Output(ctx, a, "echo", "hi")
			if err != nil || out != "hi" {
				t.Fatalf("Output = %q, %v", out, err)
			}
			_, err = host.Output(ctx, a, "false")
			var ee *host.ExitError
			if !errors.As(err, &ee) || ee.Code != 1 || !errors.Is(err, host.ErrNonZero) {
				t.Fatalf("want ExitError code 1, got %v", err)
			}
			wd, err := a.WorkDir(ctx)
			if err != nil || !strings.HasPrefix(wd, "/home/test") || strings.HasPrefix(wd, "/mnt/") {
				t.Fatalf("WorkDir = %q, %v", wd, err)
			}
			if _, err := a.Run(ctx, host.Command{}); err == nil && name != "fake" {
				t.Fatalf("empty command should fail")
			}
		})
	}
}

func TestLinuxNativeRejectsRelativePaths(t *testing.T) {
	a := linuxnative.New()
	if _, err := a.ToLinuxPath("relative/x"); err == nil {
		t.Fatal("expected error")
	}
	p, err := a.ToLinuxPath("/a/b/../c")
	if err != nil || p != "/a/c" {
		t.Fatalf("got %q %v", p, err)
	}
	wd, err := (&linuxnative.Adapter{Base: "/var/tmp/x"}).WorkDir(context.Background())
	if err != nil || wd != "/var/tmp/x/isobuilder/work" {
		t.Fatalf("WorkDir = %q %v", wd, err)
	}
}

func TestExitErrorMessageIsBounded(t *testing.T) {
	e := &host.ExitError{Args: []string{"x"}, Code: 3, Stderr: strings.Repeat("a", 1000)}
	if len(e.Error()) > 450 {
		t.Fatalf("message too long: %d", len(e.Error()))
	}
	var buf bytes.Buffer
	buf.WriteString(e.Error())
	if !strings.Contains(buf.String(), "exit 3") {
		t.Fatal("missing exit code")
	}
}
