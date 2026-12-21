package build

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"isobuilder/internal/host"
	"isobuilder/internal/host/hosttest"
)

// scripted runs fake engine scripts: each prints progress lines and exits with a code.
type scripted struct {
	*hosttest.Fake
	mu    sync.Mutex
	ran   []string
	fail  string
	block string
}

func (s *scripted) Run(ctx context.Context, cmd host.Command) (int, error) {
	if len(cmd.Args) >= 2 && cmd.Args[0] == "bash" {
		script := filepath.Base(cmd.Args[1])
		if !cmd.Root {
			return 1, errors.New("engine script run without root")
		}
		s.mu.Lock()
		s.ran = append(s.ran, script)
		s.mu.Unlock()
		stage := strings.TrimSuffix(script, ".sh")
		if script == s.block {
			<-ctx.Done()
			return -1, ctx.Err()
		}
		if script == s.fail {
			fmt.Fprintf(cmd.Stdout, "x|running|work\nsome log\n%s|failed|disk full\n", stage)
			return 1, nil
		}
		fmt.Fprintf(cmd.Stdout, "%s|passed|ok\n", stage)
		return 0, nil
	}
	return s.Fake.Run(ctx, cmd)
}

func newRunner(t *testing.T, s *scripted) *Runner {
	return &Runner{Host: s, StateFile: filepath.Join(t.TempDir(), "state.json"), Resume: true, Now: func() time.Time { return time.Unix(0, 0) }}
}

var prep = Prepared{EngineDir: "/w/engine", InputFile: "/w/input/build.json", InputHash: "h1"}

func TestFailureRunsChrootDown(t *testing.T) {
	s := &scripted{Fake: hosttest.New(), fail: "30-theme.sh"}
	r := newRunner(t, s)
	err := r.Run(context.Background(), prep, Stages(false, false))
	var se *StageError
	if !errors.As(err, &se) || se.Stage != "theme" || se.Message != "disk full" || len(se.LogTail) == 0 {
		t.Fatalf("got %v", err)
	}
	if s.ran[len(s.ran)-1] != "59-chroot-down.sh" {
		t.Fatalf("chroot-down did not run last: %v", s.ran)
	}
}

func TestCancelRunsChrootDown(t *testing.T) {
	s := &scripted{Fake: hosttest.New(), block: "40-audio.sh"}
	r := newRunner(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	r.OnEvent = func(e Event) {
		if e.Stage == "audio" && e.Status == "running" {
			cancel()
		}
	}
	err := r.Run(ctx, prep, Stages(false, false))
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("got %v", err)
	}
	if s.ran[len(s.ran)-1] != "59-chroot-down.sh" {
		t.Fatalf("chroot-down did not run after cancel: %v", s.ran)
	}
}

func TestResumeSkipsFinishedStagesAndBringsChrootUp(t *testing.T) {
	s := &scripted{Fake: hosttest.New(), fail: "40-audio.sh"}
	r := newRunner(t, s)
	_ = r.Run(context.Background(), prep, Stages(false, false))
	s.fail, s.ran = "", nil
	if err := r.Run(context.Background(), prep, Stages(false, false)); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(s.ran, " ")
	if strings.Contains(got, "10-extract.sh") || strings.Contains(got, "30-theme.sh") {
		t.Fatalf("finished stages re-ran: %s", got)
	}
	if !strings.HasPrefix(got, "20-chroot-up.sh 40-audio.sh") {
		t.Fatalf("resume must bring the chroot up before a chroot stage: %s", got)
	}
	// Changed inputs: everything runs again.
	s.ran = nil
	p2 := prep
	p2.InputHash = "h2"
	if err := r.Run(context.Background(), p2, Stages(false, false)); err != nil {
		t.Fatal(err)
	}
	if len(s.ran) != len(Stages(false, false)) {
		t.Fatalf("changed inputs ran %d of %d stages", len(s.ran), len(Stages(false, false)))
	}
}

func TestParseLine(t *testing.T) {
	if e, ok := ParseLine("theme|running|WhiteSur install.sh -d x"); !ok || e.Stage != "theme" || e.Message != "WhiteSur install.sh -d x" {
		t.Fatal(e)
	}
	for _, l := range []string{"plain log", "a b|passed|x", "x|weird|y"} {
		if _, ok := ParseLine(l); ok {
			t.Errorf("%q parsed as progress", l)
		}
	}
}

var _ io.Writer

func TestFloorBootStages(t *testing.T) {
	var ids []string
	for _, s := range Stages(true, true) {
		ids = append(ids, s.ID+":"+strings.Join(s.Args, ","))
	}
	got := ids[len(ids)-1]
	if got != "boot-test:bios,uefi,bios-floor,uefi-floor" {
		t.Fatalf("%s", got)
	}
	if last := Stages(true, false); last[len(last)-1].ID+":"+strings.Join(last[len(last)-1].Args, ",") != "boot-test:bios,uefi" {
		t.Fatal("without floor boots the boot stage runs bios and uefi only")
	}
	if len(Stages(false, true)) != len(Stages(false, false)) {
		t.Fatal("floor boot without boot test")
	}
}

// The wizard's progress bar counts stages: every stage start carries its position and the total.
func TestStageEventsCarryPosition(t *testing.T) {
	r := newRunner(t, &scripted{Fake: hosttest.New()})
	var got []Event
	r.OnEvent = func(e Event) {
		if e.Total > 0 {
			got = append(got, e)
		}
	}
	stages := Stages(false, false)
	if err := r.Run(context.Background(), prep, stages); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(stages) {
		t.Fatalf("%d events with a position, want %d", len(got), len(stages))
	}
	for i, e := range got {
		if e.Stage != stages[i].ID || e.Step != i+1 || e.Total != len(stages) {
			t.Errorf("event %d: %s %d/%d", i, e.Stage, e.Step, e.Total)
		}
	}
}
