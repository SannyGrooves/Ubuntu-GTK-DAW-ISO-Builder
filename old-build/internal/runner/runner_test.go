package runner

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"isobuilder/internal/host"
	"isobuilder/internal/host/hosttest"
	"isobuilder/internal/logging"
)

const tok = "ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func TestDetectEnginePrefersPodman(t *testing.T) {
	f := hosttest.New().
		On("podman --version", hosttest.Response{Stdout: "podman version 5.6.0\n"}).
		On("docker --version", hosttest.Response{Stdout: "Docker version 28\n"})
	e, v, err := DetectEngine(context.Background(), f)
	if err != nil || e != Podman || !strings.Contains(v, "5.6.0") {
		t.Fatalf("got %v %q %v", e, v, err)
	}
	f2 := hosttest.New().On("docker --version", hosttest.Response{Stdout: "Docker version 28\n"})
	if e, _, err := DetectEngine(context.Background(), f2); err != nil || e != Docker {
		t.Fatalf("fallback: %v %v", e, err)
	}
	if _, _, err := DetectEngine(context.Background(), hosttest.New()); err == nil {
		t.Fatal("expected error with no engine")
	}
}

func TestExecStreamsRedactedOutputAndReportsFailure(t *testing.T) {
	f := hosttest.New().
		On("echo ok", hosttest.Response{Stdout: "line1 " + tok + "\nline2\n"}).
		On("podman build *", hosttest.Response{Stderr: "boom with " + tok + "\n", Code: 125})
	var log bytes.Buffer
	r := &Runner{Host: f, Engine: Podman, Redactor: logging.NewRedactor(), Log: &log,
		Now: func() time.Time { return time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC) }}
	if err := r.Exec(context.Background(), "hello", host.Command{Args: []string{"echo", "ok"}}); err != nil {
		t.Fatal(err)
	}
	err := r.Container(context.Background(), "image", "/w", "build", "-t", "x", ".")
	var se *StepError
	if !errors.As(err, &se) || se.Code != 125 || !errors.Is(err, host.ErrNonZero) {
		t.Fatalf("want StepError 125, got %v", err)
	}
	if strings.Contains(se.Tail, "ghp_") || strings.Contains(log.String(), "ghp_") {
		t.Fatalf("token leaked:\n%s\n%s", se.Tail, log.String())
	}
	for _, want := range []string{"[hello] line1 [REDACTED]", "[hello] line2", "[image] boom with", "[image] == exit 125", "2026-12-13T00:00:00Z [hello] == ok"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("log missing %q:\n%s", want, log.String())
		}
	}
}

func TestExecHonoursCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := &Runner{Host: hosttest.New().On("sleep 9", hosttest.Response{}), Redactor: logging.NewRedactor()}
	if err := r.Exec(ctx, "s", host.Command{Args: []string{"sleep", "9"}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}
