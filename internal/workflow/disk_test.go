package workflow

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"isobuilder/internal/build"
	"isobuilder/internal/exitcode"
	"isobuilder/internal/host/hosttest"
)

const diskFacts = `,"disk":{"dropped_bytes":176538714,"iso_bytes":6250332160,
 "layers":{"base":{"name":"minimal","packed":2238521344,"unpacked":4807110656},
 "live":{"name":"minimal.standard.live","packed":1220841472,"unpacked":1859641344},
 "standard":{"name":"minimal.standard","packed":561098752,"unpacked":1691381760}},
 "squashfs_bytes":4196945920}}`

func diskEngine(freeKB string) *hosttest.Engine {
	e := engine()
	e.Reports["analysis.json"] = strings.TrimSuffix(analysis, "}") + diskFacts
	e.On("df -Pk /home/test/.cache/isobuilder/work", hosttest.Response{
		Stdout: "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sdc 1 1048576 " + freeKB + " 2% /\n"})
	return e
}

func confirmed(t *testing.T, e *hosttest.Engine) string {
	t.Helper()
	dir := newProject(t, e)
	g, _, _ := Open(dir)
	if _, err := Confirm(dir, g.Token, true); err != nil {
		t.Fatal(err)
	}
	return dir
}

// A planted low-disk case stops before any stage, with the computed number (v2 U7).
func TestBuildStopsWhenTheDiskPlanDoesNotFit(t *testing.T) {
	e := diskEngine("10485760") // 10 GiB free
	dir := confirmed(t, e)
	before := len(e.Scripts())
	var events []build.Event
	_, err := Build(context.Background(), e, dir, BuildOptions{Bundles: noBundles, BootTest: true,
		OnEvent: func(ev build.Event) { events = append(events, ev) }})
	if Code(err) != exitcode.PreflightFailed || !strings.Contains(err.Error(), "GiB planned") {
		t.Fatalf("got %v", err)
	}
	if len(e.Scripts()) != before {
		t.Fatalf("stages ran: %v", e.Scripts()[before:])
	}
	var plan *build.Event
	for i := range events {
		if events[i].Stage == "disk-plan" {
			plan = &events[i]
		}
	}
	if plan == nil || plan.Status != "failed" || plan.Time.IsZero() || !strings.Contains(plan.Message, "10.0 GiB free") {
		t.Fatalf("events %+v", events)
	}
}

func TestBuildRemovesTheTestCopyAndWritesTheDiskReport(t *testing.T) {
	e := diskEngine("104857600") // 100 GiB free
	dir := confirmed(t, e)
	_, _ = Build(context.Background(), e, dir, BuildOptions{Bundles: noBundles, BootTest: true})
	work := "/home/test/.cache/isobuilder/work/studio-desk"
	rm := "rm -rf -- " + work + "/boot-test.iso " + work + "/boot-test"
	if !contains(e.CommandLines(), rm) {
		t.Fatalf("test copy not removed: %v", e.CommandLines())
	}
	b, err := os.ReadFile(filepath.Join(dir, "studio-desk", "disk.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rep DiskReport
	if err := json.Unmarshal(b, &rep); err != nil || !rep.Planned || rep.PlanMiB <= 0 {
		t.Fatalf("disk.json %s (%v)", b, err)
	}

	// --keep-work keeps it.
	e2 := diskEngine("104857600")
	dir2 := confirmed(t, e2)
	_, _ = Build(context.Background(), e2, dir2, BuildOptions{Bundles: noBundles, BootTest: true, KeepWork: true})
	for _, c := range e2.CommandLines() {
		if strings.HasPrefix(c, "rm -rf -- ") && strings.Contains(c, "boot-test.iso") {
			t.Fatalf("test copy removed with KeepWork: %s", c)
		}
	}
}

// A project analyzed before U7 has no sizes: no plan, the build runs as before.
func TestBuildWithoutDiskFactsRuns(t *testing.T) {
	e := engine()
	dir := confirmed(t, e)
	_, err := Build(context.Background(), e, dir, BuildOptions{Bundles: noBundles})
	if Code(err) == exitcode.PreflightFailed {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "studio-desk", "disk.json"))
	if !strings.Contains(string(b), `"planned": false`) {
		t.Fatalf("disk.json %s", b)
	}
}
