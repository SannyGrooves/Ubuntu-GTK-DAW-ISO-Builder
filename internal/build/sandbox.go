package build

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"isobuilder/engine"
	"isobuilder/internal/host"
)

// The build sandbox and project lock (v2 U1, D-023). Lock starts engine/run-sandboxed.sh as
// root and keeps its stdin open: it takes flock on <work>/.lock and holds a private mount and
// PID namespace that every engine script enters through lib.sh. Unlock closes stdin, which
// ends the namespace; the kernel then kills whatever still runs in it and drops its mounts. A
// crash of this process closes stdin too.

// LockedError means another build holds the project's work dir.
type LockedError struct {
	Work   string
	Holder string
}

func (e *LockedError) Error() string {
	h := strings.TrimSpace(e.Holder)
	if h == "" {
		h = "another build"
	}
	return fmt.Sprintf("the work directory %s is in use by %s; wait for that build to end or cancel it", e.Work, h)
}

// sandboxTag is $0 of the keeper's "bash -c"; fakes and tests recognise the keeper by it.
const sandboxTag = "isobuilder-sandbox"

// IsSandboxCommand reports whether cmd starts the sandbox keeper (for fake adapters).
func IsSandboxCommand(cmd host.Command) bool {
	return len(cmd.Args) >= 5 && cmd.Args[0] == "bash" && cmd.Args[1] == "-c" && cmd.Args[3] == sandboxTag
}

// killStageScript kills every process in the namespace except its init and itself: the stage
// that was running when a build failed or was cancelled, even if the process that started it
// (sudo, wsl.exe) is already gone (P15). Run through nsenter --pid, so /proc is the namespace's.
const killStageScript = `for p in /proc/[0-9]*; do n=${p#/proc/}; [ "$n" = 1 ] || [ "$n" = $$ ] || kill -9 "$n" 2>/dev/null; done; true`

type sandbox struct {
	work  string
	pid   string
	stdin *io.PipeWriter
	done  chan struct{}
}

// lockTimeout bounds how long Lock waits for the keeper to report.
var lockTimeout = 2 * time.Minute

// Lock takes the project lock for work and starts the build sandbox. Call it before Prepare,
// which writes into work, and call Unlock when the build is over.
func (r *Runner) Lock(ctx context.Context, work string) error {
	if r.sb != nil {
		return errors.New("build sandbox already started")
	}
	pr, pw := io.Pipe()
	outR, outW := io.Pipe()
	sb := &sandbox{work: work, stdin: pw, done: make(chan struct{})}
	type result struct {
		status, msg string
	}
	first := make(chan result, 1)
	var tailMu sync.Mutex
	var tail []string
	scanned := make(chan struct{})
	go func() {
		defer close(scanned)
		sc := bufio.NewScanner(outR)
		sent := false
		for sc.Scan() {
			line := sc.Text()
			tailMu.Lock()
			tail = append(tail, line)
			if len(tail) > 20 {
				tail = tail[1:]
			}
			tailMu.Unlock()
			parts := strings.SplitN(line, "|", 3)
			if len(parts) == 3 && parts[0] == "sandbox" && !sent && parts[1] != "passed" {
				first <- result{parts[1], parts[2]}
				sent = true
			}
			// No r.emit here: OnEvent callers expect events from one goroutine at a time, and
			// this reader outlives Lock. Errors carry the tail instead.
		}
		_, _ = io.Copy(io.Discard, outR)
	}()
	go func() {
		defer close(sb.done)
		// Not tied to ctx: the sandbox must outlive a cancel until chroot-down has run.
		_, _ = r.Host.Run(context.Background(), host.Command{
			Args: []string{"bash", "-c", engine.Sandbox, sandboxTag, work}, Stdin: pr, Stdout: outW, Stderr: outW, Root: true})
		outW.Close()
		pr.Close()
	}()
	handle := func(res result) error {
		switch res.status {
		case "ready":
			sb.pid = strings.TrimSpace(res.msg)
			r.sb = sb
			r.emit(Event{Stage: "sandbox", Status: "passed", Message: "project locked, build namespace " + sb.pid})
			return nil
		case "locked":
			pw.Close()
			<-sb.done
			return &LockedError{Work: work, Holder: res.msg}
		default:
			pw.Close()
			<-sb.done
			return fmt.Errorf("build sandbox: %s", res.msg)
		}
	}
	timer := time.NewTimer(lockTimeout)
	defer timer.Stop()
	select {
	case res := <-first:
		return handle(res)
	case <-sb.done:
		// The keeper ended at once (locked, failed): its output may still be in the scanner.
		<-scanned
		select {
		case res := <-first:
			return handle(res)
		default:
		}
		tailMu.Lock()
		defer tailMu.Unlock()
		return fmt.Errorf("build sandbox ended before it was ready: %s", strings.Join(tail, "; "))
	case <-timer.C:
		pw.Close()
		return errors.New("build sandbox did not start within " + lockTimeout.String())
	case <-ctx.Done():
		pw.Close()
		<-sb.done
		return ctx.Err()
	}
}

// Unlock ends the sandbox and releases the project lock. Safe to call more than once.
func (r *Runner) Unlock() {
	sb := r.sb
	if sb == nil {
		return
	}
	r.sb = nil
	sb.stdin.Close()
	select {
	case <-sb.done:
	case <-time.After(time.Minute):
	}
}

// killStage stops whatever still runs in the sandbox (used before chroot-down after a failure
// or cancel). Errors are ignored: chroot-down reports what it cannot release.
func (r *Runner) killStage(ctx context.Context) {
	if r.sb == nil {
		return
	}
	_, _ = r.Host.Run(ctx, host.Command{Args: []string{"nsenter", "--target", r.sb.pid, "--pid", "--mount", "--",
		"bash", "-c", killStageScript}, Root: true})
}
