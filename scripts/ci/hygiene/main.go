// Command hygiene checks every text file in the repository for CRLF line endings and UTF-8 byte
// order marks (brief section 4: LF everywhere), and every path for names that break on Windows
// or collide by case.
//
// Usage: go run ./scripts/ci/hygiene [repo root]
package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"isobuilder/internal/validate"
)

var skipDirs = map[string]bool{".git": true, "node_modules": true, "dist": true, "bin": true}

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	probs, err := check(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, p := range probs {
		fmt.Println(p)
	}
	if len(probs) > 0 {
		fmt.Printf("hygiene check FAILED: %d problem(s)\n", len(probs))
		os.Exit(1)
	}
	fmt.Println("hygiene check passed")
}

func check(root string) ([]string, error) {
	var probs, paths []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		paths = append(paths, rel)
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0 {
			return nil // binary
		}
		if bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}) {
			probs = append(probs, rel+": starts with a UTF-8 byte order mark")
		}
		if i := bytes.Index(b, []byte("\r\n")); i >= 0 {
			line := bytes.Count(b[:i], []byte("\n")) + 1
			probs = append(probs, fmt.Sprintf("%s:%d: CRLF line ending (the repo uses LF)", rel, line))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Leave room for a typical Windows checkout root such as C:\Users\name\src\isobuilder.
	for _, p := range validate.Paths(paths, 60) {
		probs = append(probs, p.String())
	}
	return probs, nil
}
