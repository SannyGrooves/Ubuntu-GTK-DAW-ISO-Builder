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
	// Uses lists the engine helpers the script calls besides lib.sh and lib/jget.py, and Reads
	// the build.json keys it reads besides work, source.iso and os.id (plus "*", "@overlay",
	// "@bundles"). Both feed the stage's checkpoint hash (D-029); TestStageDeclarations keeps
	// them in step with the scripts.
	Uses  []string
	Reads []string
	// WritesRoot marks the chroot stages that install into the extracted root. Their changes
	// pile up, so when one of them must rerun because its inputs changed, the build restarts
	// from extract with a fresh root instead (D-029). An unfinished stage resumes in place.
	WritesRoot bool
}

// Stages returns the stage graph in order (Phase 11). bootTest adds the QEMU boot tests; floor
// adds a second pair of boots at the legacy hardware floor (memory from the recipe, 2 vCPU, section 9).
func Stages(bootTest, floor bool) []Stage {
	s := []Stage{
		{ID: "verify-source", Script: "05-verify.sh", Reads: []string{"source.sums"}},
		{ID: "analyze", Script: "00-analyze.sh", Uses: []string{"lib/analyze.py"}},
		{ID: "extract", Script: "10-extract.sh", Uses: []string{"lib/analyze.py", "lib/merge_layer.py"}, Reads: []string{"legacy.options.lean"}},
		{ID: "fetch-pinned", Script: "15-fetch.sh", Uses: []string{"lib/aptcache.py"}, Reads: []string{"pins"}},
		{ID: "chroot-up", Script: "20-chroot-up.sh", Chroot: true, Reads: []string{"source.suite", "packages"}},
		{ID: "theme", WritesRoot: true, Script: "30-theme.sh", Chroot: true, Uses: []string{"lib/enabled_extensions.py", "lib/iconpack.py", "lib/iconzip.py", "vendor/background-daw-gtk.jpg", "vendor/background-daw-name.jpg", "vendor/wallpaper-light.jpg", "vendor/wallpaper-dark.jpg", "vendor/grub-background.jpg"}, Reads: []string{"theme", readOverlay + ":root/usr/share/glib-2.0/schemas/"}},
		{ID: "audio", WritesRoot: true, Script: "40-audio.sh", Chroot: true, Uses: []string{"tuning/audio_latency.py", "tuning/dawmode.py", "tuning/dpc.py",
			"tuning/latency-report", "tuning/latency-tray.py", "tuning/latency_check.py", "tuning/report_html.py"}, Reads: []string{"audio.enabled", "audio.packages", "audio.tools"}},
		{ID: "legacy", WritesRoot: true, Script: "45-legacy.sh", Chroot: true, Reads: []string{"legacy.packages"}},
		{ID: "wine", WritesRoot: true, Script: "50-wine.sh", Chroot: true, Uses: []string{"lib/aptcache.py", "lib/buildroot.sh", "lib/mimeapps.py",
			"winapps/wine-run", "winapps/msix-install", "winapps/windows-exe.conf", "winapps/wine-run.desktop", "winapps/msix-install.desktop", "winapps/mimeapps.list",
			"win32/ntsync.conf", "win32/win32-subsystem", "win32/api-tiers.json", "win32/copyright"}, Reads: []string{"source.suite", "wine"}},
		{ID: "windows", WritesRoot: true, Script: "52-windows.sh", Chroot: true, Uses: []string{"windows/kinds.py", "windows/plugins.py", "windows/window.py"}, Reads: []string{"windows"}},
		{ID: "yabridge-ilok", WritesRoot: true, Script: "55-yabridge-ilok.sh", Chroot: true, Uses: []string{"lib/buildroot.sh"}, Reads: []string{"wine.options.yabridge", "wine.options.ilok", "wine.yabridge_version", "source.suite"}},
		{ID: "system", WritesRoot: true, Script: "57-system.sh", Chroot: true, Reads: []string{"system", readOverlay + ":root/usr/libexec/", readOverlay + ":root/usr/share/"}},
		{ID: "apps", WritesRoot: true, Script: "58-apps.sh", Chroot: true, Uses: []string{"lib/seed.py"},
			Reads: []string{"apps.ubuntu", "overlay_files", "remove_packages", "remove_snaps", "shell_steps", "units", readOverlay, readBundles}},
		{ID: "chroot-down", Script: "59-chroot-down.sh"},
		{ID: "manifest", Script: "60-manifest.sh", Uses: []string{"lib/live_layer.py", "lib/software_list.py"}, Reads: []string{readAll}},
		{ID: "live-layer", Script: "65-live-layer.sh"},
		{ID: "boot", Script: "70-boot.sh", Reads: []string{"kernel_params", "system"}},
		{ID: "squash", Script: "80-squash.sh", Uses: []string{"lib/install_sources.py"}, Reads: []string{"legacy.options.blockSize", "legacy.options.compression"}},
		{ID: "iso", Script: "90-iso.sh", Reads: []string{"os.iso_label", "output_iso"}},
		{ID: "verify", Script: "95-verify.sh", Reads: []string{"os.iso_label", "output_iso"}},
	}
	if bootTest {
		// One stage builds the test copy once and runs the boots, side by side when memory allows
		// (U5, D-035). Progress lines name each boot (boot-bios, boot-uefi, ...).
		boots := []string{"bios", "uefi"}
		if floor {
			boots = append(boots, "bios-floor", "uefi-floor")
		}
		s = append(s, Stage{ID: "boot-test", Script: "97-boot-test.sh", Args: boots, Uses: []string{"lib/boot-check.sh"},
			Reads: []string{"output_iso", "legacy.floor_ram_mib", "wine.options"}})
	}
	return s
}

// SimulateStages is the stage list for check --simulate (section 11 check 2): a fresh stock
// root in a separate work directory, apt-get -s, and the binds released again.
func SimulateStages() []Stage {
	all := Stages(false, false)
	pick := func(id string) Stage {
		for _, st := range all {
			if st.ID == id {
				return st
			}
		}
		panic("no stage " + id)
	}
	return []Stage{pick("analyze"), pick("extract"), pick("chroot-up"),
		{ID: "simulate", Script: "sim-apt.sh", Chroot: true, Reads: []string{readAll}}, pick("chroot-down")}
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

// has reports whether stage has any checkpoint, whatever its hash.
func (s State) has(stage string) bool {
	for _, c := range s.Checkpoints {
		if c.Stage == stage {
			return true
		}
	}
	return false
}

// drop removes the checkpoints of the given stages.
func (s *State) drop(stages []Stage) {
	ids := map[string]bool{}
	for _, st := range stages {
		ids[st.ID] = true
	}
	kept := s.Checkpoints[:0]
	for _, c := range s.Checkpoints {
		if !ids[c.Stage] {
			kept = append(kept, c)
		}
	}
	s.Checkpoints = kept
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
	// Disk, when set, records the disk use of each stage that runs (v2 U7).
	Disk *DiskLog

	mu  sync.Mutex
	log io.Writer
	sb  *sandbox
}

// Prepared is an engine and input copied to the build environment.
type Prepared struct {
	EngineDir string // Linux path
	InputFile string // Linux path of build.json
	// InputHash seeds the hash chain. With hash inputs from Prepare each stage then hashes only
	// what it depends on (D-029); without them (tests) every stage hashes InputHash alone.
	InputHash string
	hi        *hashInputs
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
	hi := &hashInputs{raw: b}
	if err := json.Unmarshal(b, &hi.input); err != nil {
		return Prepared{}, err
	}
	ovm := map[string]string{}
	for _, f := range ov {
		ovm[f.Layer+"/"+f.Path] = f.Content
	}
	hi.overlay, hi.ovFiles = digestOverlay(ovm), ovm
	if hi.bundles, err = digestDir(filepath.Join(inDir, "bundles")); err != nil && bundleDir != "" {
		return Prepared{}, err
	}
	for _, sub := range []string{"engine", "input"} {
		dst := path.Join(work, sub)
		if err := host.Check(ctx, r.Host, "rm", "-rf", dst); err != nil {
			return Prepared{}, err
		}
		if err := r.Host.CopyIn(ctx, filepath.Join(tmp, sub), dst); err != nil {
			return Prepared{}, err
		}
	}
	return Prepared{EngineDir: path.Join(work, "engine"), InputFile: path.Join(work, "input", "build.json"), InputHash: "v2", hi: hi}, nil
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

// RunTool runs one engine script that is not a build stage, with no checkpoint (cache.sh). The
// caller holds the lock (Lock) and has prepared the work dir.
func (r *Runner) RunTool(ctx context.Context, p Prepared, id, script string, args ...string) error {
	msg, tail, err := r.runScript(ctx, p, Stage{ID: id, Script: script, Args: args})
	if err != nil {
		if ctx.Err() != nil {
			return ErrCancelled
		}
		return &StageError{Stage: id, Message: msg, LogTail: tail}
	}
	return nil
}

// restartIndex is the first stage a resume must run. Normally that is the first stage whose
// checkpoint does not match. If that stage writes into the root and finished earlier with other
// inputs, the root holds the old choices (installed packages, files), so the resume restarts at
// extract, which makes a fresh root (D-029).
func restartIndex(stages []Stage, hashes []string, state State) int {
	for i, st := range stages {
		if state.done(st.ID, hashes[i]) {
			continue
		}
		if st.WritesRoot && state.has(st.ID) {
			for j, e := range stages {
				if e.ID == "extract" {
					return j
				}
			}
		}
		return i
	}
	return len(stages)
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
	hashes := make([]string, len(stages))
	for i, st := range stages {
		if p.hi != nil {
			nh, err := stageHash(hash, st, p.hi)
			if err != nil {
				return err
			}
			hash = nh
		} else {
			h := sha256.Sum256([]byte(hash + "\x00" + st.ID + "\x00" + strings.Join(st.Args, " ")))
			hash = hex.EncodeToString(h[:])
		}
		hashes[i] = hash
	}
	restartAt := len(stages)
	if r.Resume {
		restartAt = restartIndex(stages, hashes, state)
	}
	for i, st := range stages {
		hash = hashes[i]
		// A chroot stage that will run needs the binds even if chroot-up itself is done.
		needUp := st.Chroot && st.ID != "chroot-up" && !chrootUp
		mustDown := st.ID == "chroot-down" && chrootUp
		if r.Resume && i < restartAt && state.done(st.ID, hash) && !mustDown {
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
		// Later checkpoints describe a root this run will replace.
		state.drop(stages[i:])
		if r.StateFile != "" {
			if err := saveState(r.StateFile, state); err != nil {
				return err
			}
		}
		var msg string
		var tail []string
		err := r.Disk.Stage(ctx, st.ID, func() (e error) {
			msg, tail, e = r.runScript(ctx, p, st)
			return e
		})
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
