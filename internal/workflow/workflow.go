// Package workflow holds the operations the wizard (app.go) and the CLI share: create a
// project from a stock ISO, open the confirmation gate, write the recipe, build, verify and
// simulate. Both front ends call these, so the same project folder works in either.
package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"isobuilder/internal/build"
	"isobuilder/internal/bundle"
	"isobuilder/internal/compat"
	"isobuilder/internal/exitcode"
	"isobuilder/internal/github"
	"isobuilder/internal/host"
	"isobuilder/internal/isoinfo"
	"isobuilder/internal/overlay"
	"isobuilder/internal/preflight"
	"isobuilder/internal/project"
	"isobuilder/internal/recipe"
	"isobuilder/internal/theme"
	"isobuilder/internal/verify"
	"isobuilder/internal/windows"
)

// Error carries the documented exit code (docs/exit-codes.md).
type Error struct {
	Code int
	Err  error
}

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

func fail(code int, err error) error { return &Error{Code: code, Err: err} }

// Code returns the exit code for err (OK for nil, Failure for an uncoded error).
func Code(err error) int {
	if err == nil {
		return exitcode.OK
	}
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	if errors.Is(err, build.ErrCancelled) || errors.Is(err, context.Canceled) {
		return exitcode.Cancelled
	}
	return exitcode.Failure
}

// NewOptions are the page 1 inputs.
type NewOptions struct {
	Dir, ISO, Sums, Name, ID, Label string
}

// Create verifies and analyzes the stock ISO in the build environment and saves a project
// with the section 2 defaults for its release (wizard page 1, CLI new).
func Create(ctx context.Context, a host.Adapter, o NewOptions, onEvent func(build.Event)) (project.Project, isoinfo.Analysis, error) {
	var an isoinfo.Analysis
	p := project.New(o.Name, o.ID, "24.04", time.Now())
	if err := ValidateBasics(p); err != nil {
		return p, an, fail(exitcode.ValidationFailed, err)
	}
	wd, err := a.WorkDir(ctx)
	if err != nil {
		return p, an, fail(exitcode.PreflightFailed, err)
	}
	p.WorkDir = path.Join(wd, o.ID)
	p.OutputDir, _ = filepath.Abs(filepath.Join(o.Dir, "output"))
	absISO, _ := filepath.Abs(o.ISO)
	in := build.Input{Work: p.WorkDir, OS: recipe.OS{ID: o.ID}}
	if in.Source.ISO, err = a.ToLinuxPath(absISO); err != nil {
		return p, an, fail(exitcode.ValidationFailed, err)
	}
	if o.Sums != "" {
		s, _ := filepath.Abs(o.Sums)
		in.Source.Sums, _ = a.ToLinuxPath(s)
	}
	r := &build.Runner{Host: a, OnEvent: onEvent}
	if err := r.Lock(ctx, p.WorkDir); err != nil {
		return p, an, fail(lockExit(err), err)
	}
	defer r.Unlock()
	prep, err := r.Prepare(ctx, p.WorkDir, in, nil, "")
	if err != nil {
		return p, an, fail(exitcode.BuildFailed, err)
	}
	stages := []build.Stage{{ID: "verify-source", Script: "05-verify.sh"}, {ID: "analyze", Script: "00-analyze.sh"}}
	if err := r.Run(ctx, prep, stages); err != nil {
		var se *build.StageError
		if errors.As(err, &se) && se.Stage == "verify-source" {
			return p, an, fail(exitcode.SourceIntegrity, err)
		}
		return p, an, fail(buildExit(err), err)
	}
	ab, err := build.ReadReport(ctx, a, p.WorkDir, "analysis.json")
	if err != nil {
		return p, an, fail(exitcode.BuildFailed, err)
	}
	if err := json.Unmarshal(ab, &an); err != nil {
		return p, an, fail(exitcode.Internal, err)
	}
	vb, _ := build.ReadReport(ctx, a, p.WorkDir, "iso-verify.json")
	var v struct{ SHA256, Signature string }
	_ = json.Unmarshal(vb, &v)
	fresh := project.New(o.Name, o.ID, an.Release, time.Now())
	fresh.WorkDir, fresh.OutputDir = p.WorkDir, p.OutputDir
	fresh.Source = project.Source{ISO: absISO, SHA256: v.SHA256, SignatureOK: v.Signature == "passed", Release: an.Release, Suite: an.Suite,
		ShellMajor: an.GnomeShellMajor, PreemptDynamic: an.HasPreemptDynamic(), NTSync: an.NTSync(), VolumeID: an.VolumeID, InstallSources: an.InstallSourcesForm}
	fresh.ISOLabel = o.Label
	if fresh.ISOLabel == "" {
		fresh.ISOLabel = DefaultLabel(o.Name, an.Release)
	}
	fresh.Page = 2
	if err := project.Save(o.Dir, fresh, time.Now()); err != nil {
		return fresh, an, fail(exitcode.Failure, err)
	}
	return fresh, an, nil
}

// DefaultLabel is the page 1 ISO label default: the name's ASCII plus the release.
func DefaultLabel(name, release string) string {
	var b strings.Builder
	for _, r := range name {
		if r < 128 && (r == ' ' || r == '.' || r == '_' || r == '-' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z') {
			b.WriteRune(r)
		}
	}
	l := strings.TrimSpace(b.String()) + " " + release
	if len(l) > recipe.MaxLabel {
		l = strings.TrimSpace(l[:recipe.MaxLabel])
	}
	return strings.TrimRight(l, ". ")
}

// ValidateBasics checks the os.* fields before anything runs.
func ValidateBasics(p project.Project) error {
	p.Source.SHA256 = strings.Repeat("0", 64)
	p.Source.Suite, p.ISOLabel = "noble", "x"
	res, err := recipe.Generate(p)
	if err != nil {
		return err
	}
	var ve *recipe.ValidationError
	if err := recipe.Validate(res.Recipe); errors.As(err, &ve) {
		for _, pr := range ve.Problems {
			if strings.HasPrefix(pr, "os.") {
				return err
			}
		}
	}
	return nil
}

// Gate is everything page 10 shows before the recipe is written (rule 3).
type Gate struct {
	Project  project.Project  `json:"project"`
	Recipe   string           `json:"recipe"`
	Overlay  []overlay.File   `json:"overlay"`
	Steps    []recipe.Step    `json:"steps"`
	Pins     []recipe.Pin     `json:"pins"`
	Findings []compat.Finding `json:"findings"`
	Blocked  bool             `json:"blocked"`
	Token    string           `json:"token"`   // sha256 of Recipe; Confirm must send it back
	Written  bool             `json:"written"` // build-recipe.yml equals Recipe
	Problems []string         `json:"problems,omitempty"`
}

// Open loads the project and generates the gate.
func Open(dir string) (Gate, recipe.Result, error) {
	var g Gate
	p, err := project.Load(dir)
	if err != nil {
		return g, recipe.Result{}, fail(exitcode.ValidationFailed, err)
	}
	if p.Packages.Snapshot == "" {
		// The apt snapshot defaults to the moment the recipe is first shown, and is saved so the
		// confirmed recipe and every rebuild use the same archive state (D-031).
		now := time.Now().UTC()
		p.Packages.Snapshot = now.Format(project.SnapshotFormat)
		if err := project.Save(dir, p, now); err != nil {
			return g, recipe.Result{}, fail(exitcode.Failure, err)
		}
	}
	g.Project = p
	res, err := recipe.Generate(p)
	if err != nil {
		return g, res, fail(exitcode.ValidationFailed, err)
	}
	if err := recipe.Validate(res.Recipe); err != nil {
		var ve *recipe.ValidationError
		if errors.As(err, &ve) {
			g.Problems = ve.Problems
		}
		return g, res, fail(exitcode.ValidationFailed, err)
	}
	b, err := recipe.Marshal(res.Recipe)
	if err != nil {
		return g, res, fail(exitcode.Internal, err)
	}
	g.Recipe, g.Overlay, g.Steps, g.Pins = string(b), res.Overlay.Sorted(), res.Recipe.Steps, res.Recipe.Pins
	g.Findings = compat.Static(p, res)
	g.Blocked = compat.HasErrors(g.Findings)
	g.Token = recipe.Confirm(b).SHA256
	if w, err := os.ReadFile(filepath.Join(dir, p.ID, recipe.FileName)); err == nil && string(w) == string(b) {
		g.Written = true
	}
	return g, res, nil
}

// Confirm writes build-recipe.yml only if the user ticked the box on the exact bytes shown.
func Confirm(dir, token string, ticked bool) (string, error) {
	g, _, err := Open(dir)
	if err != nil {
		return "", err
	}
	if g.Blocked {
		return "", fail(exitcode.CompatErrors, errors.New("the compatibility check has errors; fix them on page 9 first"))
	}
	if !ticked {
		return "", fail(exitcode.NotConfirmed, errors.New(`tick "I have checked this recipe" first`))
	}
	tok := recipe.Confirm([]byte(g.Recipe))
	if tok.SHA256 != token {
		return "", fail(exitcode.NotConfirmed, errors.New("the recipe changed since it was shown; check it again"))
	}
	p, err := recipe.Write(dir, g.Project.ID, []byte(g.Recipe), &tok)
	if err != nil {
		return "", fail(exitcode.NotConfirmed, err)
	}
	return p, nil
}

// Paths are the build paths in the build environment.
func Paths(a host.Adapter, p project.Project) (build.Paths, error) {
	iso, err := a.ToLinuxPath(p.Source.ISO)
	if err != nil {
		return build.Paths{}, err
	}
	name := fmt.Sprintf("%s-%s-amd64.iso", p.ID, p.Version)
	paths := build.Paths{Work: p.WorkDir, ISO: iso, OutputISO: path.Join(p.WorkDir, "out", name)}
	if p.Theme.Wallpaper && p.Theme.Backdrop() == theme.BackgroundCustom && p.Theme.BackgroundFile != "" {
		if paths.BackgroundFile, err = a.ToLinuxPath(p.Theme.BackgroundFile); err != nil {
			return build.Paths{}, fmt.Errorf("background picture: %w", err)
		}
	}
	if p.Theme.Pack() == theme.IconsIcons27 && p.Theme.IconFolder != "" {
		if paths.IconFolder, err = a.ToLinuxPath(p.Theme.IconFolder); err != nil {
			return build.Paths{}, fmt.Errorf("icon folder: %w", err)
		}
	}
	if p.Theme.Pack() == theme.IconsCustom && p.Theme.IconZip != "" {
		if paths.IconZip, err = a.ToLinuxPath(p.Theme.IconZip); err != nil {
			return build.Paths{}, fmt.Errorf("icon zip: %w", err)
		}
	}
	if p.Theme.GrubTheme && p.Theme.GrubBackground != "" {
		if paths.GrubBackground, err = a.ToLinuxPath(p.Theme.GrubBackground); err != nil {
			return build.Paths{}, fmt.Errorf("boot menu picture: %w", err)
		}
	}
	if p.System.Branding && p.System.Logo != "" {
		if paths.Logo, err = a.ToLinuxPath(p.System.Logo); err != nil {
			return build.Paths{}, fmt.Errorf("logo: %w", err)
		}
	}
	if p.Wine.Enabled {
		paths.Windows = map[string]string{}
		for _, it := range append(append([]windows.Item(nil), p.Windows.Installers...), p.Windows.Programs...) {
			if paths.Windows[it.Source], err = a.ToLinuxPath(it.Source); err != nil {
				return build.Paths{}, fmt.Errorf("Windows file %s: %w", it.File, err)
			}
		}
	}
	return paths, nil
}

// BuildOptions for Build.
type BuildOptions struct {
	Resume, BootTest bool
	// FloorBoot adds the constrained boot pair at the legacy hardware floor (section 9).
	FloorBoot bool
	// KeepWork keeps the boot-test copy of the ISO after a finished build (v2 U7).
	KeepWork bool
	OnEvent  func(build.Event)
	Bundles  func(ctx context.Context, p project.Project) ([]build.Bundle, string, error) // tests replace it
}

// Build runs the stage graph for a confirmed recipe, copies the ISO out and verifies it.
func Build(ctx context.Context, a host.Adapter, dir string, o BuildOptions) (verify.Report, error) {
	var rep verify.Report
	g, res, err := Open(dir)
	if err != nil {
		return rep, err
	}
	p := g.Project
	if !g.Written {
		return rep, fail(exitcode.NotConfirmed, errors.New("the project changed since build-recipe.yml was confirmed, or it was never written: confirm the recipe first (rule 3)"))
	}
	if g.Blocked {
		return rep, fail(exitcode.CompatErrors, errors.New("the compatibility check has errors"))
	}
	paths, err := Paths(a, p)
	if err != nil {
		return rep, fail(exitcode.ValidationFailed, err)
	}
	// Fail now, not minutes into the build, when a chosen file is not there.
	picked := []struct{ what, test, path, page string }{{"background picture", "-f", paths.BackgroundFile, "6"}, {"icon folder", "-d", paths.IconFolder, "6"},
		{"icon zip", "-f", paths.IconZip, "6"}, {"boot menu picture", "-f", paths.GrubBackground, "7"}, {"logo", "-f", paths.Logo, "6"}}
	for _, it := range slices.Sorted(maps.Values(paths.Windows)) {
		picked = append(picked, struct{ what, test, path, page string }{"Windows file", "-f", it, "5"})
	}
	for _, f := range picked {
		if f.path == "" {
			continue
		}
		if _, err := host.Output(ctx, a, "test", f.test, f.path); err != nil {
			return rep, fail(exitcode.ValidationFailed, fmt.Errorf("%s not found: %s (pick it again on page %s)", f.what, f.path, f.page))
		}
	}
	fetch := o.Bundles
	if fetch == nil {
		fetch = FetchBundles
	}
	bundles, bundleDir, err := fetch(ctx, p)
	if err != nil {
		return rep, fail(exitcode.NetworkFailed, err)
	}
	if bundleDir != "" {
		defer os.RemoveAll(bundleDir)
	}
	in, err := build.MakeInput(res, p, paths, bundles)
	if err != nil {
		return rep, fail(exitcode.Internal, err)
	}
	pdir := filepath.Join(dir, p.ID)
	r := &build.Runner{Host: a, StateFile: filepath.Join(pdir, "build-state.json"), LogFile: filepath.Join(pdir, "build.log"),
		OnEvent: o.OnEvent, Resume: o.Resume, BootTest: o.BootTest}
	if err := r.Lock(ctx, paths.Work); err != nil {
		return rep, fail(lockExit(err), err)
	}
	defer r.Unlock()
	prep, err := r.Prepare(ctx, paths.Work, in, res.Overlay, bundleDir)
	if err != nil {
		return rep, fail(exitcode.BuildFailed, err)
	}
	plan, planned := diskPlan(ctx, a, paths.Work, in, o.BootTest)
	if planned {
		res := preflight.CheckBuildDisk(ctx, a, paths.Work, plan)
		st := map[preflight.Status]string{preflight.Pass: "passed", preflight.Fail: "failed"}[res.Status]
		if st == "" {
			st = "warning"
		}
		emit(o.OnEvent, build.Event{Stage: "disk-plan", Status: st, Message: res.Detail})
		if res.Status == preflight.Fail {
			return rep, fail(exitcode.PreflightFailed, fmt.Errorf("%s: %s %s", res.Title, res.Detail, res.Fix))
		}
	}
	r.Disk = &build.DiskLog{Host: a, Path: path.Dir(paths.Work), StartKiB: preflight.WorkUsedKiB(ctx, a, paths.Work)}
	r.Disk.Start(ctx)
	runErr := r.Run(ctx, prep, build.Stages(o.BootTest, o.FloorBoot))
	defer writeDiskReport(filepath.Join(pdir, "disk.json"), plan, planned, r.Disk)
	if runErr != nil {
		return rep, fail(buildExit(runErr), runErr)
	}
	// The test copy goes first, so the copy of the ISO to the output folder reuses its space
	// when both are on one disk (Linux).
	if o.BootTest && !o.KeepWork {
		cleanBootTestCopy(ctx, a, paths.Work, o.OnEvent)
	}
	dst := filepath.Join(p.OutputDir, path.Base(paths.OutputISO))
	if err := r.Disk.Stage(ctx, "copy-out", func() error { return a.CopyOut(ctx, paths.OutputISO, dst) }); err != nil {
		return rep, fail(exitcode.BuildFailed, fmt.Errorf("copy out: %w", err))
	}
	_ = a.CopyOut(ctx, paths.OutputISO+".sha256", dst+".sha256")
	rep = Verify(ctx, a, p, res.Recipe, dir, o.BootTest, o.FloorBoot)
	record(ctx, a, dir, g, dst, rep, o.OnEvent)
	if c := ReportCode(rep); c != exitcode.OK {
		return rep, fail(c, errors.New(ReportSummary(rep)))
	}
	return rep, nil
}

// lockExit maps a Lock error to an exit code.
func lockExit(err error) int {
	var le *build.LockedError
	switch {
	case errors.As(err, &le):
		return exitcode.Busy
	case errors.Is(err, context.Canceled):
		return exitcode.Cancelled
	}
	return exitcode.BuildFailed
}

func buildExit(err error) int {
	if errors.Is(err, build.ErrCancelled) {
		return exitcode.Cancelled
	}
	var se *build.StageError
	if errors.As(err, &se) {
		if c := se.Entry().Exit; c != exitcode.OK {
			return c
		}
	}
	return exitcode.BuildFailed
}

// Verify evaluates the reports of the last build and writes <project>/<os-id>/verify.json.
func Verify(ctx context.Context, a host.Adapter, p project.Project, r recipe.Recipe, dir string, boot, floor bool) verify.Report {
	var rep verify.Report
	work := p.WorkDir
	sb, err := build.ReadReport(ctx, a, work, "verify-structure.txt")
	if err != nil {
		rep.Add(verify.Check{ID: "iso-structure", Group: "iso", Status: verify.NotRun, Detail: err.Error()})
	}
	for _, c := range verify.ParseStructure(sb) {
		rep.Add(c)
	}
	fws := []string{"bios", "uefi"}
	if floor {
		fws = append(fws, "bios-floor", "uefi-floor")
	}
	// The boots the last boot test ran (boot-matrix.json, U5), so a later verify does not
	// mix in results from an earlier run with other boots.
	if b, err := build.ReadReport(ctx, a, work, "boot-matrix.json"); err == nil && boot {
		var m struct {
			Boots string `json:"boots"`
		}
		if json.Unmarshal(b, &m) == nil && len(strings.Fields(m.Boots)) > 0 {
			fws = strings.Fields(m.Boots)
		}
	}
	for _, fw := range fws {
		if !boot {
			rep.Add(verify.Check{ID: fw + ":boot", Group: "boot", Status: verify.NotRun, Detail: "boot test switched off"})
			continue
		}
		var br *verify.BootResult
		if b, err := build.ReadReport(ctx, a, work, "boot-"+fw+".json"); err == nil {
			br = &verify.BootResult{}
			_ = json.Unmarshal(b, br)
		}
		serial, _ := build.ReadReport(ctx, a, work, "serial-"+fw+".log")
		for _, c := range verify.Evaluate(fw, br, verify.ParseSerial(string(serial)), r) {
			rep.Add(c)
		}
	}
	rep.Add(verify.Install())
	_ = project.AtomicWrite(filepath.Join(dir, p.ID, "verify.json"), rep.Marshal(), 0o644)
	return rep
}

// ReportCode maps a verification report to its exit code.
func ReportCode(rep verify.Report) int {
	switch {
	case rep.Count(verify.Failed) > 0:
		return exitcode.VerifyFailed
	case rep.Incomplete() > 0:
		// Only required checks count: hardware-only and manual checks are expected not to run
		// in a VM, and the report still lists them with their reasons (D-035).
		return exitcode.VerifyIncomplete
	}
	return exitcode.OK
}

// ReportSummary is the one-line result.
func ReportSummary(rep verify.Report) string {
	out := fmt.Sprintf("Verification: %d passed, %d failed, %d not run", rep.Count(verify.Passed), rep.Count(verify.Failed), rep.Count(verify.NotRun))
	if n := rep.Count(verify.NotReady); n > 0 {
		out += fmt.Sprintf(", %d not ready", n)
	}
	if n := rep.Incomplete(); n > 0 {
		out += fmt.Sprintf(" (%d required)", n)
	} else if rep.Count(verify.NotRun) > 0 {
		out += " (hardware-only or manual)"
	}
	return out + "."
}

// FetchBundles downloads the selected GitHub apps on the host (section 6).
func FetchBundles(ctx context.Context, p project.Project) ([]build.Bundle, string, error) {
	if len(p.GitHubApps) == 0 {
		return nil, "", nil
	}
	dir, err := os.MkdirTemp("", "isobuilder-bundles-")
	if err != nil {
		return nil, "", err
	}
	c := &github.Client{Token: github.LoadToken}
	m, err := bundle.Download(ctx, c, p.GitHubApps, dir, bundle.DefaultCapBytes, time.Now())
	if err != nil {
		os.RemoveAll(dir)
		return nil, "", err
	}
	var out []build.Bundle
	for _, b := range m.Bundles {
		out = append(out, build.Bundle{Repo: b.Repo, Commit: b.Commit, Licence: b.Licence, File: b.File, SHA256: b.SHA256})
	}
	return out, dir, nil
}

// Simulate runs section 11 check 2 in <work>-simulate, never in the build's own root.
func Simulate(ctx context.Context, a host.Adapter, dir string, onEvent func(build.Event)) ([]compat.Finding, error) {
	g, res, err := Open(dir)
	if err != nil && g.Project.ID == "" {
		return nil, err
	}
	p := g.Project
	paths, err := Paths(a, p)
	if err != nil {
		return nil, fail(exitcode.ValidationFailed, err)
	}
	paths.Work += "-simulate"
	paths.OutputISO = path.Join(paths.Work, "out", path.Base(paths.OutputISO))
	in, err := build.MakeInput(res, p, paths, nil)
	if err != nil {
		return nil, fail(exitcode.Internal, err)
	}
	pdir := filepath.Join(dir, p.ID)
	r := &build.Runner{Host: a, StateFile: filepath.Join(pdir, "simulate-state.json"), LogFile: filepath.Join(pdir, "simulate.log"), OnEvent: onEvent}
	if err := r.Lock(ctx, paths.Work); err != nil {
		return nil, fail(lockExit(err), err)
	}
	defer r.Unlock()
	prep, err := r.Prepare(ctx, paths.Work, in, res.Overlay, "")
	if err != nil {
		return nil, fail(exitcode.BuildFailed, err)
	}
	if err := r.Run(ctx, prep, build.SimulateStages()); err != nil {
		return nil, fail(buildExit(err), err)
	}
	out, err := build.ReadReport(ctx, a, paths.Work, "apt-sim.txt")
	if err != nil {
		return nil, fail(exitcode.BuildFailed, err)
	}
	rc, _ := build.ReadReport(ctx, a, paths.Work, "apt-sim.exit")
	fs := compat.ParseAptSimulation(string(out), strings.TrimSpace(string(rc)) == "0")
	if p.Wine.Enabled {
		fs = append(fs, compat.Finding{ID: "CMP-APT-WINE", Check: 2, Severity: compat.Info,
			Message: "Wine packages were not simulated here; the build checks their exact versions against the WineHQ index in the wine stage."})
	}
	if len(fs) == 0 {
		fs = append(fs, compat.Finding{ID: "CMP-APT-OK", Check: 2, Severity: compat.Info, Message: "apt can install the selection in the stock image."})
	}
	return fs, nil
}

// Cache exports the project's build cache to hostFile, or imports it from there (v2 U4, D-031):
// one archive with a checksum list, so a machine that cannot reach WineHQ or GitHub can build
// from what another machine fetched. op is "export" or "import".
func Cache(ctx context.Context, a host.Adapter, dir, op, hostFile string, onEvent func(build.Event)) error {
	if op != "export" && op != "import" {
		return fail(exitcode.Usage, fmt.Errorf("cache: %q is neither export nor import", op))
	}
	_, res, err := Open(dir)
	if err != nil {
		return err
	}
	p, err := project.Load(dir)
	if err != nil {
		return fail(exitcode.ValidationFailed, err)
	}
	paths, err := Paths(a, p)
	if err != nil {
		return fail(exitcode.ValidationFailed, err)
	}
	in, err := build.MakeInput(res, p, paths, nil)
	if err != nil {
		return fail(exitcode.Internal, err)
	}
	r := &build.Runner{Host: a, LogFile: filepath.Join(dir, p.ID, "cache.log"), OnEvent: onEvent}
	if err := r.Lock(ctx, paths.Work); err != nil {
		return fail(lockExit(err), err)
	}
	defer r.Unlock()
	prep, err := r.Prepare(ctx, paths.Work, in, nil, "")
	if err != nil {
		return fail(exitcode.BuildFailed, err)
	}
	if op == "import" {
		src, err := a.ToLinuxPath(hostFile)
		if err != nil {
			return fail(exitcode.ValidationFailed, err)
		}
		if err := r.RunTool(ctx, prep, "cache", "cache.sh", "import", src); err != nil {
			return fail(buildExit(err), err)
		}
		return nil
	}
	tmp := path.Join(paths.Work, "cache-export.tar")
	if err := r.RunTool(ctx, prep, "cache", "cache.sh", "export", tmp); err != nil {
		return fail(buildExit(err), err)
	}
	if err := a.CopyOut(ctx, tmp, hostFile); err != nil {
		return fail(exitcode.Failure, fmt.Errorf("copy out: %w", err))
	}
	_, _ = a.Run(ctx, host.Command{Args: []string{"rm", "-f", tmp}, Root: true})
	return nil
}
