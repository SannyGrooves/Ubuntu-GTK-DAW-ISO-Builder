package preflight

import (
	"context"
	"strings"
	"testing"

	"isobuilder/internal/host/hosttest"
)

// analysis2404 is the "disk" object 00-analyze.sh wrote for ubuntu-24.04.5.1-desktop-amd64.iso.
const analysis2404 = `{"release":"24.04","disk":{"dropped_bytes":176538714,"iso_bytes":6250332160,
 "layers":{"base":{"name":"minimal","packed":2238521344,"unpacked":4807110656},
 "live":{"name":"minimal.standard.live","packed":1220841472,"unpacked":1859641344},
 "standard":{"name":"minimal.standard","packed":561098752,"unpacked":1691381760}},
 "squashfs_bytes":4196945920}}`

func TestParseDiskFacts(t *testing.T) {
	f, ok := ParseDiskFacts([]byte(analysis2404))
	if !ok || f.ISOBytes != 6250332160 || f.Layers["standard"].Unpacked != 1691381760 {
		t.Fatalf("got %+v, %v", f, ok)
	}
	for _, bad := range []string{`{}`, `{"disk":{"iso_bytes":1}}`, `not json`,
		`{"disk":{"iso_bytes":1,"layers":{"base":{"packed":1,"unpacked":1},"standard":{"packed":1,"unpacked":1},"live":{"packed":1}}}}`} {
		if _, ok := ParseDiskFacts([]byte(bad)); ok {
			t.Errorf("%s: parsed, want the fixed floor", bad)
		}
	}
}

func TestPlanGrowsWithOptions(t *testing.T) {
	f, _ := ParseDiskFacts([]byte(analysis2404))
	plain := Plan(f, PlanOptions{})
	boot := Plan(f, PlanOptions{BootTest: true})
	wine := Plan(f, PlanOptions{BootTest: true, Wine: true})
	lean := Plan(f, PlanOptions{BootTest: true, Lean: true})
	copyOut := Plan(f, PlanOptions{CopyOutSameDisk: true})
	copyBoot := Plan(f, PlanOptions{BootTest: true, CopyOutSameDisk: true})
	if !(plain.Total < boot.Total && boot.Total < wine.Total && lean.Total < boot.Total && plain.Total < copyOut.Total) {
		t.Fatalf("plain %d, boot %d, wine %d, lean %d, copy %d", plain.Total, boot.Total, wine.Total, lean.Total, copyOut.Total)
	}
	// With a boot test the output copy reuses the deleted test copy's space.
	if copyBoot.Total != boot.Total {
		t.Fatalf("copy-out with boot test %d, want %d", copyBoot.Total, boot.Total)
	}
	var parts int64
	for _, p := range wine.Parts {
		parts += p.Bytes
	}
	if wine.Total != parts+wine.Margin || wine.Margin <= 0 {
		t.Fatalf("total %d != parts %d + margin %d", wine.Total, parts, wine.Margin)
	}
	if s := wine.String(); !strings.Contains(s, "boot-test copy") || !strings.HasPrefix(s, strings.Split(s, " ")[0]+" GiB") {
		t.Fatalf("String() = %q", s)
	}
}

func df(availKB string) hosttest.Response {
	return hosttest.Response{Stdout: "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sdc 1 1 " + availKB + " 2% /\n"}
}

// A planted low-disk case fails with the computed number in the message (U7 test).
func TestCheckBuildDiskFailsWithTheComputedNumber(t *testing.T) {
	f, _ := ParseDiskFacts([]byte(analysis2404))
	plan := Plan(f, PlanOptions{BootTest: true})
	fake := hosttest.New()
	work := "/home/test/.cache/isobuilder/work/studio"
	fake.On("df -Pk /home/test/.cache/isobuilder/work", df("10485760")) // 10 GiB
	fake.On("sh -c du -sxk -- '"+work+"' 2>/dev/null || true", hosttest.Response{Stdout: "2097152\t" + work + "\n"})
	r := CheckBuildDisk(context.Background(), fake, work, plan)
	if r.Status != Fail {
		t.Fatalf("status %s: %s", r.Status, r.Detail)
	}
	planned := strings.Split(plan.String(), " ")[0] + " GiB"
	if !strings.Contains(r.Title, planned) || !strings.Contains(r.Detail, "2.0 GiB already in the work directory") || !strings.Contains(r.Fix, "Free at least") {
		t.Fatalf("%+v (want %q in the title)", r, planned)
	}

	// Enough room once the earlier run's files are counted.
	fake.On("df -Pk /home/test/.cache/isobuilder/work", df("104857600")) // 100 GiB
	if r := CheckBuildDisk(context.Background(), fake, work, plan); r.Status != Pass {
		t.Fatalf("status %s: %s", r.Status, r.Detail)
	}
}

func TestCheckBuildDiskSkipsWhenDfFails(t *testing.T) {
	f, _ := ParseDiskFacts([]byte(analysis2404))
	r := CheckBuildDisk(context.Background(), hosttest.New(), "/w/x", Plan(f, PlanOptions{}))
	if r.Status != Skipped {
		t.Fatalf("status %s, want skipped (rule 6)", r.Status)
	}
}
