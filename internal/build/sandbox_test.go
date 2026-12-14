package build

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"isobuilder/internal/host"
	"isobuilder/internal/host/hosttest"
)

// keeperFake answers the sandbox keeper with a scripted first line and records the order of
// commands, so tests can check that the stage kill comes before chroot-down.
type keeperFake struct {
	*scripted
	first  string // e.g. "sandbox|ready|77"
	closed chan struct{}
}

func (k *keeperFake) Run(ctx context.Context, cmd host.Command) (int, error) {
	if IsSandboxCommand(cmd) {
		if !cmd.Root {
			return 1, errors.New("keeper without root")
		}
		if cmd.Args[4] != "/w" {
			return 1, fmt.Errorf("keeper got work %q", cmd.Args[4])
		}
		fmt.Fprintln(cmd.Stdout, k.first)
		if !strings.Contains(k.first, "|ready|") {
			return 75, nil
		}
		_, _ = io.Copy(io.Discard, cmd.Stdin)
		close(k.closed)
		return 0, nil
	}
	if len(cmd.Args) > 0 && cmd.Args[0] == "nsenter" {
		k.mu.Lock()
		k.ran = append(k.ran, "kill-stage:"+cmd.Args[2])
		k.mu.Unlock()
		return 0, nil
	}
	return k.scripted.Run(ctx, cmd)
}

func TestLockReadyAndUnlockClosesNamespace(t *testing.T) {
	k := &keeperFake{scripted: &scripted{Fake: hosttest.New()}, first: "sandbox|ready|77", closed: make(chan struct{})}
	r := &Runner{Host: k}
	if err := r.Lock(context.Background(), "/w"); err != nil {
		t.Fatal(err)
	}
	if r.sb == nil || r.sb.pid != "77" {
		t.Fatalf("sandbox pid not recorded: %+v", r.sb)
	}
	if err := r.Lock(context.Background(), "/w"); err == nil {
		t.Fatal("second Lock on the same runner should fail")
	}
	r.Unlock()
	select {
	case <-k.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Unlock did not close the keeper's stdin")
	}
	r.Unlock() // twice is fine
}

func TestLockRefusedWhenProjectBusy(t *testing.T) {
	k := &keeperFake{scripted: &scripted{Fake: hosttest.New()}, first: "sandbox|locked|pid 12 on pc since 2026-12-14T10:00:00Z", closed: make(chan struct{})}
	r := &Runner{Host: k}
	err := r.Lock(context.Background(), "/w")
	var le *LockedError
	if !errors.As(err, &le) {
		t.Fatalf("want LockedError, got %v", err)
	}
	if !strings.Contains(le.Error(), "pid 12") || !strings.Contains(le.Error(), "/w") {
		t.Fatalf("message lacks holder or work dir: %s", le.Error())
	}
	if r.sb != nil {
		t.Fatal("refused lock must not leave a sandbox")
	}
}

func TestLockFailureReported(t *testing.T) {
	k := &keeperFake{scripted: &scripted{Fake: hosttest.New()}, first: "sandbox|failed|unshare (util-linux) is required", closed: make(chan struct{})}
	r := &Runner{Host: k}
	err := r.Lock(context.Background(), "/w")
	if err == nil || !strings.Contains(err.Error(), "unshare") {
		t.Fatalf("want the keeper's reason, got %v", err)
	}
}

func TestFailedStageKillsSandboxBeforeChrootDown(t *testing.T) {
	k := &keeperFake{scripted: &scripted{Fake: hosttest.New(), fail: "40-audio.sh"}, first: "sandbox|ready|77", closed: make(chan struct{})}
	r := &Runner{Host: k}
	if err := r.Lock(context.Background(), "/w"); err != nil {
		t.Fatal(err)
	}
	defer r.Unlock()
	if err := r.Run(context.Background(), prep, Stages(false, false)); err == nil {
		t.Fatal("want a stage error")
	}
	n := len(k.ran)
	if n < 2 || k.ran[n-2] != "kill-stage:77" || k.ran[n-1] != "59-chroot-down.sh" {
		t.Fatalf("want kill-stage then chroot-down at the end, got %v", k.ran)
	}
}
