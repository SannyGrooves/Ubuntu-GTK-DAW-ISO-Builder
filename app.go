package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"isobuilder/internal/archive"
	"isobuilder/internal/build"
	"isobuilder/internal/compat"
	"isobuilder/internal/diag"
	"isobuilder/internal/github"
	"isobuilder/internal/host"
	"isobuilder/internal/hostselect"
	"isobuilder/internal/preflight"
	"isobuilder/internal/project"
	"isobuilder/internal/recipe"
	"isobuilder/internal/search"
	"isobuilder/internal/system"
	"isobuilder/internal/theme"
	"isobuilder/internal/verify"
	"isobuilder/internal/version"
	"isobuilder/internal/wine"
	"isobuilder/internal/workflow"
)

// App is bound to the frontend. Every exported method is callable from JavaScript as
// window.go.main.App.<Method>. Methods return plain data; errors become rejected promises.
// The work itself lives in internal/workflow, shared with the CLI.
type App struct {
	ctx context.Context

	mu     sync.Mutex
	distro string
	host   host.Adapter
	index  *search.Index
	stale  []string
	gh     *github.Client
	cancel context.CancelFunc
	// emit sends an event to the frontend; replaced in tests.
	emit func(name string, data any)
	// selectHost is replaced in tests.
	selectHost func(ctx context.Context, o hostselect.Options) (host.Adapter, error)
}

// NewApp creates the app.
func NewApp() *App {
	return &App{gh: &github.Client{Token: github.LoadToken}, selectHost: hostselect.Select}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if a.emit == nil {
		a.emit = func(name string, data any) { wruntime.EventsEmit(ctx, name, data) }
	}
}

// AppInfo is shown in the About box.
type AppInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

// Info returns the app name and version.
func (a *App) Info() AppInfo {
	return AppInfo{Name: version.AppName, Version: version.Version, Commit: version.Commit}
}

// PreflightResult is the preflight report or the guidance to set up the build environment.
type PreflightResult struct {
	Report   *preflight.Report `json:"report,omitempty"`
	Guidance string            `json:"guidance,omitempty"`
}

// SetDistro chooses the WSL2 distro used on Windows. Empty means the default distro.
func (a *App) SetDistro(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.distro, a.host = name, nil
}

// Preflight checks the build environment.
func (a *App) Preflight() (PreflightResult, error) {
	h, err := a.adapter()
	if err != nil {
		var g *hostselect.GuidanceError
		if errors.As(err, &g) {
			return PreflightResult{Guidance: g.Error()}, nil
		}
		return PreflightResult{}, err
	}
	rep := preflight.Run(a.context(), h, preflight.Defaults())
	return PreflightResult{Report: &rep}, nil
}

// PickFile opens a native file dialog (page 1: the ISO).
func (a *App) PickFile(title, pattern string) (string, error) {
	return wruntime.OpenFileDialog(a.context(), wruntime.OpenDialogOptions{Title: title, DefaultDirectory: a.dialogDir(true),
		Filters: []wruntime.FileFilter{{DisplayName: pattern, Pattern: pattern}}})
}

// PickFolder opens a native folder dialog (page 1: project and output folders).
func (a *App) PickFolder(title string) (string, error) {
	return wruntime.OpenDirectoryDialog(a.context(), wruntime.OpenDialogOptions{Title: title, DefaultDirectory: a.dialogDir(false), CanCreateDirectories: true})
}

// CreateProject verifies and analyzes the ISO and saves a project (page 1). Progress is sent
// as "progress" events.
func (a *App) CreateProject(o workflow.NewOptions) (project.Project, error) {
	h, err := a.adapter()
	if err != nil {
		return project.Project{}, err
	}
	// Inside WSL2 a user may paste Windows paths (C:\Users\me\a.iso); the build needs Linux ones.
	o.Dir, o.ISO, o.Sums = a.NormalizePath(o.Dir), a.NormalizePath(o.ISO), a.NormalizePath(o.Sums)
	p, _, err := workflow.Create(a.context(), h, o, a.event)
	return p, err
}

// OpenProject loads a project folder; the frontend resumes at p.Page.
func (a *App) OpenProject(dir string) (project.Project, error) { return project.Load(dir) }

// SaveProject validates the basics and saves the project with the page the user is on.
func (a *App) SaveProject(dir string, p project.Project) error {
	if err := workflow.ValidateBasics(p); err != nil {
		return err
	}
	if err := p.Theme.Validate(); err != nil {
		return err
	}
	return project.Save(dir, p, time.Now())
}

// Sources returns the locked official lines for page 2.
func (a *App) Sources(suite string) []string { return recipe.LockedLines(suite) }

// SearchResult is page 3's answer.
type SearchResult struct {
	Results []search.Result `json:"results"`
	Stale   []string        `json:"stale,omitempty"`
}

// SearchUbuntu searches the verified package index of the project's release (page 3). The
// index is fetched once, verified, and cached; offline, the cache is used and marked stale.
func (a *App) SearchUbuntu(suite, q string) (SearchResult, error) {
	ix, stale, err := a.loadIndex(suite)
	if err != nil {
		return SearchResult{}, err
	}
	return SearchResult{Results: ix.Search(q, 50), Stale: stale}, nil
}

func (a *App) loadIndex(suite string) (*search.Index, []string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.index != nil {
		return a.index, a.stale, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, nil, err
	}
	st := &archive.Store{Dir: filepath.Join(cache, "isobuilder", "archive")}
	res, err := st.Refresh(a.context(), suite, "amd64")
	if err != nil {
		return nil, nil, err
	}
	a.index = search.New(res.Packages, search.Options{})
	if res.Stale {
		a.stale = res.Notes
	}
	return a.index, a.stale, nil
}

// SearchGitHub searches repositories (page 4).
func (a *App) SearchGitHub(q string) ([]github.Repo, error) { return a.gh.Search(a.context(), q) }

// PinGitHub returns the current commit of repo's default branch, recorded when selected.
func (a *App) PinGitHub(repo, branch string) (string, error) {
	return a.gh.HeadCommit(a.context(), repo, branch)
}

// SaveToken stores a GitHub token in the OS keyring (never in the project or logs).
func (a *App) SaveToken(t string) error { return github.SaveToken(t) }

// ThemeChoices lists the theme options for page 6 (vendor-named options are never offered).
type ThemeChoices struct {
	Colors          []string `json:"colors"`
	Accents         []string `json:"accents"`
	Opacities       []string `json:"opacities"`
	Schemes         []string `json:"schemes"`
	NautilusStyles  []string `json:"nautilusStyles"`
	ActivitiesIcons []string `json:"activitiesIcons"`
	DockPositions   []string `json:"dockPositions"`
	// "Background select" and "Change icon pack".
	Backgrounds []theme.Choice `json:"backgrounds"`
	IconPacks   []theme.Choice `json:"iconPacks"`
	// Taken over from Nix-DAW-OS (D-048).
	Fonts           []theme.Pick          `json:"fonts"`
	MonoFonts       []theme.Pick          `json:"monoFonts"`
	Cursors         []theme.Pick          `json:"cursors"`
	GlassStrengths  []theme.GlassStrength `json:"glassStrengths"`
	TerminalSchemes []theme.Scheme        `json:"terminalSchemes"`
	DockApps        []theme.DockChoice    `json:"dockApps"`
	// The finished system (D-049).
	Languages []system.Language `json:"languages"`
}

// ThemeOptions returns the page 6 choices for the ISO's release.
func (a *App) ThemeOptions(release string) ThemeChoices {
	return ThemeChoices{Colors: theme.Colors, Accents: theme.Accents, Opacities: theme.Opacities, Schemes: theme.Schemes,
		NautilusStyles: theme.NautilusStyles, ActivitiesIcons: theme.ActivitiesIcons, DockPositions: theme.DockPositions,
		Backgrounds: theme.Backgrounds(), IconPacks: theme.IconPacks(),
		Fonts: theme.Fonts, MonoFonts: theme.MonoFonts, Cursors: theme.Cursors, GlassStrengths: theme.GlassStrengths,
		TerminalSchemes: theme.TerminalSchemes(), DockApps: theme.DockChoices(release), Languages: system.Languages}
}

// ThemeAddons lists the "Theme addon" page (page 7): every add-on from
// docs/whitesur-addons-report.md, with whether it can be installed on this release and Shell.
func (a *App) ThemeAddons(release, shellMajor string) ([]theme.Addon, error) {
	pins, err := theme.LoadPins()
	if err != nil {
		return nil, err
	}
	return theme.Addons(pins, release, shellMajor), nil
}

// Check runs the compatibility checks (page 5 live status, page 9).
func (a *App) Check(dir string) ([]compat.Finding, error) {
	p, err := project.Load(dir)
	if err != nil {
		return nil, err
	}
	res, err := recipe.Generate(p)
	if err != nil {
		return nil, err
	}
	var o compat.Options
	a.mu.Lock()
	if a.index != nil {
		o.Index = a.index
	}
	a.mu.Unlock()
	return compat.Static(p, res, o), nil
}

// WineVersions lists the Wine versions of the ISO's release (page 6).
func (a *App) WineVersions(release string) wine.VersionList { return wine.Versions(release) }

// ApplyFix applies a one-click fix (page 9) and saves the project.
func (a *App) ApplyFix(dir, action string) (project.Project, error) {
	p, err := project.Load(dir)
	if err != nil {
		return p, err
	}
	if err := compat.Apply(&p, action); err != nil {
		return p, err
	}
	return p, project.Save(dir, p, time.Now())
}

// Simulate runs apt-get -s in a stock root (page 9, optional; takes minutes).
func (a *App) Simulate(dir string) ([]compat.Finding, error) {
	h, err := a.adapter()
	if err != nil {
		return nil, err
	}
	return workflow.Simulate(a.context(), h, dir, a.event)
}

// Gate returns everything page 10 shows.
func (a *App) Gate(dir string) (workflow.Gate, error) {
	g, _, err := workflow.Open(dir)
	if err != nil && g.Project.ID != "" && len(g.Problems) > 0 {
		return g, nil // the page lists the problems
	}
	return g, err
}

// ConfirmRecipe writes build-recipe.yml when the tick is set and token matches the shown bytes.
func (a *App) ConfirmRecipe(dir, token string, ticked bool) (string, error) {
	return workflow.Confirm(dir, token, ticked)
}

// BuildDone is sent as the "build-done" event.
type BuildDone struct {
	Report  verify.Report `json:"report"`
	Error   string        `json:"error,omitempty"`
	Code    int           `json:"code"`
	Summary string        `json:"summary"`
}

// StartBuild runs the build in the background (page 11). Progress arrives as "progress"
// events and the end as one "build-done" event.
func (a *App) StartBuild(dir string, resume, bootTest bool) error {
	h, err := a.adapter()
	if err != nil {
		return err
	}
	a.mu.Lock()
	if a.cancel != nil {
		a.mu.Unlock()
		return errors.New("a build is already running")
	}
	ctx, cancel := context.WithCancel(a.context())
	a.cancel = cancel
	a.mu.Unlock()
	go func() {
		rep, err := workflow.Build(ctx, h, dir, workflow.BuildOptions{Resume: resume, BootTest: bootTest, FloorBoot: bootTest, OnEvent: a.event})
		a.mu.Lock()
		a.cancel = nil
		a.mu.Unlock()
		cancel()
		d := BuildDone{Report: rep, Code: workflow.Code(err), Summary: workflow.ReportSummary(rep)}
		if err != nil {
			d.Error = err.Error()
		}
		a.send("build-done", d)
	}()
	return nil
}

// CancelBuild cancels the running build; the binds are released before anything is removed.
func (a *App) CancelBuild() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
	}
}

// Result is page 12.
type Result struct {
	ISO    string        `json:"iso"`
	SHA256 string        `json:"sha256"`
	Report verify.Report `json:"report"`
}

// LastResult reads the output ISO's checksum file and verify.json.
func (a *App) LastResult(dir string) (Result, error) {
	p, err := project.Load(dir)
	if err != nil {
		return Result{}, err
	}
	r := Result{ISO: filepath.Join(p.OutputDir, fmt.Sprintf("%s-%s-amd64.iso", p.ID, p.Version))}
	// A build that stopped half way leaves no ISO; do not show a path that is not there.
	if _, err := os.Stat(r.ISO); errors.Is(err, os.ErrNotExist) {
		r.ISO = ""
	}
	if b, err := os.ReadFile(r.ISO + ".sha256"); err == nil && len(b) >= 64 {
		r.SHA256 = string(b[:64])
	}
	if b, err := os.ReadFile(filepath.Join(dir, p.ID, "verify.json")); err == nil {
		_ = json.Unmarshal(b, &r.Report)
	}
	return r, nil
}

// DiagnosticsBundle writes the redacted bundle next to the project and returns its path.
func (a *App) DiagnosticsBundle(dir string) (string, error) {
	p, err := project.Load(dir)
	if err != nil {
		return "", err
	}
	var secrets []string
	if t, err := github.LoadToken(); err == nil && t != "" {
		secrets = append(secrets, t)
	}
	now := time.Now()
	out := filepath.Join(dir, "diagnostics-"+now.Format("20060102-150405")+".zip")
	f, err := os.Create(out)
	if err != nil {
		return "", err
	}
	_, err = diag.Write(f, diag.Options{ProjectDir: dir, OSID: p.ID, Secrets: secrets, Now: now})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return out, err
}

func (a *App) event(ev build.Event) { a.send("progress", ev) }

func (a *App) send(name string, data any) {
	if a.emit != nil {
		a.emit(name, data)
	}
}

func (a *App) adapter() (host.Adapter, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.host != nil {
		return a.host, nil
	}
	sel := a.selectHost
	if sel == nil {
		sel = hostselect.Select
	}
	h, err := sel(a.context(), hostselect.Options{Distro: a.distro})
	if err != nil {
		return nil, err
	}
	a.host = h
	return h, nil
}

func (a *App) context() context.Context {
	if a.ctx == nil {
		return context.Background()
	}
	return a.ctx
}
