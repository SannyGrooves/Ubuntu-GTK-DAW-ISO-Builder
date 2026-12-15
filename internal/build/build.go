// Package build is the engine harness and the stage graph (brief sections 3, 12 and Phase 11):
// it copies the embedded engine and the input into the build environment, runs one script per
// stage through the HostAdapter, parses STAGE|STATUS|message lines, checkpoints each stage with a
// hash of its inputs so a resumed build skips finished work, and always runs chroot-down on
// failure and cancel before anything else is cleaned up.
package build

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"isobuilder/engine"
	"isobuilder/internal/errcat"
	"isobuilder/internal/host"
	"isobuilder/internal/overlay"
	"isobuilder/internal/project"
)

// Stage is one node of the graph.
type Stage struct {
	ID     string
	Script string
	Args   []string
	// Chroot stages need the binds that 20-chroot-up.sh sets up.
	Chroot bool
}

// Stages returns the stage graph in order (Phase 11). bootTest adds the QEMU boot tests; floor
// adds a second pair at the legacy hardware floor (memory from the recipe, 2 vCPU, section 9).
func Stages(bootTest, floor bool) []Stage {
	s := []Stage{
		{ID: "verify-source", Script: "05-verify.sh"},
		{ID: "analyze", Script: "00-analyze.sh"},
		{ID: "extract", Script: "10-extract.sh"},
		{ID: "fetch-pinned", Script: "15-fetch.sh"},
		{ID: "chroot-up", Script: "20-chroot-up.sh", Chroot: true},
		{ID: "theme", Script: "30-theme.sh", Chroot: true},
		{ID: "audio", Script: "40-audio.sh", Chroot: true},
		{ID: "legacy", Script: "45-legacy.sh", Chroot: true},
		{ID: "wine", Script: "50-wine.sh", Chroot: true},
		{ID: "yabridge-ilok", Script: "55-yabridge-ilok.sh", Chroot: true},
		{ID: "apps", Script: "58-apps.sh", Chroot: true},
		{ID: "chroot-down", Script: "59-chroot-down.sh"},
		{ID: "manifest", Script: "60-manifest.sh"},
		{ID: "live-layer", Script: "65-live-layer.sh"},
		{ID: "boot", Script: "70-boot.sh"},
		{ID: "squash", Script: "80-squash.sh"},
		{ID: "iso", Script: "90-iso.sh"},
		{ID: "verify", Script: "95-verify.sh"},
	}
	if bootTest {
		s = append(s, Stage{ID: "boot-bios", Script: "97-boot-test.sh", Args: []string{"bios"}},
			Stage{ID: "boot-uefi", Script: "97-boot-test.sh", Args: []string{"uefi"}})
		if floor {
			s = append(s, Stage{ID: "boot-bios-floor", Script: "97-boot-test.sh", Args: []string{"bios", "floor"}},
				Stage{ID: "boot-uefi-floor", Script: "97-boot-test.sh", Args: []string{"uefi", "floor"}})
		}
	}
	return s
}

// SimulateStages is the stage list for check --simulate (section 11 check 2): a fresh stock
// root in a separate work directory, apt-get -s, and the binds released again.
func SimulateStages() []Stage {
	return []Stage{
		{ID: "analyze", Script: "00-analyze.sh"},
		{ID: "extract", Script: "10-extract.sh"},
		{ID: "chroot-up", Script: "20-chroot-up.sh", Chroot: true},
		{ID: "simulate", Script: "sim-apt.sh", Chroot: true},
		{ID: "chroot-down", Script: "59-chroot-down.sh"},
	}
}

// Event is one progress line or log line from the engine.
type Event struct {
	Time    time.Time `json:"time"`
	Stage   string    `json:"stage"`
	Status  string    `json:"status"` // running, passed, failed, skipped, not-run, log
	Message string    `json:"message"`
	Step    int       `json:"step,omitempty"`  // position of the stage in this build, from 1
	Total   int       `json:"total,omitempty"` // number of stages in this build
}

// Checkpoint records a finished stage.
type Checkpoint struct {
	Stage    string    `json:"stage"`
	Hash     string    `json:"hash"`
	Finished time.Time `json:"finished"`
	Status   string    `json:"status"`
}

// State is the resume file (<project>/<os-id>/build-state.json, host side).
type State struct {
	Checkpoints []Checkpoint `json:"checkpoints"`
}

func (s State) done(stage, hash string) bool {
	for _, c := range s.Checkpoints {
		if c.Stage == stage && c.Hash == hash {
			return true
		}
	}
	return false
}

func (s *State) set(c Checkpoint) {
	for i := range s.Checkpoints {
		if s.Checkpoints[i].Stage == c.Stage {
			s.Checkpoints[i] = c
			return
		}
	}
	s.Checkpoints = append(s.Checkpoints, c)
}

// LoadState reads the resume file; a missing file is an empty state.
func LoadState(file string) (State, error) {
	var s State
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(b, &s)
}

func saveState(file string, s State) error {
	b, _ := json.MarshalIndent(s, "", "  ")
	return project.AtomicWrite(file, append(b, '\n'), 0o644)
}

// StageError reports a failed stage with the tail of its log (section 12).
type StageError struct {
	Stage   string
	Message string
	LogTail []string
}

func (e *StageError) Error() string {
	c := errcat.Classify(e.Stage, append([]string{e.Message}, e.LogTail...))
	return fmt.Sprintf("stage %s failed [%s]: %s\n%s\n%s\nWhat to do:\n  - %s", e.Stage, c.Code, e.Message, c.Message,
		strings.Join(e.LogTail, "\n"), strings.Join(c.Fix, "\n  - "))
}

// Entry is the catalogue entry for this failure.
func (e *StageError) Entry() errcat.Entry {
	return errcat.Classify(e.Stage, append([]string{e.Message}, e.LogTail...))
}

// ErrCancelled is returned after a cancel, once chroot-down has run.
var ErrCancelled = errors.New("build cancelled; the chroot binds were released")

// Runner runs a build.
type Runner struct {
	Host      host.Adapter
	StateFile string           // host path of build-state.json
	LogFile   string           // host path of build.log (appended)
	OnEvent   func(Event)      // optional live events
	Now       func() time.Time // tests
	BootTest  bool
	// Resume skips stages whose checkpoint hash matches. False rebuilds everything.
	Resume bool

	mu  sync.Mutex
	log io.Writer
	sb  *sandbox
}

// Prepared is an engine and input copied to the build environment.
type Prepared struct {
	EngineDir string // Linux path
	InputFile string // Linux path of build.json
	InputHash string
}

// Prepare writes the engine, build.json, the overlay files and the bundles to a host temp dir
// and copies them to <work>/engine and <work>/input.
func (r *Runner) Prepare(ctx context.Context, work string, in Input, ov overlay.Set, bundleDir string) (Prepared, error) {
	tmp, err := os.MkdirTemp("", "isobuilder-input-")
	if err != nil {
		return Prepared{}, err
	}
	defer os.RemoveAll(tmp)
	engDir := filepath.Join(tmp, "engine")
	if err := fs.WalkDir(engine.Files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dst := filepath.Join(engDir, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		b, err := engine.Files.ReadFile(p)
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if strings.HasSuffix(p, ".sh") || strings.HasSuffix(p, ".py") {
			mode = 0o755
		}
		return os.WriteFile(dst, b, mode)
	}); err != nil {
		return Prepared{}, err
	}
	inDir := filepath.Join(tmp, "input")
	b, err := in.JSON()
	if err != nil {
		return Prepared{}, err
	}
	if err := os.MkdirAll(inDir, 0o755); err != nil {
		return Prepared{}, err
	}
	if err := os.WriteFile(filepath.Join(inDir, "build.json"), b, 0o644); err != nil {
		return Prepared{}, err
	}
	for _, f := range ov {
		dst := filepath.Join(inDir, "overlay", f.Layer, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return Prepared{}, err
		}
		if err := os.WriteFile(dst, []byte(f.Content), 0o644); err != nil {
			return Prepared{}, err
		}
	}
	if bundleDir != "" {
		if err := copyDir(bundleDir, filepath.Join(inDir, "bundles")); err != nil {
			return Prepared{}, err
		}
	}
	h := sha256.New()
	h.Write(b)
	for _, f := range ov {
		h.Write([]byte(f.Path + "\x00" + f.Content))
	}
	_ = fs.WalkDir(engine.Files, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			c, _ := engine.Files.ReadFile(p)
			h.Write([]byte(p))
			h.Write(c)
		}
		return nil
	})
	for _, sub := range []string{"engine", "input"} {
		dst := path.Join(work, sub)
		if err := host.Check(ctx, r.Host, "rm", "-rf", dst); err != nil {
			return Prepared{}, err
		}
		if err := r.Host.CopyIn(ctx, filepath.Join(tmp, sub), dst); err != nil {
			return Prepared{}, err
		}
	}
	return Prepared{EngineDir: path.Join(work, "engine"), InputFile: path.Join(work, "input", "build.json"), InputHash: hex.EncodeToString(h.Sum(nil))}, nil
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		t := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(t, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(t, b, 0o644)
	})
}

func (r *Runner) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Runner) emit(e Event) {
	if e.Time.IsZero() {
		e.Time = r.now()
	}
	r.mu.Lock()
	if r.log != nil {
		fmt.Fprintf(r.log, "%s %s|%s|%s\n", e.Time.UTC().Format(time.RFC3339), e.Stage, e.Status, e.Message)
	}
	r.mu.Unlock()
	if r.OnEvent != nil {
		r.OnEvent(e)
	}
}

// ParseLine splits a STAGE|STATUS|message line; ok is false for plain log lines.
func ParseLine(line string) (Event, bool) {
	parts := strings.SplitN(line, "|", 3)
	if len(parts) != 3 || parts[0] == "" || strings.ContainsAny(parts[0], " \t") {
		return Event{}, false
	}
	switch parts[1] {
	case "running", "passed", "failed", "skipped", "not-run", "warning":
		return Event{Stage: parts[0], Status: parts[1], Message: parts[2]}, true
	}
	return Event{}, false
}

// runScript runs one engine script and returns its last failure message and log tail.
func (r *Runner) runScript(ctx context.Context, p Prepared, st Stage) (string, []string, error) {
	pr, pw := io.Pipe()
	var tail []string
	var failMsg string
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			line := sc.Text()
			tail = append(tail, line)
			if len(tail) > 40 {
				tail = tail[1:]
			}
			if e, ok := ParseLine(line); ok {
				if e.Status == "failed" {
					failMsg = e.Message
				}
				r.emit(e)
			} else {
				r.emit(Event{Stage: st.ID, Status: "log", Message: line})
			}
		}
		_, _ = io.Copy(io.Discard, pr)
	}()
	args := append([]string{"bash", path.Join(p.EngineDir, st.Script), p.InputFile}, st.Args...)
	code, err := r.Host.Run(ctx, host.Command{Args: args, Stdout: pw, Stderr: pw, Root: true})
	pw.Close()
	<-done
	if err != nil {
		return failMsg, tail, err
	}
	if code != 0 {
		if failMsg == "" {
			failMsg = fmt.Sprintf("exit code %d", code)
		}
		return failMsg, tail, fmt.Errorf("exit %d", code)
	}
	return "", tail, nil
}

// Run runs the graph. On failure or cancel it runs chroot-down with a fresh context before
// returning, so no cleanup can follow while binds are mounted.
func (r *Runner) Run(ctx context.Context, p Prepared, stages []Stage) error {
	if r.LogFile != "" {
		if err := os.MkdirAll(filepath.Dir(r.LogFile), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(r.LogFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		r.log = f
	}
	state := State{}
	if r.Resume && r.StateFile != "" {
		s, err := LoadState(r.StateFile)
		if err != nil {
			return err
		}
		state = s
	}
	hash := p.InputHash
	chrootUp := false
	var runErr error
	for i, st := range stages {
		h := sha256.Sum256([]byte(hash + "\x00" + st.ID + "\x00" + strings.Join(st.Args, " ")))
		hash = hex.EncodeToString(h[:])
		// A chroot stage that will run needs the binds even if chroot-up itself is done.
		needUp := st.Chroot && st.ID != "chroot-up" && !chrootUp
		mustDown := st.ID == "chroot-down" && chrootUp
		if r.Resume && state.done(st.ID, hash) && !mustDown {
			r.emit(Event{Stage: st.ID, Status: "skipped", Message: "finished earlier with the same inputs", Step: i + 1, Total: len(stages)})
			continue
		}
		if needUp {
			if _, tail, err := r.runScript(ctx, p, Stage{ID: "chroot-up", Script: "20-chroot-up.sh"}); err != nil {
				runErr = &StageError{Stage: "chroot-up", Message: err.Error(), LogTail: tail}
				break
			}
			chrootUp = true
		}
		if ctx.Err() != nil {
			runErr = ErrCancelled
			break
		}
		r.emit(Event{Stage: st.ID, Status: "running", Message: fmt.Sprintf("stage %d of %d", i+1, len(stages)), Step: i + 1, Total: len(stages)})
		msg, tail, err := r.runScript(ctx, p, st)
		if err != nil {
			if ctx.Err() != nil {
				runErr = ErrCancelled
			} else {
				runErr = &StageError{Stage: st.ID, Message: msg, LogTail: tail}
			}
			break
		}
		if st.ID == "chroot-up" {
			chrootUp = true
		}
		if st.ID == "chroot-down" {
			chrootUp = false
		}
		state.set(Checkpoint{Stage: st.ID, Hash: hash, Finished: r.now().UTC(), Status: "passed"})
		if r.StateFile != "" {
			if err := saveState(r.StateFile, state); err != nil {
				return err
			}
		}
	}
	if runErr != nil {
		// Section 12: release the binds before anything else, with a context that the cancel
		// did not end.
		down, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		// P15: the stage may still run even though the process that started it is gone.
		r.killStage(down)
		if _, tail, err := r.runScript(down, p, Stage{ID: "chroot-down", Script: "59-chroot-down.sh"}); err != nil {
			return fmt.Errorf("%w; chroot-down also failed: %v\n%s", runErr, err, strings.Join(tail, "\n"))
		}
		return runErr
	}
	return nil
}

// ReadReport reads a file from <work>/report through the adapter.
func ReadReport(ctx context.Context, a host.Adapter, work, name string) ([]byte, error) {
	var out bytes.Buffer
	code, err := a.Run(ctx, host.Command{Args: []string{"cat", path.Join(work, "report", name)}, Stdout: &out, Root: true})
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("report %s not found", name)
	}
	return out.Bytes(), nil
}
