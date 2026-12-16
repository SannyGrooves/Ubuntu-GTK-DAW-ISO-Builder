package preflight

import (
	"context"
	"testing"

	"isobuilder/internal/host"
	"isobuilder/internal/host/hosttest"
)

func healthy() *hosttest.Fake {
	f := hosttest.New()
	f.Caps = host.Capabilities{KVM: true}
	f.On("uname -sr", hosttest.Response{Stdout: "Linux 6.18.54.1-microsoft-standard-WSL2\n"})
	f.On("mkdir -p /home/test/.cache/isobuilder/work", hosttest.Response{})
	f.On("sh -c command -v *", hosttest.Response{Stdout: "/usr/bin/x\n"})
	f.On("stat -f -c %T /home/test/.cache/isobuilder/work", hosttest.Response{Stdout: "ext2/ext3\n"})
	f.On("python3 -c import yaml", hosttest.Response{})
	f.On("id -u", hosttest.Response{Stdout: "0\n"})
	f.On("df -Pk /home/test/.cache/isobuilder/work", hosttest.Response{Stdout: "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sdc 1056763060 12345 104857600 2% /\n"})
	f.On("cat /proc/meminfo", hosttest.Response{Stdout: "MemTotal:       16303100 kB\nMemFree: 1 kB\n"})
	f.On("nproc", hosttest.Response{Stdout: "16\n"})
	f.On("getent hosts archive.ubuntu.com", hosttest.Response{Stdout: "185.125.190.81 archive.ubuntu.com\n"})
	return f
}

func statuses(r Report) map[string]Status {
	m := map[string]Status{}
	for _, c := range r.Results {
		m[c.ID] = c.Status
	}
	return m
}

func TestHealthyEnvironmentPasses(t *testing.T) {
	rep := Run(context.Background(), healthy(), Defaults())
	if rep.Failed() {
		t.Fatalf("unexpected failure: %+v", rep.Results)
	}
	for id, s := range statuses(rep) {
		if s != Pass {
			t.Errorf("%s = %s, want pass", id, s)
		}
	}
}

func TestProblemsAreReportedHonestly(t *testing.T) {
	f := healthy()
	f.Caps = host.Capabilities{KVM: false, KVMDetail: "no kvm"}
	f.On("df -Pk /home/test/.cache/isobuilder/work", hosttest.Response{Stdout: "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sdc 1 1 10485760 2% /\n"})
	f.On("nproc", hosttest.Response{Code: 1})
	f.On("sh -c command -v qemu-system-x86_64", hosttest.Response{Code: 1})
	f.On("sh -c command -v xorriso", hosttest.Response{Code: 1})
	rep := Run(context.Background(), f, Defaults())
	got := statuses(rep)
	want := map[string]Status{"PF-DISK": Fail, "PF-CPU": Skipped, "PF-KVM": Warn, "PF-QEMU": Warn, "PF-ISO-TOOLS": Fail, "PF-RAM": Pass}
	for id, s := range want {
		if got[id] != s {
			t.Errorf("%s = %s, want %s", id, got[id], s)
		}
	}
	if !rep.Failed() {
		t.Error("report should be failed")
	}
}

// When the environment cannot start, nothing may claim a tool is missing (rule 6).
func TestUnreachableEnvironmentSkipsEverything(t *testing.T) {
	f := hosttest.New()
	f.Default = &hosttest.Response{Code: -1, Stdout: "Failed to attach disk: ERROR_SHARING_VIOLATION"}
	rep := Run(context.Background(), f, Defaults())
	if len(rep.Results) != len(checkIDs)+1 {
		t.Fatalf("got %d results", len(rep.Results))
	}
	if rep.Results[0].ID != "PF-REACH" || rep.Results[0].Status != Fail {
		t.Fatalf("first result %+v", rep.Results[0])
	}
	for _, r := range rep.Results[1:] {
		if r.Status != Skipped {
			t.Errorf("%s = %s, want skipped", r.ID, r.Status)
		}
	}
	if !rep.Failed() {
		t.Error("report should be failed")
	}
}

// The Ubuntu remaster pipeline needs squashfs-tools; a missing unsquashfs must fail.
func TestMissingSquashfsToolsFails(t *testing.T) {
	f := healthy()
	f.On("sh -c command -v unsquashfs", hosttest.Response{Code: 1})
	if s := statuses(Run(context.Background(), f, Defaults()))["PF-ISO-TOOLS"]; s != Fail {
		t.Fatalf("PF-ISO-TOOLS = %s", s)
	}
}

// The skipped list must name the same checks, in the same order, as a normal run.
func TestCheckIDsMatchNormalRun(t *testing.T) {
	rep := Run(context.Background(), healthy(), Defaults())
	if len(rep.Results) != len(checkIDs)+1 {
		t.Fatalf("normal run has %d results, checkIDs has %d", len(rep.Results)-1, len(checkIDs))
	}
	for i, c := range checkIDs {
		if rep.Results[i+1].ID != c[0] {
			t.Errorf("position %d: run has %s, checkIDs has %s", i, rep.Results[i+1].ID, c[0])
		}
	}
}
