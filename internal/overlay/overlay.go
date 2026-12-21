// Package overlay is the list of files the build writes into the image. The recipe generator
// collects them from the feature packages, the confirmation gate shows them (page 10), and the
// engine installs them; nothing else writes configuration into the image.
package overlay

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

// File is one generated file.
type File struct {
	Path    string `json:"path" yaml:"path"`       // absolute path inside the image
	Mode    string `json:"mode" yaml:"mode"`       // octal, e.g. "0644"
	Feature string `json:"feature" yaml:"feature"` // feature id, e.g. AUD-LIMITS
	Source  string `json:"source" yaml:"source"`   // source ids that justify it, e.g. "S46, S49"
	Layer   string `json:"layer" yaml:"layer"`     // "root" (installed system and live) or "live" (live layer only)
	Content string `json:"content" yaml:"-"`
}

// Set is an ordered collection.
type Set []File

// Add appends f after normalizing it.
func (s *Set) Add(f File) {
	if f.Mode == "" {
		f.Mode = "0644"
	}
	if f.Layer == "" {
		f.Layer = "root"
	}
	if !strings.HasSuffix(f.Content, "\n") && f.Content != "" {
		f.Content += "\n"
	}
	*s = append(*s, f)
}

// Sorted returns the files ordered by layer then path, which is the order the gate shows and
// the engine installs.
func (s Set) Sorted() Set {
	out := append(Set(nil), s...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Layer != out[j].Layer {
			return out[i].Layer < out[j].Layer
		}
		return out[i].Path < out[j].Path
	})
	return out
}

// Validate rejects relative paths, paths that escape, duplicates and CRLF content.
func (s Set) Validate() error {
	seen := map[string]bool{}
	for _, f := range s {
		if !strings.HasPrefix(f.Path, "/") || path.Clean(f.Path) != f.Path || strings.Contains(f.Path, "..") {
			return fmt.Errorf("overlay path %q must be absolute and clean", f.Path)
		}
		for _, bad := range []string{"/proc/", "/sys/", "/dev/", "/run/"} {
			if strings.HasPrefix(f.Path, bad) {
				return fmt.Errorf("overlay path %q is inside a virtual file system", f.Path)
			}
		}
		k := f.Layer + ":" + f.Path
		if seen[k] {
			return fmt.Errorf("overlay path %q is generated twice", f.Path)
		}
		seen[k] = true
		if strings.Contains(f.Content, "\r") {
			return fmt.Errorf("overlay file %q has a carriage return (files are LF only)", f.Path)
		}
		switch f.Mode {
		case "0644", "0755", "0600", "0440":
		default:
			return fmt.Errorf("overlay file %q has unexpected mode %s", f.Path, f.Mode)
		}
	}
	return nil
}
