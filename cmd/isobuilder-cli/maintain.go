package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"isobuilder/internal/exitcode"
	"isobuilder/internal/history"
	"isobuilder/internal/project"
	"isobuilder/internal/workflow"
)

// cmdHistory lists the builds of a project, or restores the settings of one (D-050).
func cmdHistory(ctx context.Context, e *env, args []string) int {
	fs := newFlags("history", e)
	dir := fs.String("project", "", "project folder")
	restore := fs.String("restore", "", "bring the settings of this entry back (the current ones are kept as a new entry)")
	asJSON := fs.Bool("json", false, "print the list as JSON")
	if err := fs.Parse(args); err != nil || *dir == "" || fs.NArg() != 0 {
		fmt.Fprintln(e.stderr, "usage: isobuilder-cli history --project DIR [--json | --restore ENTRY]")
		return exitcode.Usage
	}
	if *restore != "" {
		if _, err := workflow.Restore(*dir, *restore); err != nil {
			return e.failed(err)
		}
		fmt.Fprintf(e.stdout, "Restored %s. Next: isobuilder-cli generate --project %s\n", *restore, *dir)
		return exitcode.OK
	}
	l, err := history.List(*dir)
	if err != nil {
		return e.failed(err)
	}
	if *asJSON {
		enc := json.NewEncoder(e.stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(l)
		return exitcode.OK
	}
	if len(l) == 0 {
		fmt.Fprintln(e.stdout, "Nothing was built yet.")
	}
	for _, h := range l {
		iso := ""
		if h.ISO != "" {
			iso = "  " + h.ISO
			if !h.Present {
				iso += " (no longer there)"
			}
		}
		fmt.Fprintf(e.stdout, "%-18s %-15s %s %s%s\n", h.ID, h.Kind, h.Name, h.Version, iso)
		if h.Result != "" {
			fmt.Fprintf(e.stdout, "%-18s %s\n", "", h.Result)
		}
	}
	return exitcode.OK
}

// cmdShare writes or reads a settings zip (D-050).
func cmdShare(ctx context.Context, e *env, args []string) int {
	usage := func() int {
		fmt.Fprintln(e.stderr, "usage: isobuilder-cli share export|import --project DIR FILE.zip")
		return exitcode.Usage
	}
	if len(args) == 0 || (args[0] != "export" && args[0] != "import") {
		return usage()
	}
	fs := newFlags("share "+args[0], e)
	dir := fs.String("project", "", "project folder")
	if err := fs.Parse(args[1:]); err != nil || *dir == "" || fs.NArg() != 1 {
		return usage()
	}
	if args[0] == "export" {
		left, err := workflow.ExportSettings(*dir, fs.Arg(0))
		if err != nil {
			return e.failed(err)
		}
		fmt.Fprintf(e.stdout, "Wrote %s\n", fs.Arg(0))
		if len(left) > 0 {
			fmt.Fprintf(e.stdout, "Not in it, because they are mostly not yours to pass on: %s\n", strings.Join(left, ", "))
		}
		return exitcode.OK
	}
	p, err := workflow.ImportSettings(*dir, fs.Arg(0))
	if err != nil {
		return e.failed(err)
	}
	fmt.Fprintf(e.stdout, "Imported %s. The old settings are in the history.\n", fs.Arg(0))
	if n := len(p.ShellSteps) + len(p.ExtraFiles) + len(p.CustomSources); n > 0 {
		fmt.Fprintf(e.stdout, "It brings %d shell steps, files or package sources of its own: read them in \"generate\" before you confirm.\n", n)
	}
	return exitcode.OK
}

// cmdWindows adds the user's Windows files to a project (D-047).
func cmdWindows(ctx context.Context, e *env, args []string) int {
	fs := newFlags("windows", e)
	dir := fs.String("project", "", "project folder")
	program := fs.Bool("program", false, "the files are programs that run as they are, not installers")
	first := fs.Bool("first-start", false, "install them by themselves at the first sign-in")
	if err := fs.Parse(args); err != nil || *dir == "" || fs.NArg() == 0 || *program && *first {
		fmt.Fprintln(e.stderr, "usage: isobuilder-cli windows --project DIR [--program | --first-start] FILE...")
		return exitcode.Usage
	}
	p, err := project.Load(*dir)
	if err != nil {
		fmt.Fprintln(e.stderr, err)
		return exitcode.ValidationFailed
	}
	if err := workflow.AddWindows(&p, fs.Args(), *program); err != nil {
		fmt.Fprintln(e.stderr, err)
		return exitcode.ValidationFailed
	}
	if *first {
		given := map[string]bool{}
		for _, f := range fs.Args() {
			abs, _ := filepath.Abs(f)
			given[abs] = true
		}
		for i := range p.Windows.Installers {
			if given[p.Windows.Installers[i].Source] {
				p.Windows.Installers[i].FirstStart = true
			}
		}
	}
	if err := project.Save(*dir, p, time.Now()); err != nil {
		return e.failed(err)
	}
	fmt.Fprintf(e.stdout, "%d installers and %d programs in the project.\n", len(p.Windows.Installers), len(p.Windows.Programs))
	return exitcode.OK
}
