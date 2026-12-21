package workflow

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"time"

	"isobuilder/internal/build"
	"isobuilder/internal/host"
	"isobuilder/internal/preflight"
)

// emit sends an event when a listener is set.
func emit(on func(build.Event), e build.Event) {
	if on != nil {
		if e.Time.IsZero() {
			e.Time = time.Now()
		}
		on(e)
	}
}

// diskPlan computes the disk plan of a build from the analysis in the work directory (v2 U7,
// D-042). ok is false when there is no analysis with sizes (a project made before U7); the
// fixed preflight floor then stays the only disk check.
func diskPlan(ctx context.Context, a host.Adapter, work string, in build.Input, bootTest bool) (preflight.DiskPlan, bool) {
	b, err := build.ReadReport(ctx, a, work, "analysis.json")
	if err != nil {
		return preflight.DiskPlan{}, false
	}
	f, ok := preflight.ParseDiskFacts(b)
	if !ok {
		return preflight.DiskPlan{}, false
	}
	lean, _ := in.Legacy.Options["lean"].(bool)
	return preflight.Plan(f, preflight.PlanOptions{Lean: lean, Wine: in.Wine.Enabled, BootTest: bootTest, CopyOutSameDisk: sameDisk(a)}), true
}

// ProjectDiskPlan is the plan for a project's next build, for the build page and
// `preflight --project`. ok is false without an analysis that has sizes.
func ProjectDiskPlan(ctx context.Context, a host.Adapter, dir string, bootTest bool) (preflight.DiskPlan, string, bool) {
	g, res, err := Open(dir)
	if err != nil {
		return preflight.DiskPlan{}, "", false
	}
	b, err := build.ReadReport(ctx, a, g.Project.WorkDir, "analysis.json")
	if err != nil {
		return preflight.DiskPlan{}, "", false
	}
	f, ok := preflight.ParseDiskFacts(b)
	if !ok {
		return preflight.DiskPlan{}, "", false
	}
	return preflight.Plan(f, preflight.PlanOptions{Lean: res.Recipe.Legacy.Options.Lean, Wine: g.Project.Wine.Enabled, BootTest: bootTest,
			CopyOutSameDisk: sameDisk(a)}),
		g.Project.WorkDir, true
}

// sameDisk reports whether the output folder is likely on the work directory's disk: on Linux
// the project folder and the work directory usually share one disk; from WSL2 the ISO is copied
// to a Windows drive.
func sameDisk(a host.Adapter) bool { return a.Name() == "linux-native" }

// DiskReport is <project>/<os-id>/disk.json: the plan and what the build measured.
type DiskReport struct {
	Planned    bool               `json:"planned"`
	Plan       preflight.DiskPlan `json:"plan"`
	PlanMiB    int64              `json:"plan_mib,omitempty"`
	PeakMiB    int64              `json:"peak_mib"` // -1 when nothing was measured
	Stages     []build.StageDisk  `json:"stages"`
	Difference *float64           `json:"difference,omitempty"` // (plan - peak) / peak
	Note       string             `json:"note"`
}

func writeDiskReport(file string, plan preflight.DiskPlan, planned bool, d *build.DiskLog) {
	rep := DiskReport{Planned: planned, Plan: plan, PeakMiB: d.PeakMiB(), Stages: d.Stages(),
		Note: "MiB in the work directory (its size at the start plus the file system's growth since); stages skipped by resume are not listed"}
	if planned {
		rep.PlanMiB = plan.Total >> 20
		if rep.PeakMiB > 0 {
			diff := float64(rep.PlanMiB-rep.PeakMiB) / float64(rep.PeakMiB)
			rep.Difference = &diff
		}
	}
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	_ = os.WriteFile(file, append(b, '\n'), 0o644)
}

// cleanBootTestCopy removes the boot test's copy of the ISO and its scratch folder after a
// finished build (v2 U7). 97-boot-test.sh writes it again when a boot test runs next.
func cleanBootTestCopy(ctx context.Context, a host.Adapter, work string, on func(build.Event)) {
	code, err := a.Run(ctx, host.Command{Args: []string{"rm", "-rf", "--", path.Join(work, "boot-test.iso"), path.Join(work, "boot-test")}, Root: true})
	if err != nil || code != 0 {
		emit(on, build.Event{Stage: "cleanup", Status: "warning", Message: "the boot-test copy could not be removed; delete " + path.Join(work, "boot-test.iso") + " by hand"})
		return
	}
	emit(on, build.Event{Stage: "cleanup", Status: "passed", Message: "boot-test copy removed (--keep-work keeps it)"})
}
