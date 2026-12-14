// Package bundle downloads the selected GitHub repositories as zips at their pinned commits,
// enforces the size cap, records sha256 and writes the manifest the image carries (section 6).
// Nothing from a zip is ever run.
package bundle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"isobuilder/internal/project"
)

// DefaultCapBytes is the size cap per repository (section 6: 200 MB).
const DefaultCapBytes = 200 * 1000 * 1000

// Source opens a zip for repo at sha.
type Source interface {
	Zipball(ctx context.Context, repo, sha string) (io.ReadCloser, error)
}

// Entry is one manifest row.
type Entry struct {
	Repo    string `json:"repo"`
	Commit  string `json:"commit"`
	Licence string `json:"licence"`
	File    string `json:"file"`
	SHA256  string `json:"sha256"`
	Bytes   int64  `json:"bytes"`
}

// Manifest is manifest.json in /usr/share/<os-id>/desktop-bundles.
type Manifest struct {
	Generated time.Time `json:"generated"`
	Bundles   []Entry   `json:"bundles"`
}

var repoRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
var shaRe = regexp.MustCompile(`^[0-9a-f]{40}$`)

// ErrTooLarge is returned when a zip exceeds the cap.
var ErrTooLarge = errors.New("repository zip is larger than the size cap")

// FileName is the zip's name on the desktop: owner-repo-<short sha>.zip.
func FileName(repo, sha string) string {
	return strings.ReplaceAll(repo, "/", "-") + "-" + sha[:12] + ".zip"
}

// Download fetches every app into dir and writes dir/manifest.json.
func Download(ctx context.Context, src Source, apps []project.GitHubApp, dir string, capBytes int64, now time.Time) (Manifest, error) {
	m := Manifest{Generated: now.UTC().Truncate(time.Second)}
	if capBytes <= 0 {
		capBytes = DefaultCapBytes
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return m, err
	}
	for _, a := range apps {
		if !repoRe.MatchString(a.Repo) || !shaRe.MatchString(a.Commit) {
			return m, fmt.Errorf("%s: repo or commit is not valid (a 40-hex commit is required)", a.Repo)
		}
		rc, err := src.Zipball(ctx, a.Repo, a.Commit)
		if err != nil {
			return m, fmt.Errorf("%s@%s: %w", a.Repo, a.Commit[:12], err)
		}
		name := FileName(a.Repo, a.Commit)
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			rc.Close()
			return m, err
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(rc, capBytes+1))
		rc.Close()
		f.Close()
		if err != nil {
			return m, err
		}
		if n > capBytes {
			os.Remove(filepath.Join(dir, name))
			return m, fmt.Errorf("%s: %w (%d MB)", a.Repo, ErrTooLarge, capBytes/1e6)
		}
		m.Bundles = append(m.Bundles, Entry{Repo: a.Repo, Commit: a.Commit, Licence: a.Licence, File: name, SHA256: hex.EncodeToString(h.Sum(nil)), Bytes: n})
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	return m, os.WriteFile(filepath.Join(dir, "manifest.json"), append(b, '\n'), 0o644)
}

// Warnings for page 4: archived, no licence, over the cap (section 6).
func Warnings(a project.GitHubApp, capBytes int64) []string {
	var w []string
	if a.Archived {
		w = append(w, "archived: no longer maintained")
	}
	if a.Licence == "" {
		w = append(w, "no licence: you may not be allowed to share it")
	}
	if capBytes <= 0 {
		capBytes = DefaultCapBytes
	}
	if a.SizeKB*1024 > capBytes {
		w = append(w, fmt.Sprintf("larger than the %d MB cap", capBytes/1e6))
	}
	return w
}
