// Package diag writes the diagnostics bundle ("copy diagnostics bundle", brief section 12):
// a zip of the project's text files with every secret redacted. The GitHub token never
// enters the bundle (rule 8): it is registered with the redactor and token-shaped strings
// are masked even when unregistered. Home directories and the user name are masked too.
package diag

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"isobuilder/internal/logging"
	"isobuilder/internal/version"
)

// MaxFileBytes caps each file; longer logs keep their tail.
const MaxFileBytes = 2 << 20

// Included is the allow list, relative to the project folder; "*" is the os-id folder.
var Included = []string{
	"project.json",
	"*/build-recipe.yml",
	"*/build.log",
	"*/build-state.json",
	"*/verify.json",
	"*/simulate.log",
}

// Options for Write.
type Options struct {
	ProjectDir string
	OSID       string
	Secrets    []string          // extra values to mask, e.g. the token if loaded
	Extra      map[string][]byte // e.g. "preflight.json"
	Now        time.Time
}

var (
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	homeRe  = regexp.MustCompile(`(/home/|/Users/|[A-Za-z]:\\\\?Users\\\\?)([^/\\\s"']+)`)
	authRe  = regexp.MustCompile(`(?i)(authorization:\s*(bearer|token)\s+)\S+`)
)

// Redact applies every rule to s.
func Redact(r *logging.Redactor, s string) string {
	s = r.Redact(s)
	s = authRe.ReplaceAllString(s, "${1}"+logging.Mask)
	s = emailRe.ReplaceAllString(s, "[email]")
	s = homeRe.ReplaceAllString(s, "${1}[user]")
	return s
}

// Write writes the bundle zip to w and returns the list of entries.
func Write(w io.Writer, o Options) ([]string, error) {
	r := logging.NewRedactor()
	for _, s := range o.Secrets {
		r.Add(s)
	}
	if u := os.Getenv("USER"); u != "" {
		r.Add(u)
	}
	if u := os.Getenv("USERNAME"); u != "" {
		r.Add(u)
	}
	z := zip.NewWriter(w)
	var names []string
	add := func(name string, data []byte) error {
		if len(data) > MaxFileBytes {
			data = append([]byte(fmt.Sprintf("[... %d bytes cut, tail kept ...]\n", len(data)-MaxFileBytes)), data[len(data)-MaxFileBytes:]...)
		}
		h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: o.Now}
		f, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, Redact(r, string(data)))
		names = append(names, name)
		return err
	}
	var missing []string
	for _, rel := range Included {
		rel = strings.Replace(rel, "*", o.OSID, 1)
		b, err := os.ReadFile(filepath.Join(o.ProjectDir, filepath.FromSlash(rel)))
		if err != nil {
			missing = append(missing, rel)
			continue
		}
		if err := add(rel, b); err != nil {
			return names, err
		}
	}
	keys := make([]string, 0, len(o.Extra))
	for k := range o.Extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := add(k, o.Extra[k]); err != nil {
			return names, err
		}
	}
	var about bytes.Buffer
	fmt.Fprintf(&about, "%s %s (%s)\nhost: %s/%s\ncreated: %s\nnot present: %s\n",
		version.AppName, version.Version, version.Commit, runtime.GOOS, runtime.GOARCH,
		o.Now.UTC().Format(time.RFC3339), strings.Join(missing, ", "))
	about.WriteString("Secrets, e-mail addresses, user names and home folders are masked.\n")
	if err := add("ABOUT.txt", about.Bytes()); err != nil {
		return names, err
	}
	return names, z.Close()
}
