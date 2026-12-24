// Package history remembers what was built and with which settings (D-050): one folder for each
// entry in <project>/history, with the project file and the recipe as they were. An entry can be
// brought back; what it replaces goes into the history first.
//
// Taken from Nix-DAW-OS (github.com/SannyGrooves/Nix-DAW-OS, commit 77c993d) and adapted to Ubuntu.
package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"isobuilder/internal/project"
)

// Dir is the history folder in a project folder.
const Dir = "history"

// Kinds of entries.
const (
	Built         = "build"
	BeforeRestore = "before restore"
	BeforeImport  = "before import"
)

var idRe = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}(-[0-9]+)?$`)

// Entry is one line of the list.
type Entry struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	When     time.Time `json:"when"`
	Name     string    `json:"name"`
	Version  string    `json:"version"`
	ISO      string    `json:"iso,omitempty"`
	SHA256   string    `json:"sha256,omitempty"`
	Bytes    int64     `json:"bytes,omitempty"`
	Snapshot string    `json:"aptSnapshot,omitempty"`
	Result   string    `json:"result,omitempty"` // the verification in one line
	// Present says that the ISO is still there with the same size; set by List, never stored.
	Present bool `json:"present"`
}

// Add stores the project file as it is on disk, the recipe, and e. It returns the entry's id.
func Add(dir string, p project.Project, e Entry, now time.Time) (string, error) {
	b, err := os.ReadFile(filepath.Join(dir, project.FileName))
	if err != nil {
		return "", err
	}
	base := filepath.Join(dir, Dir)
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	stamp := now.UTC().Format("20060102-150405")
	id := stamp
	for n := 2; ; n++ {
		err := os.Mkdir(filepath.Join(base, id), 0o755)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) {
			return "", err
		}
		id = fmt.Sprintf("%s-%d", stamp, n)
	}
	e.ID, e.When, e.Name, e.Version, e.Snapshot, e.Present = id, now.UTC().Truncate(time.Second), p.Name, p.Version, p.Packages.Snapshot, false
	target := filepath.Join(base, id)
	if err := os.WriteFile(filepath.Join(target, project.FileName), b, 0o644); err != nil {
		return "", err
	}
	if r, err := os.ReadFile(filepath.Join(dir, p.ID, "build-recipe.yml")); err == nil {
		if err := os.WriteFile(filepath.Join(target, "build-recipe.yml"), r, 0o644); err != nil {
			return "", err
		}
	}
	j, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return "", err
	}
	// Written last: a folder without it is an entry that was never finished, and List skips it.
	return id, os.WriteFile(filepath.Join(target, "entry.json"), append(j, '\n'), 0o644)
}

// List returns the entries, newest first.
func List(dir string) ([]Entry, error) {
	found, err := os.ReadDir(filepath.Join(dir, Dir))
	if errors.Is(err, os.ErrNotExist) {
		return []Entry{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Entry{}
	for _, f := range found {
		if !idRe.MatchString(f.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, Dir, f.Name(), "entry.json"))
		var e Entry
		if err != nil || json.Unmarshal(b, &e) != nil {
			continue
		}
		e.ID, e.Present = f.Name(), false
		if e.ISO != "" {
			if st, err := os.Stat(e.ISO); err == nil {
				e.Present = st.Size() == e.Bytes
			}
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[j].When.Before(out[i].When) || out[i].When.Equal(out[j].When) && out[i].ID > out[j].ID
	})
	return out, nil
}

// Restore brings an entry's settings back. The apt snapshot comes back with them, so a new build
// uses the same Ubuntu packages. The current settings go into the history first.
func Restore(dir, id string, now time.Time) (project.Project, error) {
	var none project.Project
	if !idRe.MatchString(id) {
		return none, fmt.Errorf("history: there is no entry %q", id)
	}
	old, err := project.Load(filepath.Join(dir, Dir, id))
	if err != nil {
		return none, fmt.Errorf("history: entry %s: %w", id, err)
	}
	if cur, err := project.Load(dir); err == nil {
		if _, err := Add(dir, cur, Entry{Kind: BeforeRestore}, now); err != nil {
			return none, fmt.Errorf("history: keep the current settings: %w", err)
		}
	}
	return old, project.Save(dir, old, now)
}
