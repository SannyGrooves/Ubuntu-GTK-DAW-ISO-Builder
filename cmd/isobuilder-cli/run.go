package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"

	"isobuilder/internal/exitcode"
	"isobuilder/internal/host"
	"isobuilder/internal/hostselect"
	"isobuilder/internal/preflight"
	"isobuilder/internal/report"
	"isobuilder/internal/version"
	"isobuilder/internal/workflow"
)

// command is one subcommand.
type command struct {
	summary string
	run     func(ctx context.Context, env *env, args []string) int
}

type env struct {
	stdout, stderr io.Writer
	// selectHost is replaced in tests.
	selectHost func(ctx context.Context, distro string) (host.Adapter, error)
}

func commands() map[string]command {
	return map[string]command{
		"version":    {"print the version", cmdVersion},
		"exit-codes": {"list the exit codes", cmdExitCodes},
		"preflight":  {"check the build environment", cmdPreflight},
		"new":        {"create a project from a stock ISO (verify and analyze)", cmdNew},
		"generate":   {"show the recipe and generated files; --confirm writes build-recipe.yml", cmdGenerate},
		"check":      {"run the compatibility checks", cmdCheck},
		"dry-run":    {"list the steps, pins and files of a build without writing anything", cmdDryRun},
		"build":      {"build and verify the ISO from a confirmed recipe", cmdBuild},
		"verify":     {"re-evaluate the verification of the last build", cmdVerify},
		"diag":       {"write the diagnostics bundle (secrets redacted) to a zip", cmdDiag},
		"cache":      {"export or import the build cache (fetched themes, WineHQ packages) as one archive", cmdCache},
		"history":    {"list what was built, or bring the settings of an entry back", cmdHistory},
		"share":      {"export the settings as one zip, or import such a zip", cmdShare},
		"windows":    {"add Windows installers or programs to a project", cmdWindows},
		"report":     {"regenerate the status blocks of features.md and docs/test-report.md; --check fails on drift", cmdReport},
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	e := &env{stdout: stdout, stderr: stderr, selectHost: func(ctx context.Context, distro string) (host.Adapter, error) {
		return hostselect.Select(ctx, hostselect.Options{Distro: distro})
	}}
	return runWith(ctx, e, args)
}

func runWith(ctx context.Context, e *env, args []string) int {
	cmds := commands()
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		usage(e.stderr, cmds)
		if len(args) == 0 {
			return exitcode.Usage
		}
		return exitcode.OK
	}
	c, ok := cmds[args[0]]
	if !ok {
		fmt.Fprintf(e.stderr, "unknown command %q\n\n", args[0])
		usage(e.stderr, cmds)
		return exitcode.Usage
	}
	code := c.run(ctx, e, args[1:])
	if ctx.Err() != nil && code != exitcode.OK {
		return exitcode.Cancelled
	}
	return code
}

func usage(w io.Writer, cmds map[string]command) {
	fmt.Fprintf(w, "%s %s (command line)\n\nUsage: isobuilder-cli <command> [flags]\n\nCommands:\n", version.AppName, version.Version)
	names := make([]string, 0, len(cmds))
	for n := range cmds {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(w, "  %-12s %s\n", n, cmds[n].summary)
	}
	fmt.Fprintln(w, "\nRun isobuilder-cli <command> -h for the flags of a command.")
}

func newFlags(name string, e *env) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(e.stderr)
	return fs
}

func cmdVersion(ctx context.Context, e *env, args []string) int {
	fmt.Fprintf(e.stdout, "%s %s (%s)\n", version.AppName, version.Version, version.Commit)
	return exitcode.OK
}

func cmdExitCodes(ctx context.Context, e *env, args []string) int {
	for _, c := range exitcode.All() {
		fmt.Fprintf(e.stdout, "%3d  %s\n", c, exitcode.Describe(c))
	}
	return exitcode.OK
}

func cmdPreflight(ctx context.Context, e *env, args []string) int {
	fs := newFlags("preflight", e)
	distro := fs.String("distro", "", "WSL2 distro to use on Windows (default: the default WSL2 distro)")
	asJSON := fs.Bool("json", false, "print the report as JSON")
	project := fs.String("project", "", "project folder: check free disk against this project's disk plan instead of the fixed floor")
	bootTest := fs.Bool("boot-test", true, "with --project: the build will run the boot test (its ISO copy needs space)")
	if err := fs.Parse(args); err != nil {
		return exitcode.Usage
	}
	a, err := e.selectHost(ctx, *distro)
	if err != nil {
		var g *hostselect.GuidanceError
		if errors.As(err, &g) {
			fmt.Fprintln(e.stderr, g.Error())
			return exitcode.PreflightFailed
		}
		fmt.Fprintln(e.stderr, err)
		return exitcode.PreflightFailed
	}
	rep := preflight.Run(ctx, a, preflight.Defaults())
	if *project != "" {
		// v2 U7 (D-042): the disk need comes from the project's analysis; 60 GiB stays the floor
		// for a project without one.
		if plan, work, ok := workflow.ProjectDiskPlan(ctx, a, *project, *bootTest); ok {
			for i, r := range rep.Results {
				if r.ID == "PF-DISK" && r.Status != preflight.Skipped {
					rep.Results[i] = preflight.CheckBuildDisk(ctx, a, work, plan)
				}
			}
		}
	}
	if *asJSON {
		enc := json.NewEncoder(e.stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			return exitcode.Internal
		}
	} else {
		fmt.Fprintf(e.stdout, "Build environment: %s, work directory %s\n\n", rep.Host, rep.WorkDir)
		for _, r := range rep.Results {
			fmt.Fprintf(e.stdout, "[%-7s] %-16s %s: %s\n", strings.ToUpper(string(r.Status)), r.ID, r.Title, r.Detail)
			if r.Fix != "" && r.Status != preflight.Pass {
				fmt.Fprintf(e.stdout, "            fix: %s\n", r.Fix)
			}
		}
	}
	if rep.Failed() {
		return exitcode.PreflightFailed
	}
	return exitcode.OK
}

// cmdReport regenerates the derived status blocks (O12, D-040). With --check it changes nothing
// and exits 1 when a committed file differs from what it would generate (the CI docs check).
func cmdReport(ctx context.Context, e *env, args []string) int {
	fs := newFlags("report", e)
	root := fs.String("root", ".", "repository root")
	check := fs.Bool("check", false, "only check; exit 1 if a file is out of date")
	if err := fs.Parse(args); err != nil {
		return exitcode.Usage
	}
	if *check {
		stale, err := report.Check(*root)
		if err != nil {
			fmt.Fprintln(e.stderr, "report:", err)
			return exitcode.Failure
		}
		if len(stale) > 0 {
			fmt.Fprintf(e.stderr, "out of date: %s\nrun: go run ./cmd/isobuilder-cli report\n", strings.Join(stale, ", "))
			return exitcode.Failure
		}
		fmt.Fprintln(e.stdout, "status docs are up to date")
		return exitcode.OK
	}
	changed, err := report.Write(*root)
	if err != nil {
		fmt.Fprintln(e.stderr, "report:", err)
		return exitcode.Failure
	}
	if len(changed) == 0 {
		fmt.Fprintln(e.stdout, "status docs are up to date")
	}
	for _, p := range changed {
		fmt.Fprintln(e.stdout, "updated", p)
	}
	return exitcode.OK
}
