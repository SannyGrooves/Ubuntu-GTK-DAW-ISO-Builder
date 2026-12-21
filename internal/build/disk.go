package build

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"isobuilder/internal/host"
)

// StageDisk is the disk use of the work directory during one stage, in MiB: the growth of its
// file system's use since the build started plus what the work directory held then (v2 U7, D-042). Peak is the largest sample taken while the
// stage ran, End the use when it finished.
type StageDisk struct {
	Stage   string `json:"stage"`
	PeakMiB int64  `json:"peak_mib"`
	EndMiB  int64  `json:"end_mib"`
}

// DiskLog collects StageDisk records. It samples `df` of one path through the adapter, so it
// works the same on Linux and inside WSL2. Samples that fail are skipped (no number is made up).
type DiskLog struct {
	Host     host.Adapter
	Path     string        // a path on the work directory's file system
	Interval time.Duration // sampling interval while a stage runs; 0 means 10 s
	// StartKiB is what the work directory already held at Start (a resumed build). It is added
	// to every number, so they are the work directory's size, not only what this run added.
	StartKiB int64

	mu     sync.Mutex
	base   int64 // KiB used at Start; -1 when unknown
	stages []StageDisk
}

// usedKiB reads the "Used" column of `df -Pk`.
func (d *DiskLog) usedKiB(ctx context.Context) (int64, bool) {
	out, err := host.Output(ctx, d.Host, "df", "-Pk", d.Path)
	if err != nil {
		return 0, false
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 2 {
		return 0, false
	}
	f := strings.Fields(lines[len(lines)-1])
	if len(f) < 4 {
		return 0, false
	}
	n, err := strconv.ParseInt(f[2], 10, 64)
	return n, err == nil
}

// Start records the baseline.
func (d *DiskLog) Start(ctx context.Context) {
	n, ok := d.usedKiB(ctx)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.base = -1
	if ok {
		d.base = n - d.StartKiB
	}
}

// Stage samples while fn runs and records the stage. fn's error is returned unchanged.
func (d *DiskLog) Stage(ctx context.Context, id string, fn func() error) error {
	if d == nil {
		return fn()
	}
	iv := d.Interval
	if iv <= 0 {
		iv = 10 * time.Second
	}
	var peak int64 = -1
	var pmu sync.Mutex
	sample := func() {
		if n, ok := d.usedKiB(ctx); ok {
			pmu.Lock()
			if n > peak {
				peak = n
			}
			pmu.Unlock()
		}
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(iv)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				sample()
			}
		}
	}()
	err := fn()
	close(stop)
	<-done
	end, ok := d.usedKiB(ctx)
	pmu.Lock()
	if ok && end > peak {
		peak = end
	}
	pmu.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.base >= 0 && ok {
		d.stages = append(d.stages, StageDisk{Stage: id, PeakMiB: (peak - d.base) / 1024, EndMiB: (end - d.base) / 1024})
	}
	return err
}

// Stages returns the records so far.
func (d *DiskLog) Stages() []StageDisk {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]StageDisk(nil), d.stages...)
}

// PeakMiB is the largest peak over all stages, or -1 when nothing was measured.
func (d *DiskLog) PeakMiB() int64 {
	var p int64 = -1
	for _, s := range d.Stages() {
		if s.PeakMiB > p {
			p = s.PeakMiB
		}
	}
	return p
}
