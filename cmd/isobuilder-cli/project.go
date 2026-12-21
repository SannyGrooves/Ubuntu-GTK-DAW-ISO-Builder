package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"isobuilder/internal/build"
	"isobuilder/internal/compat"
	"isobuilder/internal/diag"
	"isobuilder/internal/exitcode"
	"isobuilder/internal/github"
	"isobuilder/internal/host"
	"isobuilder/internal/project"
	"isobuilder/internal/verify"
	"isobuilder/internal/workflow"
)

func (e *env) host(ctx context.Context, distro string) (host.Adapter, int) {
	a, err := e.selectHost(ctx, distro)
	if err != nil {
		fmt.Fprintln(e.stderr, err)
		return nil, exitcode.PreflightFailed
	}
	return a, 0
}

func (e *env) events(ev build.Event) {
	if ev.Status == "log" {
		if os.Getenv("ISOBUILDER_VERBOSE") != "" {
			fmt.Fprintf(e.stderr, "      %s\n", ev.Message)
		}
		return
	}
	fmt.Fprintf(e.stdout, "%s [%-7s] %-14s %s\n", ev.Time.Format("15:04:05"), ev.Status, ev.Stage, ev.Message)
}

// failed prints err and returns its exit code.
func (e *env) failed(err error) int {
	fmt.Fprintln(e.stderr, err)
	return workflow.Code(err)
}

// cmdNew creates a project from a stock ISO: verify, analyze, defaults (wizard page 1).
func cmdNew(ctx context.Context, e *env, args []string) int {
	fs := newFlags("new", e)
	var o workflow.NewOptions
	fs.StringVar(&o.Dir, "project", "", "project folder (created)")
	fs.StringVar(&o.ISO, "iso", "", "stock Ubuntu Desktop ISO")
	fs.StringVar(&o.Sums, "sums", "", "SHA256SUMS (default: next to the ISO)")
	fs.StringVar(&o.Name, "name", "", "OS name")
	fs.StringVar(&o.ID, "id", "", "OS id (lower-case letters, digits, '-')")
	fs.StringVar(&o.Label, "label", "", "ISO volume label (default: name + release, at most 32 characters)")
	distro := fs.String("distro", "", "WSL2 distro (Windows)")
	if err := fs.Parse(args); err != nil || o.Dir == "" || o.ISO == "" || o.Name == "" || o.ID == "" {
		fmt.Fprintln(e.stderr, "new needs --project, --iso, --name and --id")
		return exitcode.Usage
	}
	a, code := e.host(ctx, *distro)
	if a == nil {
		return code
	}
	p, an, err := workflow.Create(ctx, a, o, e.events)
	if err != nil {
		return e.failed(err)
	}
	sig := "failed"
	if p.Source.SignatureOK {
		sig = "passed"
	}
	fmt.Fprintf(e.stdout, "\nProject %s: Ubuntu %s (%s), GNOME Shell %s, signature %s.\nNext: isobuilder-cli generate --project %s\n",
		o.Dir, an.Release, an.Suite, an.GnomeShellMajor, sig, o.Dir)
	return exitcode.OK
}

// cmdGenerate prints the recipe and overlay files (the gate), and writes only with --confirm.
func cmdGenerate(ctx context.Context, e *env, args []string) int {
	fs := newFlags("generate", e)
	dir := fs.String("project", "", "project folder")
	confirm := fs.Bool("confirm", false, "I have checked this recipe: write build-recipe.yml")
	showOverlay := fs.Bool("show-files", true, "print every generated overlay file")
	if err := fs.Parse(args); err != nil || *dir == "" {
		return exitcode.Usage
	}
	g, _, err := workflow.Open(*dir)
	if err != nil {
		return e.failed(err)
	}
	fmt.Fprint(e.stdout, g.Recipe)
	if *showOverlay {
		for _, f := range g.Overlay {
			fmt.Fprintf(e.stdout, "\n# ---- %s (%s, %s, %s) ----\n%s", f.Path, f.Mode, f.Feature, f.Layer, f.Content)
		}
	}
	printFindings(e, g.Findings)
	if g.Blocked {
		return exitcode.CompatErrors
	}
	if !*confirm {
		fmt.Fprintln(e.stderr, "\nNot written. Check the recipe and files above, then run again with --confirm.")
		return exitcode.NotConfirmed
	}
	path, err := workflow.Confirm(*dir, g.Token, true)
	if err != nil {
		return e.failed(err)
	}
	fmt.Fprintf(e.stderr, "\nWrote %s\n", path)
	return exitcode.OK
}

func printFindings(e *env, fs []compat.Finding) {
	if len(fs) == 0 {
		return
	}
	fmt.Fprintln(e.stderr, "\nCompatibility findings:")
	for _, f := range fs {
		fmt.Fprintf(e.stderr, "  [%-7s] %s: %s\n", f.Severity, f.ID, f.Message)
		for _, fix := range f.Fixes {
			fmt.Fprintf(e.stderr, "            fix: %s\n", fix)
		}
	}
}

// cmdDryRun prints what a build would do without writing anything.
func cmdDryRun(ctx context.Context, e *env, args []string) int {
	fs := newFlags("dry-run", e)
	dir := fs.String("project", "", "project folder")
	if err := fs.Parse(args); err != nil || *dir == "" {
		return exitcode.Usage
	}
	g, _, err := workflow.Open(*dir)
	if err != nil {
		return e.failed(err)
	}
	fmt.Fprintf(e.stdout, "Dry run for %s (%s). Nothing is written.\n\nSteps:\n", g.Project.Name, g.Project.ID)
	for i, s := range g.Steps {
		fmt.Fprintf(e.stdout, "  %2d. %-20s %-22s %s\n", i+1, s.ID, s.Stage, s.Does)
	}
	fmt.Fprintln(e.stdout, "\nPinned inputs:")
	for _, pin := range g.Pins {
		ref := pin.Commit
		if ref == "" {
			ref = "sha256 " + pin.SHA256
		}
		fmt.Fprintf(e.stdout, "  %-16s %s @ %s %s\n", pin.ID, pin.URL, pin.Tag, ref)
	}
	fmt.Fprintln(e.stdout, "\nGenerated files:")
	for _, f := range g.Overlay {
		fmt.Fprintf(e.stdout, "  %s %-5s %s\n", f.Mode, f.Layer, f.Path)
	}
	printFindings(e, g.Findings)
	return exitcode.OK
}

// cmdBuild runs the stage graph for a confirmed recipe.
func cmdBuild(ctx context.Context, e *env, args []string) int {
	fs := newFlags("build", e)
	dir := fs.String("project", "", "project folder")
	resume := fs.Bool("resume", true, "skip stages that finished earlier with the same inputs")
	bootTest := fs.Bool("boot-test", true, "boot the ISO in QEMU under SeaBIOS and OVMF afterwards")
	floor := fs.Bool("floor-boot", true, "also boot both firmwares at the legacy hardware floor (less memory, 2 vCPU)")
	keepWork := fs.Bool("keep-work", false, "keep the boot-test copy of the ISO in the work directory afterwards")
	distro := fs.String("distro", "", "WSL2 distro (Windows)")
	if err := fs.Parse(args); err != nil || *dir == "" {
		return exitcode.Usage
	}
	if g, _, err := workflow.Open(*dir); err == nil && g.Blocked {
		printFindings(e, g.Findings)
	}
	a, code := e.host(ctx, *distro)
	if a == nil {
		return code
	}
	rep, err := workflow.Build(ctx, a, *dir, workflow.BuildOptions{Resume: *resume, BootTest: *bootTest, FloorBoot: *floor, KeepWork: *keepWork, OnEvent: e.events})
	if len(rep.Checks) > 0 {
		printReport(e, rep)
		return workflow.ReportCode(rep)
	}
	return e.failed(err)
}

func printReport(e *env, rep verify.Report) {
	fmt.Fprintf(e.stdout, "\n%s\n", workflow.ReportSummary(rep))
	for _, c := range rep.Checks {
		if c.Status != verify.Passed && c.Status != verify.Info {
			fmt.Fprintf(e.stdout, "  [%-7s] %-36s %s\n", c.Status, c.ID, c.Detail)
		}
	}
}

// cmdVerify re-evaluates the reports of the last build.
func cmdVerify(ctx context.Context, e *env, args []string) int {
	fs := newFlags("verify", e)
	dir := fs.String("project", "", "project folder")
	distro := fs.String("distro", "", "WSL2 distro (Windows)")
	floor := fs.Bool("floor-boot", true, "include the boot tests at the legacy hardware floor")
	if err := fs.Parse(args); err != nil || *dir == "" {
		return exitcode.Usage
	}
	g, res, err := workflow.Open(*dir)
	if err != nil {
		return e.failed(err)
	}
	a, code := e.host(ctx, *distro)
	if a == nil {
		return code
	}
	rep := workflow.Verify(ctx, a, g.Project, res.Recipe, *dir, true, *floor)
	printReport(e, rep)
	return workflow.ReportCode(rep)
}

// cmdCheck runs the compatibility checks (section 11).
func cmdCheck(ctx context.Context, e *env, args []string) int {
	fs := newFlags("check", e)
	dir := fs.String("project", "", "project folder")
	asJSON := fs.Bool("json", false, "print findings as JSON")
	simulate := fs.Bool("simulate", false, "also run apt-get -s in a fresh copy of the stock root (needs the build environment, takes a few minutes)")
	distro := fs.String("distro", "", "WSL2 distro (Windows), with --simulate")
	if err := fs.Parse(args); err != nil || *dir == "" {
		return exitcode.Usage
	}
	g, _, err := workflow.Open(*dir)
	if err != nil && g.Project.ID == "" {
		return e.failed(err)
	}
	if err != nil {
		fmt.Fprintln(e.stderr, err)
	}
	f := g.Findings
	if *simulate {
		a, code := e.host(ctx, *distro)
		if a == nil {
			return code
		}
		sf, err := workflow.Simulate(ctx, a, *dir, e.events)
		if err != nil {
			return e.failed(err)
		}
		f = append(f, sf...)
	}
	if *asJSON {
		enc := json.NewEncoder(e.stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(f)
	} else if len(f) == 0 {
		fmt.Fprintln(e.stdout, "No findings.")
	} else {
		e.stderr, e.stdout = e.stdout, e.stderr
		printFindings(e, f)
		e.stderr, e.stdout = e.stdout, e.stderr
	}
	if compat.HasErrors(f) {
		return exitcode.CompatErrors
	}
	if err != nil {
		return workflow.Code(err)
	}
	return exitcode.OK
}

func cmdDiag(ctx context.Context, e *env, args []string) int {
	fs := newFlags("diag", e)
	dir := fs.String("project", "", "project folder")
	out := fs.String("out", "", "zip to write (default <project>/diagnostics-<time>.zip)")
	if err := fs.Parse(args); err != nil || *dir == "" {
		return exitcode.Usage
	}
	p, err := project.Load(*dir)
	if err != nil {
		fmt.Fprintln(e.stderr, err)
		return exitcode.ValidationFailed
	}
	now := time.Now()
	if *out == "" {
		*out = filepath.Join(*dir, "diagnostics-"+now.Format("20060102-150405")+".zip")
	}
	var secrets []string
	if t, err := github.LoadToken(); err == nil && t != "" {
		secrets = append(secrets, t)
	}
	f, err := os.Create(*out)
	if err != nil {
		fmt.Fprintln(e.stderr, err)
		return exitcode.Failure
	}
	names, err := diag.Write(f, diag.Options{ProjectDir: *dir, OSID: p.ID, Secrets: secrets, Now: now})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		fmt.Fprintln(e.stderr, err)
		return exitcode.Failure
	}
	fmt.Fprintf(e.stdout, "Wrote %s (%s). Secrets, e-mail addresses and user names are masked.\n", *out, strings.Join(names, ", "))
	return exitcode.OK
}

// cmdCache moves a project's build cache between machines (v2 U4, D-031):
// "cache export --project DIR FILE" and "cache import --project DIR FILE".
func cmdCache(ctx context.Context, e *env, args []string) int {
	if len(args) == 0 || (args[0] != "export" && args[0] != "import") {
		fmt.Fprintln(e.stderr, "usage: isobuilder-cli cache export|import --project DIR FILE")
		return exitcode.Usage
	}
	op := args[0]
	fs := newFlags("cache "+op, e)
	dir := fs.String("project", "", "project folder")
	distro := fs.String("distro", "", "WSL2 distro (Windows)")
	if err := fs.Parse(args[1:]); err != nil || *dir == "" || fs.NArg() != 1 {
		fmt.Fprintln(e.stderr, "usage: isobuilder-cli cache export|import --project DIR FILE")
		return exitcode.Usage
	}
	file, err := filepath.Abs(fs.Arg(0))
	if err != nil {
		return exitcode.Usage
	}
	a, code := e.host(ctx, *distro)
	if a == nil {
		return code
	}
	if err := workflow.Cache(ctx, a, *dir, op, file, e.events); err != nil {
		return e.failed(err)
	}
	if op == "export" {
		fmt.Fprintf(e.stderr, "Wrote %s\n", file)
	}
	return exitcode.OK
}
