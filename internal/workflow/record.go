package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"isobuilder/internal/build"
	"isobuilder/internal/exitcode"
	"isobuilder/internal/history"
	"isobuilder/internal/host"
	"isobuilder/internal/project"
	"isobuilder/internal/recipe"
	"isobuilder/internal/share"
	"isobuilder/internal/verify"
	"isobuilder/internal/version"
	"isobuilder/internal/windows"
)

// BuildRecord is <iso>.build.json: which settings and sources made this ISO (D-050).
type BuildRecord struct {
	ISO          string       `json:"iso"`
	SHA256       string       `json:"sha256"`
	Bytes        int64        `json:"bytes"`
	Built        time.Time    `json:"built"`
	Builder      string       `json:"builder"`
	OS           recipe.OS    `json:"os"`
	SourceSHA256 string       `json:"sourceSha256"`
	Release      string       `json:"ubuntu"`
	AptSnapshot  string       `json:"aptSnapshot"`
	RecipeSHA256 string       `json:"recipeSha256"`
	Pins         []recipe.Pin `json:"pins"`
	Result       string       `json:"verification"`
}

// record writes the files beside a finished ISO and its history entry. The ISO is there already,
// so a problem here is a warning and never fails the build.
func record(ctx context.Context, a host.Adapter, dir string, g Gate, iso string, rep verify.Report, onEvent func(build.Event)) {
	warn := func(err error) {
		if err != nil {
			emit(onEvent, build.Event{Stage: "record", Status: "warning", Message: err.Error()})
		}
	}
	if csv, err := build.ReadReport(ctx, a, g.Project.WorkDir, "software.csv"); err != nil {
		warn(fmt.Errorf("no software list: %w", err))
	} else {
		warn(project.AtomicWrite(iso+".software.csv", csv, 0o644))
	}
	now := time.Now().UTC().Truncate(time.Second)
	r := BuildRecord{ISO: filepath.Base(iso), Built: now, Builder: version.AppName + " " + version.Version, SourceSHA256: g.Project.Source.SHA256,
		OS: recipe.OS{Name: g.Project.Name, ID: g.Project.ID, Version: g.Project.Version, ISOLabel: g.Project.ISOLabel}, Release: g.Project.Source.Release, AptSnapshot: g.Project.Packages.Snapshot, RecipeSHA256: g.Token,
		Pins: g.Pins, Result: ReportSummary(rep)}
	if st, err := os.Stat(iso); err == nil {
		r.Bytes = st.Size()
	}
	if b, err := os.ReadFile(iso + ".sha256"); err == nil && len(b) >= 64 {
		r.SHA256 = string(b[:64])
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err == nil {
		err = project.AtomicWrite(iso+".build.json", append(b, '\n'), 0o644)
	}
	warn(err)
	_, err = history.Add(dir, g.Project, history.Entry{Kind: history.Built, ISO: iso, SHA256: r.SHA256, Bytes: r.Bytes, Result: r.Result}, now)
	warn(err)
}

// Restore brings the settings of a history entry back.
func Restore(dir, id string) (project.Project, error) {
	p, err := history.Restore(dir, id, time.Now())
	if err != nil {
		return p, fail(exitcode.ValidationFailed, err)
	}
	return p, nil
}

// ExportSettings writes the project's settings zip and returns the names of the Windows files that
// stay out of it.
func ExportSettings(dir, file string) ([]string, error) {
	p, err := project.Load(dir)
	if err != nil {
		return nil, fail(exitcode.ValidationFailed, err)
	}
	f, err := os.CreateTemp(filepath.Dir(file), ".settings-*.zip")
	if err != nil {
		return nil, fail(exitcode.Failure, err)
	}
	defer os.Remove(f.Name())
	left, err := share.Export(io.Writer(f), p, time.Now())
	err = errors.Join(err, f.Chmod(0o644), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), file)
	}
	if err != nil {
		return nil, fail(exitcode.ValidationFailed, err)
	}
	return left, nil
}

// ImportSettings replaces the project's settings by those in a settings zip.
func ImportSettings(dir, file string) (project.Project, error) {
	p, err := share.Import(dir, file, time.Now())
	if err != nil {
		return p, fail(exitcode.ValidationFailed, err)
	}
	return p, nil
}

// AddWindows reads Windows files and adds them to the project as installers or programs.
func AddWindows(p *project.Project, files []string, program bool) error {
	list := &p.Windows.Installers
	if program {
		list = &p.Windows.Programs
	}
	for _, f := range files {
		it, err := windows.Inspect(f)
		if err != nil {
			return err
		}
		if program {
			it.Kind = ""
		}
		kept := []windows.Item{}
		for _, old := range *list {
			if old.File != it.File {
				kept = append(kept, old)
			} else {
				it.Name, it.Switches, it.FirstStart = old.Name, old.Switches, old.FirstStart
			}
		}
		*list = append(kept, it)
	}
	return p.Windows.Validate()
}
