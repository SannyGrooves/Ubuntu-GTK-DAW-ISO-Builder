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
	f.On("podman --version", hosttest.Response{Stdout: "podman version 5.6.0\n"})
	f.On("podman info --format {{.Host.Security.Rootless}}", hosttest.Response{Stdout: "true\n"})
	f.On("sh -c command -v *", hosttest.Response{Stdout: "/usr/bin/x\n"})
	f.On("vib --version", hosttest.Response{Stdout: "vib version 1.1.0\n"})
	f.On("df -Pk /home/test/.cache/isobuilder/work", hosttest.Response{Stdout: "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sdc 1056763060 12345 104857600 2% /\n"})
	f.On("cat /proc/meminfo", hosttest.Response{Stdout: "MemTotal:       16303100 kB\nMemFree: 1 kB\n"})
	f.On("nproc", hosttest.Response{Stdout: "16\n"})
	f.On("getent hosts deb.debian.org", hosttest.Response{Stdout: "151.101.2.132 deb.debian.org\n"})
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
	if rep.Engine != "podman" {
		t.Errorf("engine = %q", rep.Engine)
	}
}

func TestProblemsAreReportedHonestly(t *testing.T) {
	f := healthy()
	f.Caps = host.Capabilities{KVM: false, KVMDetail: "no kvm"}
	f.On("vib --version", hosttest.Response{Stdout: "vib version 1.0.4\n"})
	f.On("df -Pk /home/test/.cache/isobuilder/work", hosttest.Response{Stdout: "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sdc 1 1 10485760 2% /\n"})
	f.On("nproc", hosttest.Response{Code: 1})
	f.On("sh -c command -v qemu-system-x86_64", hosttest.Response{Code: 1})
	f.On("sh -c command -v xorriso", hosttest.Response{Code: 1})
	rep := Run(context.Background(), f, Defaults())
	got := statuses(rep)
	want := map[string]Status{"PF-VIB": Fail, "PF-DISK": Fail, "PF-CPU": Skipped, "PF-KVM": Warn, "PF-QEMU": Warn, "PF-ISO-TOOLS": Fail, "PF-RAM": Pass}
	for id, s := range want {
		if got[id] != s {
			t.Errorf("%s = %s, want %s", id, got[id], s)
		}
	}
	if !rep.Failed() {
		t.Error("report should be failed")
	}
}

func TestUnreadableVibVersionIsAWarningNotAPass(t *testing.T) {
	f := healthy()
	f.On("vib --version", hosttest.Response{Stdout: "Usage: vib ...\n"})
	f.On("vib version", hosttest.Response{Code: 1})
	if s := statuses(Run(context.Background(), f, Defaults()))["PF-VIB"]; s != Warn {
		t.Fatalf("PF-VIB = %s, want warn", s)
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

func TestNoEngineFails(t *testing.T) {
	f := healthy()
	delete(f.Responses, "podman --version")
	if s := statuses(Run(context.Background(), f, Defaults()))["PF-ENGINE"]; s != Fail {
		t.Fatalf("PF-ENGINE = %s", s)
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
