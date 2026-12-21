// Command notices writes the third-party notices for the shipped binaries (PKG-04): every Go
// module linked into the given packages, with its version and the full text of its licence and
// notice files, read from the module cache. Modules without a licence file make it fail, so a
// release never ships with a missing notice.
//
// Usage: go run ./scripts/package/notices -o THIRD_PARTY_NOTICES.txt [-goos windows] [-tags t1,t2] [pkg ...]
//
// With no packages it covers the desktop app (.) and the CLI (./cmd/isobuilder-cli).
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// module is the part of `go list -json` output this command reads.
type module struct {
	Path    string
	Version string
	Dir     string
	Main    bool
	Replace *module
}

type pkg struct {
	ImportPath string
	Standard   bool
	Module     *module
}

// licenceFile reports whether a file name in a module root is a licence or notice text.
func licenceFile(name string) bool {
	n := strings.ToUpper(name)
	for _, p := range []string{"LICENSE", "LICENCE", "COPYING", "NOTICE", "UNLICENSE", "PATENTS"} {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

// collect parses the concatenated JSON objects of `go list -deps -json` and returns the
// non-main modules, one entry per module path, sorted by path.
func collect(r io.Reader) ([]module, error) {
	dec := json.NewDecoder(r)
	seen := map[string]module{}
	for {
		var p pkg
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		if p.Standard || p.Module == nil || p.Module.Main {
			continue
		}
		m := *p.Module
		if m.Replace != nil {
			m.Version, m.Dir = m.Replace.Version, m.Replace.Dir
		}
		seen[m.Path] = m
	}
	out := make([]module, 0, len(seen))
	for _, m := range seen {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// write renders the notices. readDir and readFile are injected for tests.
func write(w io.Writer, mods []module, readDir func(string) ([]os.DirEntry, error), readFile func(string) ([]byte, error)) error {
	fmt.Fprintln(w, "Third-party notices")
	fmt.Fprintln(w, "===================")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "The ISO Builder binaries include the Go modules listed below. Each section gives the")
	fmt.Fprintln(w, "module, its version and the licence and notice files it ships, unchanged.")
	fmt.Fprintln(w, "Software that the builder downloads into an ISO is listed in LICENCES.md.")
	fmt.Fprintln(w)
	var missing []string
	for _, m := range mods {
		entries, err := readDir(m.Dir)
		if err != nil {
			return fmt.Errorf("%s: %w", m.Path, err)
		}
		var files []string
		for _, e := range entries {
			if !e.IsDir() && licenceFile(e.Name()) {
				files = append(files, e.Name())
			}
		}
		sort.Strings(files)
		if len(files) == 0 {
			missing = append(missing, m.Path)
			continue
		}
		fmt.Fprintf(w, "--------------------------------------------------------------------------------\n%s %s\n", m.Path, m.Version)
		for _, f := range files {
			b, err := readFile(filepath.Join(m.Dir, f))
			if err != nil {
				return fmt.Errorf("%s: %w", m.Path, err)
			}
			fmt.Fprintf(w, "\n--- %s ---\n\n%s", f, bytes.TrimRight(b, "\n"))
			fmt.Fprintln(w)
		}
		fmt.Fprintln(w)
	}
	if len(missing) > 0 {
		return fmt.Errorf("no licence file found for: %s", strings.Join(missing, ", "))
	}
	return nil
}

func main() {
	out := flag.String("o", "THIRD_PARTY_NOTICES.txt", "output file")
	tags := flag.String("tags", "desktop,production", "build tags used for the release binaries")
	goos := flag.String("goos", "", "target OS of the release binaries (default: the host's)")
	flag.Parse()
	pkgs := flag.Args()
	if len(pkgs) == 0 {
		pkgs = []string{".", "./cmd/isobuilder-cli"}
	}
	args := append([]string{"list", "-deps", "-json=ImportPath,Standard,Module", "-tags", *tags}, pkgs...)
	cmd := exec.Command("go", args...)
	cmd.Stderr = os.Stderr
	if *goos != "" {
		cmd.Env = append(os.Environ(), "GOOS="+*goos)
	}
	raw, err := cmd.Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "notices: go list:", err)
		os.Exit(1)
	}
	mods, err := collect(bytes.NewReader(raw))
	if err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
	var buf bytes.Buffer
	if err := write(&buf, mods, os.ReadDir, os.ReadFile); err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, buf.Bytes(), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
	fmt.Printf("notices: %d modules -> %s\n", len(mods), *out)
}
