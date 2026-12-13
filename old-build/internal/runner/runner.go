// Package runner runs build-environment commands through a host.Adapter, streaming their output
// into a redacted log, and wraps the container engine (Podman preferred, Docker fallback).
package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"isobuilder/internal/host"
	"isobuilder/internal/logging"
)

// Engine is a container engine CLI.
type Engine string

const (
	Podman Engine = "podman"
	Docker Engine = "docker"
)

// DetectEngine prefers Podman (rootless, S23) and falls back to Docker.
func DetectEngine(ctx context.Context, a host.Adapter) (Engine, string, error) {
	for _, e := range []Engine{Podman, Docker} {
		out, err := host.Output(ctx, a, string(e), "--version")
		if err == nil && out != "" {
			return e, out, nil
		}
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
	}
	return "", "", errors.New("neither podman nor docker was found in the build environment")
}

// Runner executes steps and keeps a redacted transcript.
type Runner struct {
	Host     host.Adapter
	Engine   Engine
	Redactor *logging.Redactor
	// Log receives every output line, prefixed with the step name. Nil discards.
	Log io.Writer
	// Now is replaced in tests.
	Now func() time.Time

	mu sync.Mutex
}

// StepError is returned when a step exits non-zero.
type StepError struct {
	Step string
	Code int
	Tail string // last lines of output, redacted
}

func (e *StepError) Error() string {
	return fmt.Sprintf("step %q failed with exit code %d\n%s", e.Step, e.Code, e.Tail)
}

func (e *StepError) Unwrap() error { return host.ErrNonZero }

// Exec runs cmd as the named step. Output goes to the log; the last 40 lines are kept for errors.
func (r *Runner) Exec(ctx context.Context, step string, cmd host.Command) error {
	tail := newTailBuffer(40)
	var sink io.Writer = tail
	if r.Log != nil {
		sink = io.MultiWriter(tail, &prefixWriter{w: r.Log, prefix: "[" + step + "] ", mu: &r.mu})
	}
	lw := logging.NewLineWriter(sink, r.Redactor)
	if cmd.Stdout == nil {
		cmd.Stdout = lw
	} else {
		cmd.Stdout = io.MultiWriter(cmd.Stdout, lw)
	}
	if cmd.Stderr == nil {
		cmd.Stderr = lw
	} else {
		cmd.Stderr = io.MultiWriter(cmd.Stderr, lw)
	}
	r.note(step, "start: "+strings.Join(cmd.Args, " "))
	code, err := r.Host.Run(ctx, cmd)
	_ = lw.Flush()
	if err != nil {
		r.note(step, "error: "+err.Error())
		return err
	}
	if code != 0 {
		r.note(step, fmt.Sprintf("exit %d", code))
		return &StepError{Step: step, Code: code, Tail: tail.String()}
	}
	r.note(step, "ok")
	return nil
}

// Container runs the container engine with args as the named step.
func (r *Runner) Container(ctx context.Context, step string, dir string, args ...string) error {
	if r.Engine == "" {
		return errors.New("runner: no container engine set")
	}
	return r.Exec(ctx, step, host.Command{Args: append([]string{string(r.Engine)}, args...), Dir: dir})
}

func (r *Runner) note(step, msg string) {
	if r.Log == nil {
		return
	}
	now := time.Now
	if r.Now != nil {
		now = r.Now
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	fmt.Fprintf(r.Log, "%s [%s] == %s\n", now().UTC().Format(time.RFC3339), step, r.Redactor.Redact(msg))
}

type prefixWriter struct {
	w      io.Writer
	prefix string
	mu     *sync.Mutex
}

// Write receives complete lines from LineWriter (except possibly a final partial line).
func (p *prefixWriter) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := io.WriteString(p.w, p.prefix); err != nil {
		return 0, err
	}
	if _, err := p.w.Write(b); err != nil {
		return 0, err
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		io.WriteString(p.w, "\n")
	}
	return len(b), nil
}

type tailBuffer struct {
	max   int
	lines []string
}

func newTailBuffer(n int) *tailBuffer { return &tailBuffer{max: n} }

func (t *tailBuffer) Write(b []byte) (int, error) {
	for _, ln := range bytes.Split(bytes.TrimRight(b, "\n"), []byte("\n")) {
		t.lines = append(t.lines, string(ln))
		if len(t.lines) > t.max {
			t.lines = t.lines[len(t.lines)-t.max:]
		}
	}
	return len(b), nil
}

func (t *tailBuffer) String() string { return strings.Join(t.lines, "\n") }
