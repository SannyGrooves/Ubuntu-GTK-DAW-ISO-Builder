package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"isobuilder/internal/build"
	"isobuilder/internal/exitcode"
	"isobuilder/internal/history"
	"isobuilder/internal/host/hosttest"
	"isobuilder/internal/project"
	"isobuilder/internal/verify"
)

const analysis = `{"volume_id":"Ubuntu 24.04.5 LTS amd64","release":"24.04","suite":"noble","gnome_shell_major":"46",
"install_sources_form":"list","kernel_preempt_config":{"7.0.0-31-generic":["CONFIG_PREEMPT_DYNAMIC=y"]}}`

func engine() *hosttest.Engine {
	e := hosttest.NewEngine()
	e.Reports["analysis.json"] = analysis
	e.Reports["iso-verify.json"] = `{"SHA256":"` + strings.Repeat("ab", 32) + `","Signature":"passed"}`
	e.Reports["software.csv"] = "name,version\nardour,8.4\n"
	e.Reports["verify-structure.txt"] = "iso-sha256|passed|ok\niso-label|passed|Studio Desk 24.04\n"
	return e
}

func noBundles(context.Context, project.Project) ([]build.Bundle, string, error) { return nil, "", nil }

func newProject(t *testing.T, e *hosttest.Engine) string {
	t.Helper()
	dir := t.TempDir()
	iso := filepath.Join(dir, "u.iso")
	os.WriteFile(iso, []byte("x"), 0o644)
	p, an, err := Create(context.Background(), e, NewOptions{Dir: dir, ISO: iso, Name: "Studio Desk", ID: "studio-desk"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if an.Suite != "noble" || p.Source.Suite != "noble" || !p.Source.SignatureOK || !p.Source.PreemptDynamic || p.ISOLabel != "Studio Desk 24.04" || p.Page != 2 {
		t.Fatalf("project %+v", p)
	}
	// Turn off what needs the network in a build (Wine, yabridge), like the real test project.
	p.Wine.Enabled, p.Wine.Yabridge = false, false
	if err := project.Save(dir, p, p.Updated); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCreateRejectsBadIDAndBadSource(t *testing.T) {
	e := engine()
	dir := t.TempDir()
	if _, _, err := Create(context.Background(), e, NewOptions{Dir: dir, ISO: "/x.iso", Name: "X", ID: "Bad ID"}, nil); Code(err) != exitcode.ValidationFailed {
		t.Fatalf("bad id: %v", err)
	}
	e.Fail, e.FailMessage = "05-verify.sh", "u.iso is not listed in SHA256SUMS"
	if _, _, err := Create(context.Background(), e, NewOptions{Dir: dir, ISO: "/x.iso", Name: "X", ID: "x"}, nil); Code(err) != exitcode.SourceIntegrity {
		t.Fatalf("bad source: %v", err)
	}
}

func TestGateConfirmBuildVerify(t *testing.T) {
	e := engine()
	dir := newProject(t, e)
	g, _, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := time.Parse(project.SnapshotFormat, g.Project.Packages.Snapshot); err != nil {
		t.Fatalf("no default apt snapshot: %q", g.Project.Packages.Snapshot)
	}
	if !strings.Contains(g.Recipe, "snapshot: "+g.Project.Packages.Snapshot) {
		t.Fatal("snapshot not shown at the gate")
	}
	if g2, _, _ := Open(dir); g2.Token != g.Token {
		t.Fatal("the default snapshot changed between two opens")
	}
	if g.Written || g.Token == "" || !strings.Contains(g.Recipe, "isobuilder/recipe/v1") || len(g.Overlay) == 0 || len(g.Steps) == 0 || len(g.Pins) == 0 {
		t.Fatalf("gate %+v", g)
	}
	// Build before confirming is refused (rule 3).
	if _, err := Build(context.Background(), e, dir, BuildOptions{Bundles: noBundles}); Code(err) != exitcode.NotConfirmed {
		t.Fatalf("unconfirmed build: %v", err)
	}
	if _, err := Confirm(dir, g.Token, false); Code(err) != exitcode.NotConfirmed {
		t.Fatalf("no tick: %v", err)
	}
	if _, err := Confirm(dir, strings.Repeat("0", 64), true); Code(err) != exitcode.NotConfirmed {
		t.Fatalf("stale token: %v", err)
	}
	path, err := Confirm(dir, g.Token, true)
	if err != nil || !strings.HasSuffix(path, filepath.Join("studio-desk", "build-recipe.yml")) {
		t.Fatalf("confirm %q %v", path, err)
	}
	if g2, _, _ := Open(dir); !g2.Written {
		t.Fatal("gate does not see the written recipe")
	}
	var events []build.Event
	rep, err := Build(context.Background(), e, dir, BuildOptions{Bundles: noBundles, OnEvent: func(ev build.Event) { events = append(events, ev) }})
	// No boot test: the boot checks are reported as not run, never as passed.
	if Code(err) != exitcode.VerifyIncomplete || rep.Count("passed") != 2 {
		t.Fatalf("build: %v %+v", err, rep)
	}
	if len(events) == 0 || !contains(e.Scripts(), "90-iso.sh") {
		t.Fatalf("scripts %v", e.Scripts())
	}
	if _, err := os.Stat(filepath.Join(dir, "studio-desk", "verify.json")); err != nil {
		t.Fatal("verify.json not written")
	}
	// The files beside the ISO, and the history entry (D-050).
	l, err := history.List(dir)
	if err != nil || len(l) != 1 || l[0].Kind != history.Built || l[0].Snapshot != g.Project.Packages.Snapshot || l[0].Result != ReportSummary(rep) {
		t.Fatalf("history: %+v %v", l, err)
	}
	if b, err := os.ReadFile(l[0].ISO + ".software.csv"); err != nil || !strings.Contains(string(b), "ardour") {
		t.Fatalf("software list: %q %v", b, err)
	}
	var made BuildRecord
	if b, err := os.ReadFile(l[0].ISO + ".build.json"); err != nil || json.Unmarshal(b, &made) != nil || made.RecipeSHA256 != g.Token || len(made.Pins) == 0 {
		t.Fatalf("build record: %+v %v", made, err)
	}
	// Changing the project after confirming invalidates the recipe.
	p, _ := project.Load(dir)
	p.Version = p.Version + ".7"
	project.Save(dir, p, p.Updated)
	if _, err := Build(context.Background(), e, dir, BuildOptions{Bundles: noBundles}); Code(err) != exitcode.NotConfirmed {
		t.Fatalf("changed project: %v", err)
	}
	// Restoring brings back exactly the recipe that was confirmed.
	if _, err := Restore(dir, l[0].ID); err != nil {
		t.Fatal(err)
	}
	if g2, _, _ := Open(dir); !g2.Written {
		t.Fatal("the restored settings give another recipe")
	}
}

func TestAddWindows(t *testing.T) {
	msi := filepath.Join(t.TempDir(), "My_Synth-Setup.msi")
	os.WriteFile(msi, append([]byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"), make([]byte, 600)...), 0o644)
	p := project.New("X", "x", "24.04", time.Unix(0, 0))
	if err := AddWindows(&p, []string{msi}, false); err != nil || len(p.Windows.Installers) != 1 {
		t.Fatalf("%+v %v", p.Windows, err)
	}
	p.Windows.Installers[0].FirstStart = true
	if err := AddWindows(&p, []string{msi}, false); err != nil || len(p.Windows.Installers) != 1 || !p.Windows.Installers[0].FirstStart {
		t.Fatalf("adding a file again must renew it and keep its choices: %+v %v", p.Windows, err)
	}
	if err := AddWindows(&p, []string{msi}, true); err == nil {
		t.Fatal("an .msi was taken as a program")
	}
}

func TestBuildFailureCodes(t *testing.T) {
	e := engine()
	dir := newProject(t, e)
	g, _, _ := Open(dir)
	if _, err := Confirm(dir, g.Token, true); err != nil {
		t.Fatal(err)
	}
	e.Fail, e.FailMessage = "80-squash.sh", "No space left on device"
	_, err := Build(context.Background(), e, dir, BuildOptions{Bundles: noBundles})
	if Code(err) != exitcode.BuildFailed || !strings.Contains(err.Error(), "ENV-DISK") {
		t.Fatalf("got %v", err)
	}
	s := e.Scripts()
	if s[len(s)-1] != "59-chroot-down.sh" && !contains(s, "59-chroot-down.sh") {
		t.Fatalf("chroot-down missing: %v", s)
	}
	// Cancel mid-build.
	e.Fail = ""
	ctx, cancel := context.WithCancel(context.Background())
	e.Hook = func(script string) {
		if script == "40-audio.sh" {
			cancel()
		}
	}
	_, err = Build(ctx, e, dir, BuildOptions{Bundles: noBundles, Resume: false})
	if Code(err) != exitcode.Cancelled || !errors.Is(err, build.ErrCancelled) {
		t.Fatalf("cancel: %v", err)
	}
}

func TestSimulate(t *testing.T) {
	e := engine()
	dir := newProject(t, e)
	e.Reports["apt-sim.txt"] = "Inst pipewire-jack (1.0.5 Ubuntu:24.04/noble [amd64])\n"
	e.Reports["apt-sim.exit"] = "0"
	fs, err := Simulate(context.Background(), e, dir, nil)
	if err != nil || len(fs) != 1 || fs[0].ID != "CMP-APT-OK" {
		t.Fatalf("%v %+v", err, fs)
	}
	if !contains(e.Scripts(), "sim-apt.sh") {
		t.Fatal("sim-apt.sh not run")
	}
	e.Reports["apt-sim.txt"] = "The following packages have unmet dependencies:\n qjackctl : Depends: libfoo (>= 2) but it is not installable\nE: Unable to correct problems, you have held broken packages.\n"
	e.Reports["apt-sim.exit"] = "100"
	fs, _ = Simulate(context.Background(), e, dir, nil)
	if len(fs) == 0 || fs[0].ID != "CMP-APT-UNMET" {
		t.Fatalf("%+v", fs)
	}
}

func TestDefaultLabel(t *testing.T) {
	if l := DefaultLabel("Ünïcode Studio Desk For Everyone Forever", "24.04"); len(l) > 32 || strings.HasSuffix(l, " ") {
		t.Fatalf("%q", l)
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// TestReportCodePolicy (U5, D-035): exit 0 when only hardware-only and manual checks did not run
// in a VM; 22 when a required check did not run or was not ready; 21 on any failure.
func TestReportCodePolicy(t *testing.T) {
	var rep verify.Report
	rep.Add(verify.Check{ID: "bios:boot", Status: verify.Passed})
	rep.Add(verify.Check{ID: "bios:governor", Status: verify.NotRun})
	rep.Add(verify.Check{ID: "bios:latency", Status: verify.NotRun})
	rep.Add(verify.Check{ID: "install", Status: verify.NotRun})
	if c := ReportCode(rep); c != exitcode.OK {
		t.Fatalf("hardware-only and manual not-run checks: exit %d, want 0", c)
	}
	if s := ReportSummary(rep); !strings.Contains(s, "3 not run (hardware-only or manual)") {
		t.Fatalf("the summary must still name the not-run checks: %s", s)
	}
	ready := rep
	ready.Checks = append([]verify.Check(nil), rep.Checks...)
	ready.Add(verify.Check{ID: "uefi:ready", Status: verify.NotReady})
	if c := ReportCode(ready); c != exitcode.VerifyIncomplete {
		t.Fatalf("not ready: exit %d, want 22", c)
	}
	rep.Add(verify.Check{ID: "uefi:boot", Status: verify.NotRun})
	if c := ReportCode(rep); c != exitcode.VerifyIncomplete {
		t.Fatalf("required not run: exit %d, want 22", c)
	}
	rep.Add(verify.Check{ID: "uefi:gtk-theme", Status: verify.Failed})
	if c := ReportCode(rep); c != exitcode.VerifyFailed {
		t.Fatalf("failed: exit %d, want %d", c, exitcode.VerifyFailed)
	}
}
