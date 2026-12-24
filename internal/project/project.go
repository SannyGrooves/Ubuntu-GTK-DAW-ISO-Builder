// Package project is the versioned project file (<project>/project.json) that holds every
// wizard input, so a project can be closed and resumed (brief sections 5 and 14, Phase 3).
package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"isobuilder/internal/audio"
	"isobuilder/internal/legacy"
	"isobuilder/internal/system"
	"isobuilder/internal/theme"
	"isobuilder/internal/updates"
	"isobuilder/internal/windows"
	"isobuilder/internal/wine"
)

// Schema is the current project file version.
const Schema = 1

// FileName is the project file inside the project folder.
const FileName = "project.json"

// Source describes the stock ISO as analysed.
type Source struct {
	ISO            string `json:"iso"`              // host path
	SHA256         string `json:"sha256"`           // verified against SHA256SUMS
	SignatureOK    bool   `json:"signatureOk"`      // gpgv result on SHA256SUMS.gpg
	Release        string `json:"release"`          // 24.04 | 26.04
	Suite          string `json:"suite"`            // noble | resolute
	ShellMajor     string `json:"shellMajor"`       // e.g. 46
	PreemptDynamic bool   `json:"preemptDynamic"`   // kernel config has CONFIG_PREEMPT_DYNAMIC=y
	NTSync         string `json:"ntsync,omitempty"` // kernel has CONFIG_NTSYNC: yes, no, or "" when unknown (D-043)
	VolumeID       string `json:"volumeId"`
	InstallSources string `json:"installSourcesForm"` // list | dict
}

// Packages fixes where apt packages come from during the build (v2 U4, D-031).
type Packages struct {
	// Snapshot is a UTC time, YYYYMMDDTHHMMSSZ. The build installs Ubuntu packages as the
	// archive had them at that time (snapshot.ubuntu.com); the shipped image keeps Ubuntu's
	// normal sources. Empty until the recipe is first shown; then it is the time it was shown.
	Snapshot string `json:"snapshot"`
}

// SnapshotFormat is the layout of Packages.Snapshot (time.Format).
const SnapshotFormat = "20060102T150405Z"

// AptSource is a custom signed source the user added (page 2).
type AptSource struct {
	URI            string   `json:"uri"`
	Suite          string   `json:"suite"`
	Components     []string `json:"components"`
	KeyFile        string   `json:"keyFile"` // host path to the armored key
	KeyFingerprint string   `json:"keyFingerprint"`
}

// UbuntuApp is a package picked on page 3.
type UbuntuApp struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Component string `json:"component"`
}

// GitHubApp is a repository picked on page 4, pinned to a commit when selected.
type GitHubApp struct {
	Repo     string `json:"repo" yaml:"repo"` // owner/name
	Commit   string `json:"commit" yaml:"commit"`
	Licence  string `json:"licence" yaml:"licence"`
	SizeKB   int64  `json:"sizeKB" yaml:"size_kb"`
	Archived bool   `json:"archived" yaml:"archived"`
}

// ExtraFile is a user-supplied file copied into the image (page 6, shown at the gate).
type ExtraFile struct {
	Path    string `json:"path"`
	Mode    string `json:"mode"`
	Content string `json:"content"`
}

// ShellStep is a user shell step run in the chroot (page 6, shown at the gate).
type ShellStep struct {
	ID  string `json:"id" yaml:"id"`
	Run string `json:"run" yaml:"run"`
}

// Project is everything the wizard collects.
type Project struct {
	Schema         int             `json:"schema"`
	Name           string          `json:"name"`
	ID             string          `json:"id"`
	Version        string          `json:"version"`
	ISOLabel       string          `json:"isoLabel"`
	OutputDir      string          `json:"outputDir"`
	WorkDir        string          `json:"workDir"` // Linux path inside the build environment
	Source         Source          `json:"source"`
	CustomSources  []AptSource     `json:"customSources"`
	UbuntuApps     []UbuntuApp     `json:"ubuntuApps"`
	GitHubApps     []GitHubApp     `json:"githubApps"`
	Theme          theme.Options   `json:"theme"`
	Audio          audio.Options   `json:"audio"`
	Legacy         legacy.Options  `json:"legacy"`
	Wine           wine.Options    `json:"wine"`
	System         system.Options  `json:"system"`  // name, language, crash restart (D-049)
	Windows        windows.Options `json:"windows"` // the user's own Windows software (D-047)
	Updates        updates.Options `json:"updates"`
	Packages       Packages        `json:"packages"`
	PenguinsEggs   bool            `json:"penguinsEggs"`
	RemoveSnaps    []string        `json:"removeSnaps"`
	RemovePackages []string        `json:"removePackages"`
	ExtraFiles     []ExtraFile     `json:"extraFiles"`
	ShellSteps     []ShellStep     `json:"shellSteps"`
	Redistribute   bool            `json:"redistribute"` // the user plans to share the ISO (S41 notice shown)
	Page           int             `json:"page"`         // last wizard page, for resume
	Updated        time.Time       `json:"updated"`
}

// New returns a project with the section 2 defaults for a release.
func New(name, id, release string, now time.Time) Project {
	return Project{Schema: Schema, Name: name, ID: id, Version: now.Format("2006.01.02"),
		Source: Source{Release: release}, Theme: theme.DefaultOptions(), Audio: audio.Defaults(),
		Legacy: legacy.Defaults(), Wine: wine.Defaults(release), Windows: windows.Defaults(), System: system.Defaults(), Updates: updates.Defaults(), Page: 1}
}

// Save writes the project atomically (temp file, rename) and keeps the previous file as .bak.
func Save(dir string, p Project, now time.Time) error {
	p.Schema = Schema
	p.Updated = now.UTC().Truncate(time.Second)
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return AtomicWrite(filepath.Join(dir, FileName), b, 0o644)
}

// Load reads a project file.
func Load(dir string) (Project, error) {
	// Options added after a project was saved take their defaults; saved values still win.
	p := Project{Theme: theme.DefaultOptions(), Updates: updates.Defaults(), Wine: wine.Options{WindowsApps: true},
		Audio: audio.Options{RCUNoCBs: true, DMALatency: true, HDAPowerSaveOff: true}}
	b, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return p, fmt.Errorf("project file: %w", err)
	}
	if p.Schema != Schema {
		return p, fmt.Errorf("project file schema %d is not supported (this app reads %d)", p.Schema, Schema)
	}
	return p, nil
}

// AtomicWrite writes data to path through a temp file in the same directory and a rename.
// An existing file is kept as path.bak.
func AtomicWrite(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, mode); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		old, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(path+".bak", old, mode); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(name, path)
}
