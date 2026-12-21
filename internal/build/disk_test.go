package build

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"isobuilder/internal/host"
	"isobuilder/internal/host/hosttest"
)

// fakeDf answers `df -Pk /w` with a "Used" value the test moves.
func fakeDf(used *atomic.Int64) *hosttest.Fake {
	f := hosttest.New()
	f.On("df -Pk /w", hosttest.Response{Func: func(cmd host.Command) (int, error) {
		fmt.Fprintf(cmd.Stdout, "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/x 1 %d 1 1%% /\n", used.Load())
		return 0, nil
	}})
	return f
}

func TestDiskLogRecordsPeakAndEnd(t *testing.T) {
	var used atomic.Int64
	used.Store(100 * 1024) // 100 MiB in use before the build
	d := &DiskLog{Host: fakeDf(&used), Path: "/w", Interval: time.Millisecond, StartKiB: 50 * 1024}
	d.Start(context.Background())
	boom := errors.New("boom")
	err := d.Stage(context.Background(), "squash", func() error {
		used.Store(900 * 1024) // the stage writes 800 MiB ...
		time.Sleep(30 * time.Millisecond)
		used.Store(400 * 1024) // ... and deletes 500 MiB again
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("stage error %v", err)
	}
	got := d.Stages()
	// 50 MiB were in the work directory at the start.
	want := []StageDisk{{Stage: "squash", PeakMiB: 850, EndMiB: 350}}
	if len(got) != 1 || got[0] != want[0] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if d.PeakMiB() != 850 {
		t.Fatalf("peak %d", d.PeakMiB())
	}
}

// A df that fails gives no numbers rather than made-up ones (rule 6), and a nil log just runs.
func TestDiskLogWithoutDf(t *testing.T) {
	d := &DiskLog{Host: hosttest.New(), Path: "/w"}
	d.Start(context.Background())
	ran := false
	if err := d.Stage(context.Background(), "iso", func() error { ran = true; return nil }); err != nil || !ran {
		t.Fatal(err)
	}
	if len(d.Stages()) != 0 || d.PeakMiB() != -1 {
		t.Fatalf("stages %+v", d.Stages())
	}
	var nilLog *DiskLog
	if err := nilLog.Stage(context.Background(), "iso", func() error { return nil }); err != nil || nilLog.Stages() != nil {
		t.Fatal("nil log")
	}
}
