package bundle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"isobuilder/internal/project"
)

type fakeSrc map[string]string

func (f fakeSrc) Zipball(_ context.Context, repo, sha string) (io.ReadCloser, error) {
	b, ok := f[repo+"@"+sha]
	if !ok {
		return nil, errors.New("404")
	}
	return io.NopCloser(strings.NewReader(b)), nil
}

var sha1 = strings.Repeat("ab", 20)

func TestDownloadManifest(t *testing.T) {
	dir := t.TempDir()
	src := fakeSrc{"a/b@" + sha1: "zip-one"}
	now := time.Date(2026, 12, 13, 21, 0, 0, 0, time.UTC)
	m, err := Download(context.Background(), src, []project.GitHubApp{{Repo: "a/b", Commit: sha1, Licence: "MIT"}}, dir, 0, now)
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256([]byte("zip-one"))
	e := m.Bundles[0]
	if e.File != "a-b-abababababab.zip" || e.SHA256 != hex.EncodeToString(want[:]) || e.Bytes != 7 || e.Licence != "MIT" {
		t.Fatalf("entry %+v", e)
	}
	var onDisk Manifest
	b, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err := json.Unmarshal(b, &onDisk); err != nil || len(onDisk.Bundles) != 1 || !onDisk.Generated.Equal(now) {
		t.Fatalf("manifest %s %v", b, err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, e.File)); string(got) != "zip-one" {
		t.Fatal("zip content")
	}
}

func TestCapAndValidation(t *testing.T) {
	dir := t.TempDir()
	src := fakeSrc{"a/b@" + sha1: strings.Repeat("x", 101)}
	_, err := Download(context.Background(), src, []project.GitHubApp{{Repo: "a/b", Commit: sha1}}, dir, 100, time.Now())
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("cap: %v", err)
	}
	if _, e := os.Stat(filepath.Join(dir, FileName("a/b", sha1))); !os.IsNotExist(e) {
		t.Fatal("oversize zip left behind")
	}
	for _, a := range []project.GitHubApp{{Repo: "a/b", Commit: "main"}, {Repo: "../x", Commit: sha1}, {Repo: "a/b/c", Commit: sha1}} {
		if _, err := Download(context.Background(), src, []project.GitHubApp{a}, dir, 0, time.Now()); err == nil {
			t.Fatalf("accepted %+v", a)
		}
	}
}

func TestWarnings(t *testing.T) {
	w := Warnings(project.GitHubApp{Archived: true, SizeKB: 300000}, 0)
	if len(w) != 3 {
		t.Fatalf("%v", w)
	}
	if w := Warnings(project.GitHubApp{Licence: "MIT", SizeKB: 10}, 0); len(w) != 0 {
		t.Fatalf("%v", w)
	}
}
