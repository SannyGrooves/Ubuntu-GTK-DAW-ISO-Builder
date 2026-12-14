// Package search is the offline package search used by wizard page 3 (section 6).
//
// It holds the newest version of each binary package from the verified archive cache
// (internal/archive) and answers prefix and fuzzy queries in memory. An optional trigram
// index (Options.Trigram) narrows substring queries on large indexes; it is off by default.
package search

import (
	"sort"
	"strings"
	"unicode"

	"isobuilder/internal/archive"
	"isobuilder/internal/compat"
)

// Origin labels where a result comes from (UI badge).
const OriginOfficial = "stable official"

// Result is one search hit.
type Result struct {
	Origin          string `json:"origin"`
	Name            string `json:"name"`
	Version         string `json:"version"`
	Component       string `json:"component"`
	Suite           string `json:"suite"`
	InstalledSizeKB int64  `json:"installedSizeKB"`
	Summary         string `json:"summary"`
	Score           int    `json:"-"`
}

// Options for New.
type Options struct {
	Trigram bool // build a trigram index for substring queries
}

// Index is an immutable search index; it is safe for concurrent reads.
type Index struct {
	pk      []archive.Package // sorted by name
	names   []string          // lower-case names, same order
	summary []string          // lower-case first description line
	tri     map[[3]byte][]int32
}

// New builds an index from packages; only the newest version of each name is kept.
func New(pk []archive.Package, o Options) *Index {
	latest := archive.Latest(pk)
	ix := &Index{pk: make([]archive.Package, 0, len(latest))}
	for _, p := range latest {
		ix.pk = append(ix.pk, p)
	}
	sort.Slice(ix.pk, func(i, j int) bool { return ix.pk[i].Name < ix.pk[j].Name })
	ix.names = make([]string, len(ix.pk))
	ix.summary = make([]string, len(ix.pk))
	for i, p := range ix.pk {
		ix.names[i] = strings.ToLower(p.Name)
		ix.summary[i] = strings.ToLower(firstLine(p.Description))
	}
	if o.Trigram {
		ix.tri = map[[3]byte][]int32{}
		for i := range ix.pk {
			seen := map[[3]byte]bool{}
			for _, s := range []string{ix.names[i], ix.summary[i]} {
				for k := 0; k+3 <= len(s); k++ {
					t := [3]byte{s[k], s[k+1], s[k+2]}
					if !seen[t] {
						seen[t] = true
						ix.tri[t] = append(ix.tri[t], int32(i))
					}
				}
			}
		}
	}
	return ix
}

// Len is the number of distinct packages.
func (ix *Index) Len() int { return len(ix.pk) }

// Lookup implements compat.Index.
func (ix *Index) Lookup(name string) (compat.PackageInfo, bool) {
	i := sort.SearchStrings(ix.names, strings.ToLower(name))
	if i >= len(ix.names) || ix.pk[i].Name != name {
		return compat.PackageInfo{}, false
	}
	p := ix.pk[i]
	return compat.PackageInfo{Name: p.Name, Version: p.Version, Component: p.Component,
		InstalledSizeKB: p.InstalledSize, Depends: p.Depends}, true
}

// Search returns at most limit results, best first. Ranking: exact name, name prefix,
// name substring, summary substring, then fuzzy (subsequence) name matches.
func (ix *Index) Search(query string, limit int) []Result {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" || limit <= 0 {
		return nil
	}
	type scored struct{ i, s int32 }
	var hits []scored
	hit := make([]bool, len(ix.pk))
	add := func(i, score int) {
		hits = append(hits, scored{int32(i), int32(score)})
		hit[i] = true
	}
	// Prefix range by binary search.
	lo := sort.SearchStrings(ix.names, q)
	for i := lo; i < len(ix.names) && strings.HasPrefix(ix.names[i], q); i++ {
		s := 800 - len(ix.names[i])
		if ix.names[i] == q {
			s = 1000
		}
		add(i, s)
	}
	ix.eachCandidate(q, func(i int) {
		if hit[i] {
			return
		}
		switch {
		case strings.Contains(ix.names[i], q):
			add(i, 600-len(ix.names[i]))
		case strings.Contains(ix.summary[i], q):
			add(i, 400-len(ix.names[i]))
		}
	})
	if len(hits) < limit && isWord(q) {
		for i, n := range ix.names {
			if hit[i] {
				continue
			}
			if gap, ok := subsequence(n, q); ok {
				add(i, 200-gap-len(n))
			}
		}
	}
	// Names are sorted, so a lower row index breaks score ties alphabetically.
	sort.Slice(hits, func(a, b int) bool {
		if hits[a].s != hits[b].s {
			return hits[a].s > hits[b].s
		}
		return hits[a].i < hits[b].i
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]Result, 0, len(hits))
	for _, h := range hits {
		p := ix.pk[h.i]
		out = append(out, Result{Origin: OriginOfficial, Name: p.Name, Version: p.Version,
			Component: p.Component, Suite: p.Suite, InstalledSizeKB: p.InstalledSize,
			Summary: firstLine(p.Description), Score: int(h.s)})
	}
	return out
}

// eachCandidate calls fn for every row that may contain q: all rows without a trigram
// index, otherwise the intersection of q's trigram posting lists.
func (ix *Index) eachCandidate(q string, fn func(int)) {
	if ix.tri == nil || len(q) < 3 {
		for i := range ix.pk {
			fn(i)
		}
		return
	}
	var cur []int32
	for k := 0; k+3 <= len(q); k++ {
		list := ix.tri[[3]byte{q[k], q[k+1], q[k+2]}]
		if k == 0 {
			cur = append([]int32(nil), list...)
		} else {
			cur = intersect(cur, list)
		}
		if len(cur) == 0 {
			return
		}
	}
	for _, v := range cur {
		fn(int(v))
	}
}

func intersect(a, b []int32) []int32 {
	out := a[:0]
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			out = append(out, a[i])
			i++
			j++
		case a[i] < b[j]:
			i++
		default:
			j++
		}
	}
	return out
}

// subsequence reports whether q's characters appear in order in s, and the total gap.
func subsequence(s, q string) (int, bool) {
	gap, j, last := 0, 0, -1
	for i := 0; i < len(s) && j < len(q); i++ {
		if s[i] == q[j] {
			if last >= 0 {
				gap += i - last - 1
			}
			last = i
			j++
		}
	}
	return gap, j == len(q)
}

func isWord(q string) bool {
	if len(q) < 3 {
		return false
	}
	for _, r := range q {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '.' || r == '+') {
			return false
		}
	}
	return true
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
