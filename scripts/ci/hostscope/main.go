// Command hostscope fails when the repository mentions a host platform outside the two supported
// ones (brief rule 1). Patterns live in patterns.txt; allowed exceptions live in allowlist.txt and
// may only cover theme-stack references, this check's own files and its fixtures.
//
// Usage: go run ./scripts/ci/hostscope [repo root]
package main

import (
	"bufio"
	"bytes"
	_ "embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

//go:embed patterns.txt
var patternsFile string

//go:embed allowlist.txt
var allowlistFile string

// skipDirs are never scanned: VCS data, build output and fetched dependencies.
var skipDirs = map[string]bool{".git": true, "node_modules": true, "dist": true, "bin": true,
	// Reference material that is never built or shipped: the archived earlier build,
	// upstream reference clones, stock ISOs and work trees.
	"old-build": true, "upstream": true, "isos": true, "work": true}

// ownFiles are this check's own sources and fixtures, which must contain the patterns.
const ownDir = "scripts/ci/hostscope"

type finding struct {
	file string
	line int
	text string
	pat  string
}

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	pats, err := compile(patternsFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	allow := parseAllow(allowlistFile)
	finds, err := scan(root, pats, allow)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, f := range finds {
		fmt.Printf("%s:%d: matches %q: %s\n", f.file, f.line, f.pat, strings.TrimSpace(f.text))
	}
	if len(finds) > 0 {
		fmt.Printf("host-scope check FAILED: %d finding(s)\n", len(finds))
		os.Exit(1)
	}
	fmt.Println("host-scope check passed")
}

func compile(src string) ([]*regexp.Regexp, error) {
	var out []*regexp.Regexp
	for _, ln := range strings.Split(src, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		re, err := regexp.Compile("(?i)" + ln)
		if err != nil {
			return nil, fmt.Errorf("patterns.txt: %q: %w", ln, err)
		}
		out = append(out, re)
	}
	return out, nil
}

type allowEntry struct {
	glob   string
	substr string
}

// parseAllow reads "path-glob<TAB>substring" lines: a matching line in a matching file is allowed
// when it also contains the substring (case-insensitive).
func parseAllow(src string) []allowEntry {
	var out []allowEntry
	for _, ln := range strings.Split(src, "\n") {
		if strings.TrimSpace(ln) == "" || strings.HasPrefix(strings.TrimSpace(ln), "#") {
			continue
		}
		g, s, ok := strings.Cut(ln, "\t")
		if !ok {
			continue
		}
		out = append(out, allowEntry{glob: strings.TrimSpace(g), substr: strings.ToLower(strings.TrimSpace(s))})
	}
	return out
}

func allowed(rel, line string, allow []allowEntry) bool {
	low := strings.ToLower(line)
	for _, a := range allow {
		if ok, _ := filepath.Match(a.glob, rel); ok && strings.Contains(low, a.substr) {
			return true
		}
	}
	return false
}

func scan(root string, pats []*regexp.Regexp, allow []allowEntry) ([]finding, error) {
	var out []finding
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if skipDirs[d.Name()] || rel == ownDir {
				return filepath.SkipDir
			}
			return nil
		}
		// File and folder names count too.
		for _, re := range pats {
			if re.MatchString(rel) && !allowed(rel, rel, allow) {
				out = append(out, finding{rel, 0, rel, re.String()})
			}
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0 {
			return nil // binary
		}
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Buffer(make([]byte, 1024*1024), 1024*1024)
		for n := 1; sc.Scan(); n++ {
			line := sc.Text()
			for _, re := range pats {
				if re.MatchString(line) && !allowed(rel, line, allow) {
					out = append(out, finding{rel, n, line, re.String()})
					break
				}
			}
		}
		return sc.Err()
	})
	return out, err
}
