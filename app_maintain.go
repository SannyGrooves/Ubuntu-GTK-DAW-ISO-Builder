package main

// Methods for the user's Windows software (D-047), the build history and settings zips (D-050).

import (
	"path/filepath"
	"strings"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"isobuilder/internal/history"
	"isobuilder/internal/project"
	"isobuilder/internal/windows"
	"isobuilder/internal/workflow"
)

// WindowsParts lists the Windows components of page 5.
func (a *App) WindowsParts() []windows.Part { return windows.Parts }

// PickFiles opens a native dialog that takes more than one file.
func (a *App) PickFiles(title, pattern string) ([]string, error) {
	return wruntime.OpenMultipleFilesDialog(a.context(), wruntime.OpenDialogOptions{Title: title, DefaultDirectory: a.dialogDir(true),
		Filters: []wruntime.FileFilter{{DisplayName: pattern, Pattern: pattern}}})
}

// AddWindows reads the files and returns the project's Windows software with them added, as
// installers or as programs. The page saves it with the rest of the project.
func (a *App) AddWindows(o windows.Options, files []string, program bool) (windows.Options, error) {
	for i, f := range files {
		files[i] = a.NormalizePath(f)
	}
	p := project.Project{Windows: o}
	if err := workflow.AddWindows(&p, files, program); err != nil {
		return o, err
	}
	return p.Windows, nil
}

// History lists what was built from the project, newest first.
func (a *App) History(dir string) ([]history.Entry, error) { return history.List(dir) }

// RestoreHistory brings the settings of an entry back; the current ones go into the history.
func (a *App) RestoreHistory(dir, id string) (project.Project, error) {
	return workflow.Restore(dir, id)
}

// ExportResult is where the settings zip is, and which Windows files are not in it.
type ExportResult struct {
	File    string   `json:"file"`
	LeftOut []string `json:"leftOut"`
}

// ExportSettings asks where to save the settings zip and writes it. An empty File means the
// dialog was closed.
func (a *App) ExportSettings(dir string) (ExportResult, error) {
	p, err := project.Load(dir)
	if err != nil {
		return ExportResult{}, err
	}
	file, err := wruntime.SaveFileDialog(a.context(), wruntime.SaveDialogOptions{Title: "Export settings", DefaultDirectory: a.dialogDir(false),
		DefaultFilename: p.ID + "-settings.zip", Filters: []wruntime.FileFilter{{DisplayName: "Settings (*.zip)", Pattern: "*.zip"}}})
	if err != nil || file == "" {
		return ExportResult{}, err
	}
	if !strings.EqualFold(filepath.Ext(file), ".zip") {
		file += ".zip"
	}
	left, err := workflow.ExportSettings(dir, file)
	return ExportResult{File: file, LeftOut: left}, err
}

// ImportSettings replaces the project's settings by those of a settings zip.
func (a *App) ImportSettings(dir, file string) (project.Project, error) {
	return workflow.ImportSettings(dir, a.NormalizePath(file))
}
