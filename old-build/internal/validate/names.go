// Package validate checks names and paths that must survive both hosts (brief section 4):
// Windows-hostile file names, case collisions and long paths.
package validate

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxWindowsPath is the classic Windows path limit. Longer paths need long-path support
// and many tools still fail on them, so they are reported.
const MaxWindowsPath = 260

// MaxNameBytes is the longest file name on ext4 and NTFS (255 bytes / UTF-16 units; we use bytes,
// which is stricter).
const MaxNameBytes = 255

var reserved = func() map[string]bool {
	m := map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true, "CONIN$": true, "CONOUT$": true}
	for _, p := range []string{"COM", "LPT"} {
		for _, d := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³"} {
			m[p+d] = true
		}
	}
	return m
}()

// Problem describes one invalid name or path.
type Problem struct {
	Path   string
	Reason string
}

func (p Problem) String() string { return p.Path + ": " + p.Reason }

// FileName checks one path element. It returns nil when the name is safe on both hosts.
func FileName(name string) error {
	switch {
	case name == "":
		return fmt.Errorf("empty name")
	case name == "." || name == "..":
		return fmt.Errorf("%q is not a file name", name)
	case !utf8.ValidString(name):
		return fmt.Errorf("name is not valid UTF-8")
	case len(name) > MaxNameBytes:
		return fmt.Errorf("name is %d bytes; the limit is %d", len(name), MaxNameBytes)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("name contains a control character")
		}
		if strings.ContainsRune(`<>:"/\|?*`, r) {
			return fmt.Errorf("name contains %q, which Windows does not allow", r)
		}
	}
	if last, _ := utf8.DecodeLastRuneInString(name); last == '.' || last == ' ' {
		return fmt.Errorf("name ends with a dot or space, which Windows strips")
	}
	if unicode.IsSpace([]rune(name)[0]) {
		return fmt.Errorf("name starts with a space")
	}
	base := name
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	if reserved[strings.ToUpper(strings.TrimRight(base, " "))] {
		return fmt.Errorf("%q is a reserved device name on Windows", base)
	}
	return nil
}

// Paths checks slash-separated relative paths: every element, case collisions (two entries that
// differ only in case collide on NTFS), and total length when placed under rootLen characters.
func Paths(paths []string, rootLen int) []Problem {
	var probs []Problem
	seen := map[string]string{}
	for _, p := range paths {
		clean := path.Clean(strings.ReplaceAll(p, `\`, "/"))
		if strings.HasPrefix(clean, "/") || clean == ".." || strings.HasPrefix(clean, "../") {
			probs = append(probs, Problem{p, "path must be relative and stay inside its folder"})
			continue
		}
		for _, el := range strings.Split(clean, "/") {
			if err := FileName(el); err != nil {
				probs = append(probs, Problem{p, err.Error()})
				break
			}
		}
		if rootLen+1+len(clean) > MaxWindowsPath {
			probs = append(probs, Problem{p, fmt.Sprintf("full path would be %d characters; keep it under %d", rootLen+1+len(clean), MaxWindowsPath)})
		}
		key := strings.ToLower(clean)
		if other, ok := seen[key]; ok && other != clean {
			probs = append(probs, Problem{p, fmt.Sprintf("differs only in case from %q", other)})
		} else if !ok {
			seen[key] = clean
		}
		// A file and a directory prefix that differ only in case also collide.
		for d := path.Dir(clean); d != "." && d != "/"; d = path.Dir(d) {
			k := strings.ToLower(d)
			if other, ok := seen[k+"/"]; ok && other != d {
				probs = append(probs, Problem{p, fmt.Sprintf("folder %q differs only in case from %q", d, other)})
				break
			}
			seen[k+"/"] = d
		}
	}
	sort.SliceStable(probs, func(i, j int) bool { return probs[i].Path < probs[j].Path })
	return probs
}
