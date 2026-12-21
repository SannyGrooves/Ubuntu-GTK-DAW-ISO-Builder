package preflight

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"isobuilder/internal/host"
)

// DiskFacts are the sizes 00-analyze.sh records in analysis.json under "disk" (v2 U7, D-042).
type DiskFacts struct {
	ISOBytes      int64                `json:"iso_bytes"`
	SquashfsBytes int64                `json:"squashfs_bytes"` // every *.squashfs in /casper, packed
	DroppedBytes  int64                `json:"dropped_bytes"`  // language and variant files the build drops
	Layers        map[string]LayerSize `json:"layers"`         // base, standard, live
}

// LayerSize is one core layer: packed in the ISO and unpacked (casper .size file).
type LayerSize struct {
	Name     string `json:"name"`
	Packed   int64  `json:"packed"`
	Unpacked int64  `json:"unpacked"`
}

// ParseDiskFacts reads the "disk" object of analysis.json. ok is false for an analysis made
// before U7, which has no sizes; the caller then keeps the fixed floor.
func ParseDiskFacts(analysis []byte) (DiskFacts, bool) {
	var a struct {
		Disk *DiskFacts `json:"disk"`
	}
	if json.Unmarshal(analysis, &a) != nil || a.Disk == nil || a.Disk.ISOBytes <= 0 {
		return DiskFacts{}, false
	}
	for _, role := range []string{"base", "standard", "live"} {
		if l, ok := a.Disk.Layers[role]; !ok || l.Packed <= 0 || l.Unpacked <= 0 {
			return DiskFacts{}, false
		}
	}
	return *a.Disk, true
}

// PlanOptions are the recipe choices that change the disk need.
type PlanOptions struct {
	Lean     bool // only the base layer is unpacked into the root (D-019)
	Wine     bool // WineHQ, i386 libraries, the Wine 9.4 build for iLok
	BootTest bool // a test copy of the ISO is written next to the product ISO
	// CopyOutSameDisk: the ISO is copied to an output folder on the same disk. With a boot test
	// the copy reuses the test copy's space (it is deleted first); without one it adds an ISO.
	CopyOutSameDisk bool
}

// Model constants, measured on a real 24.04.5.1 build with Wine (docs/evidence/v2/u7, D-042).
const (
	gib = int64(1) << 30
	mib = int64(1) << 20
	// mergeFactor: merging the standard layer into the base gives a root slightly larger than
	// the two layers' sum (whiteouts and hard links that the merge copies; measured 1.04).
	mergeFactor = 1.04
	// addedBase is what the theme, audio, legacy and apps stages add to the unpacked root
	// (measured about 0.1 GiB), addedWine what Wine, i386 and the iLok Wine build add (2.0 GiB).
	addedBase = 256 * mib
	addedWine = 2 * gib
	// cacheBase and cacheWine are the fetched themes and extensions, and the WineHQ packages.
	cacheBase = 256 * mib
	cacheWine = 640 * mib
	// marginFraction and marginFixed cover logs, the QEMU firmware copies and the estimate's error.
	marginFraction = 0.05
	marginFixed    = 1 * gib
)

// DiskPart is one line of the plan.
type DiskPart struct {
	What  string `json:"what"`
	Bytes int64  `json:"bytes"`
}

// DiskPlan is the predicted peak use of the work directory for one build.
type DiskPlan struct {
	Parts  []DiskPart `json:"parts"`  // what is on disk at the peak
	Margin int64      `json:"margin"` // added on top of the parts
	Total  int64      `json:"total"`  // parts plus margin
}

// GiB returns the total in GiB, rounded up.
func (p DiskPlan) GiB() int { return int(math.Ceil(float64(p.Total) / float64(gib))) }

// String is the one-line form for the build page and preflight output.
func (p DiskPlan) String() string {
	var parts []string
	for _, x := range p.Parts {
		parts = append(parts, fmt.Sprintf("%s %.1f", x.What, float64(x.Bytes)/float64(gib)))
	}
	return fmt.Sprintf("%d GiB (%s, margin %.1f; GiB)", p.GiB(), strings.Join(parts, ", "), float64(p.Margin)/float64(gib))
}

// Plan predicts the peak disk use of a build from the source ISO's sizes. The peak is at the
// end of the build, while the boot test writes its copy of the ISO: the unpacked root and live
// layer (kept for resume, D-029), the ISO tree with the new layers, the product ISO and the
// test copy all exist at once. Extract has a smaller, earlier peak, which is also computed;
// the larger one counts.
func Plan(f DiskFacts, o PlanOptions) DiskPlan {
	base, std, live := f.Layers["base"], f.Layers["standard"], f.Layers["live"]
	root := base.Unpacked
	if !o.Lean {
		root = int64(float64(base.Unpacked+std.Unpacked) * mergeFactor)
	}
	added, cache := addedBase, cacheBase
	if o.Wine {
		added += addedWine
		cache += cacheWine
	}
	// The new root layer packs like the source's own base and standard layers did.
	ratio := float64(base.Packed+std.Packed) / float64(base.Unpacked+std.Unpacked)
	squashRoot := int64(float64(root+added) * ratio)
	// The ISO tree without any squashfs: boot files, pool, casper's small files.
	tree := f.ISOBytes - f.SquashfsBytes
	if tree < 0 {
		tree = 0
	}
	isoTree := tree + squashRoot + live.Packed
	product := isoTree
	end := []DiskPart{
		{"unpacked root", root + added},
		{"live layer", live.Unpacked},
		{"cache", cache},
		{"ISO tree", isoTree},
		{"ISO", product},
	}
	if o.BootTest {
		// The test copy, and its own live layer while it is written.
		end = append(end, DiskPart{"boot-test copy", product + live.Packed})
	} else if o.CopyOutSameDisk {
		end = append(end, DiskPart{"copy in the output folder", product})
	}
	// Extract: the three packed layers, the ISO tree, the base unpacked and the standard
	// layer unpacked twice (its own tree, then merged into the root), and the live layer.
	extract := base.Packed + std.Packed + live.Packed + tree + base.Unpacked + 2*std.Unpacked + live.Unpacked
	parts := end
	if extract > sumParts(end) {
		parts = []DiskPart{{"extract", extract}}
	}
	total := sumParts(parts)
	margin := int64(float64(total)*marginFraction) + marginFixed
	return DiskPlan{Parts: parts, Margin: margin, Total: total + margin}
}

func sumParts(p []DiskPart) int64 {
	var n int64
	for _, x := range p {
		n += x.Bytes
	}
	return n
}

// CheckBuildDisk compares the plan with what is free in the work directory, counting what the
// work directory already holds from an earlier run (a resumed build reuses it). It is the
// PF-DISK check for a project with an analysis; without one, the fixed floor applies.
func CheckBuildDisk(ctx context.Context, a host.Adapter, work string, p DiskPlan) Result {
	r := Result{ID: "PF-DISK", Title: fmt.Sprintf("Free disk space for this build (%d GiB planned)", p.GiB())}
	out, err := host.Output(ctx, a, "df", "-Pk", parentOf(work))
	if err != nil {
		r.Status, r.Detail = Skipped, "df failed: "+err.Error()
		return r
	}
	freeKB, err := parseDfAvail(out)
	if err != nil {
		r.Status, r.Detail = Skipped, err.Error()
		return r
	}
	usedKB := WorkUsedKiB(ctx, a, work)
	needKB := p.Total/1024 - usedKB
	if needKB < 0 {
		needKB = 0
	}
	r.Detail = fmt.Sprintf("plan %s; %.1f GiB free, %.1f GiB already in the work directory",
		p.String(), float64(freeKB)/(1024*1024), float64(usedKB)/(1024*1024))
	if freeKB < needKB {
		r.Status = Fail
		r.Fix = fmt.Sprintf("Free at least %.1f GiB more in the build environment, or move it to a larger drive.",
			float64(needKB-freeKB)/(1024*1024))
		return r
	}
	r.Status = Pass
	return r
}

// WorkUsedKiB is what the work directory holds now (du), 0 when it does not exist or du fails.
func WorkUsedKiB(ctx context.Context, a host.Adapter, work string) int64 {
	du, err := host.Output(ctx, a, "sh", "-c", "du -sxk -- "+shellQuote(work)+" 2>/dev/null || true")
	if err != nil {
		return 0
	}
	f := strings.Fields(du)
	if len(f) == 0 {
		return 0
	}
	n, _ := strconv.ParseInt(f[0], 10, 64)
	return n
}

func parentOf(p string) string {
	if i := strings.LastIndex(strings.TrimRight(p, "/"), "/"); i > 0 {
		return p[:i]
	}
	return "/"
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
