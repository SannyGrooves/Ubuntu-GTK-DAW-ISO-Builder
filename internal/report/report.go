// Package report generates the parts of the status documents that are derived from files in the
// repository, so they cannot drift from them (O12, D-040):
//
//   - docs/test-report.md: a table of every verify.json under docs/evidence (counts per status and
//     the not-run and failed checks), between the builds markers;
//   - features.md: the status summary (counts per status class and the list of open features),
//     between the summary markers. Every feature status must start with a known status class.
//
// Generate returns the new contents; Check reports which files differ from them.
package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"isobuilder/internal/verify"
)

// Files the generator owns a block in, relative to the repository root.
const (
	TestReport = "docs/test-report.md"
	Features   = "features.md"
	Evidence   = "docs/evidence"
)

const (
	buildsBegin  = "<!-- generated:builds (isobuilder-cli report; do not edit by hand) -->"
	buildsEnd    = "<!-- /generated:builds -->"
	summaryBegin = "<!-- generated:summary (isobuilder-cli report; do not edit by hand) -->"
	summaryEnd   = "<!-- /generated:summary -->"
)

// statusClasses are the allowed leading words of a feature status, in display order. A status
// matches the first class it starts with, so "done, unverified" comes before "done".
var statusClasses = []string{"done, unverified", "done", "in progress", "spike", "planned", "blocked", "not run", "not offered", "retired"}

// openClasses are the status classes listed as open in the summary.
var openClasses = map[string]bool{"in progress": true, "spike": true, "planned": true, "blocked": true, "not run": true}

// Generate reads the repository at root and returns the regenerated files (path → content).
func Generate(root string) (map[string][]byte, error) {
	out := map[string][]byte{}

	tr, err := os.ReadFile(filepath.Join(root, TestReport))
	if err != nil {
		return nil, err
	}
	rows, err := evidenceRows(os.DirFS(root))
	if err != nil {
		return nil, err
	}
	out[TestReport] = replaceBlock(tr, buildsBegin, buildsEnd, "## Verification results on record\n\n", buildsTable(rows))

	ft, err := os.ReadFile(filepath.Join(root, Features))
	if err != nil {
		return nil, err
	}
	feats, err := ParseFeatures(ft)
	if err != nil {
		return nil, err
	}
	out[Features] = replaceBlock(ft, summaryBegin, summaryEnd, "## Status summary\n\n", featureSummary(feats))
	return out, nil
}

// Check returns the files under root whose content differs from the generated content.
func Check(root string) ([]string, error) {
	gen, err := Generate(root)
	if err != nil {
		return nil, err
	}
	var stale []string
	for p, want := range gen {
		have, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(normalize(have), want) {
			stale = append(stale, p)
		}
	}
	sort.Strings(stale)
	return stale, nil
}

// Write regenerates the files under root and returns the ones it changed.
func Write(root string) ([]string, error) {
	stale, err := Check(root)
	if err != nil || len(stale) == 0 {
		return stale, err
	}
	gen, err := Generate(root)
	if err != nil {
		return nil, err
	}
	for _, p := range stale {
		if err := os.WriteFile(filepath.Join(root, p), gen[p], 0o644); err != nil {
			return nil, err
		}
	}
	return stale, nil
}

func normalize(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }

// replaceBlock puts body between the begin and end markers. When the markers are missing, the
// block is appended at the end of the file under heading.
func replaceBlock(doc []byte, begin, end, heading, body string) []byte {
	s := string(normalize(doc))
	block := begin + "\n" + body + end
	i := strings.Index(s, begin)
	j := strings.Index(s, end)
	if i >= 0 && j > i {
		return []byte(s[:i] + block + s[j+len(end):])
	}
	s = strings.TrimRight(s, "\n") + "\n\n" + heading + block + "\n"
	return []byte(s)
}

// Row is one verify.json on record.
type Row struct {
	Path                         string // relative to docs/evidence, without /verify.json
	Passed, Failed, NotRun, Info int
	FailedIDs, NotRunIDs         []string
}

func evidenceRows(fsys fs.FS) ([]Row, error) {
	var rows []Row
	err := fs.WalkDir(fsys, Evidence, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && p == Evidence {
				return fs.SkipDir
			}
			return err
		}
		if d.IsDir() || d.Name() != "verify.json" {
			return nil
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		var rep verify.Report
		if err := json.Unmarshal(b, &rep); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		r := Row{Path: strings.TrimPrefix(path.Dir(p), Evidence+"/")}
		for _, c := range rep.Checks {
			switch c.Status {
			case verify.Passed:
				r.Passed++
			case verify.Failed:
				r.Failed++
				r.FailedIDs = append(r.FailedIDs, c.ID)
			case verify.Info:
				r.Info++
			default:
				r.NotRun++
				r.NotRunIDs = append(r.NotRunIDs, c.ID)
			}
		}
		rows = append(rows, r)
		return nil
	})
	sort.Slice(rows, func(i, j int) bool { return rows[i].Path < rows[j].Path })
	return rows, err
}

func buildsTable(rows []Row) string {
	var b strings.Builder
	b.WriteString("Every `verify.json` under `docs/evidence/`, counted by `isobuilder-cli report`.\n\n")
	b.WriteString("| Evidence | Passed | Failed | Not run | Info | Failed checks | Not-run checks |\n")
	b.WriteString("|---|---:|---:|---:|---:|---|---|\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "| `%s` | %d | %d | %d | %d | %s | %s |\n", r.Path, r.Passed, r.Failed, r.NotRun, r.Info, idList(r.FailedIDs), idList(r.NotRunIDs))
	}
	if len(rows) == 0 {
		b.WriteString("| (none) | 0 | 0 | 0 | 0 | — | — |\n")
	}
	return b.String()
}

func idList(ids []string) string {
	if len(ids) == 0 {
		return "—"
	}
	q := make([]string, len(ids))
	for i, id := range ids {
		q[i] = "`" + id + "`"
	}
	return strings.Join(q, ", ")
}

// Feature is one row of a features.md table.
type Feature struct {
	ID, Name, Status, Class string
}

var featureRow = regexp.MustCompile(`^\| ([A-Z]+-[0-9]+[a-z]?) \|(.*)\|$`)

// ParseFeatures reads the feature tables. The status is the last column; its class is the
// leading status word, which must be one of statusClasses.
func ParseFeatures(doc []byte) ([]Feature, error) {
	var out []Feature
	var bad []string
	for _, line := range strings.Split(string(normalize(doc)), "\n") {
		m := featureRow.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		cols := strings.Split(m[2], "|")
		status := strings.TrimSpace(cols[len(cols)-1])
		f := Feature{ID: m[1], Name: strings.TrimSpace(cols[0]), Status: status, Class: classOf(status)}
		if f.Class == "" {
			bad = append(bad, fmt.Sprintf("%s (%q)", f.ID, status))
		}
		out = append(out, f)
	}
	if len(bad) > 0 {
		return nil, fmt.Errorf("%s: status must start with one of %s: %s", Features, strings.Join(statusClasses, ", "), strings.Join(bad, "; "))
	}
	return out, nil
}

func classOf(status string) string {
	s := strings.ToLower(status)
	for _, c := range statusClasses {
		if s == c || strings.HasPrefix(s, c+" ") || strings.HasPrefix(s, c+",") || strings.HasPrefix(s, c+";") ||
			strings.HasPrefix(s, c+":") || strings.HasPrefix(s, c+"(") {
			return c
		}
	}
	return ""
}

func featureSummary(feats []Feature) string {
	count := map[string]int{}
	for _, f := range feats {
		count[f.Class]++
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d features, counted from the tables below by `isobuilder-cli report`.\n\n", len(feats))
	b.WriteString("| Status | Features |\n|---|---:|\n")
	for _, c := range statusClasses {
		if count[c] > 0 {
			fmt.Fprintf(&b, "| %s | %d |\n", c, count[c])
		}
	}
	b.WriteString("\nOpen:\n\n")
	n := 0
	for _, f := range feats {
		if openClasses[f.Class] {
			fmt.Fprintf(&b, "- %s %s: %s\n", f.ID, f.Name, f.Status)
			n++
		}
	}
	if n == 0 {
		b.WriteString("- none\n")
	}
	return b.String()
}
