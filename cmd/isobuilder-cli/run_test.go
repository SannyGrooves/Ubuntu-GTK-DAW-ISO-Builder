package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"isobuilder/internal/exitcode"
	"isobuilder/internal/host"
	"isobuilder/internal/host/hosttest"
	"isobuilder/internal/hostselect"
	"isobuilder/internal/preflight"
	"isobuilder/internal/project"
)

func testEnv(a host.Adapter, err error) (*env, *bytes.Buffer, *bytes.Buffer) {
	var out, errb bytes.Buffer
	return &env{stdout: &out, stderr: &errb, selectHost: func(context.Context, string) (host.Adapter, error) { return a, err }}, &out, &errb
}

func TestUsageAndUnknown(t *testing.T) {
	e, _, errb := testEnv(nil, nil)
	if c := runWith(context.Background(), e, nil); c != exitcode.Usage {
		t.Fatalf("no args: %d", c)
	}
	if c := runWith(context.Background(), e, []string{"nope"}); c != exitcode.Usage || !strings.Contains(errb.String(), "unknown command") {
		t.Fatalf("unknown: %d", c)
	}
	if c := runWith(context.Background(), e, []string{"--help"}); c != exitcode.OK {
		t.Fatalf("help: %d", c)
	}
}

func TestPreflightJSONAndExitCode(t *testing.T) {
	f := hosttest.New() // nothing installed: the ISO tools fail
	e, out, _ := testEnv(f, nil)
	c := runWith(context.Background(), e, []string{"preflight", "--json"})
	if c != exitcode.PreflightFailed {
		t.Fatalf("exit = %d", c)
	}
	var rep preflight.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("bad json: %v\n%s", err, out.String())
	}
	if !rep.Failed() || len(rep.Results) < 8 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestPreflightGuidance(t *testing.T) {
	e, _, errb := testEnv(nil, &hostselect.GuidanceError{Problem: "no WSL", Steps: []string{"install it"}})
	if c := runWith(context.Background(), e, []string{"preflight"}); c != exitcode.PreflightFailed {
		t.Fatalf("exit = %d", c)
	}
	if !strings.Contains(errb.String(), "install it") {
		t.Fatalf("guidance missing: %s", errb.String())
	}
}

func TestExitCodesListed(t *testing.T) {
	e, out, _ := testEnv(nil, nil)
	runWith(context.Background(), e, []string{"exit-codes"})
	for _, c := range exitcode.All() {
		if !strings.Contains(out.String(), exitcode.Describe(c)) {
			t.Errorf("missing %d", c)
		}
	}
}

func TestHistoryShareWindows(t *testing.T) {
	dir := t.TempDir()
	if err := project.Save(dir, project.New("Studio", "studio", "24.04", time.Unix(0, 0)), time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	e, out, errb := testEnv(nil, nil)
	zip := filepath.Join(dir, "settings.zip")
	msi := filepath.Join(dir, "Synth.msi")
	if err := os.WriteFile(msi, append([]byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"), make([]byte, 600)...), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"history", "--project", dir}, exitcode.OK, "Nothing was built yet"},
		{[]string{"windows", "--project", dir, "--first-start", msi}, exitcode.OK, "1 installers and 0 programs"},
		{[]string{"windows", "--project", dir, zip}, exitcode.ValidationFailed, ""},
		{[]string{"share", "export", "--project", dir, zip}, exitcode.OK, "Not in it, because they are mostly not yours to pass on: Synth"},
		{[]string{"share", "import", "--project", dir, zip}, exitcode.OK, "The old settings are in the history"},
		{[]string{"history", "--project", dir}, exitcode.OK, "before import"},
		{[]string{"history", "--project", dir, "--restore", "../x"}, exitcode.ValidationFailed, ""},
		{[]string{"share", "steal", "--project", dir, zip}, exitcode.Usage, ""},
	} {
		out.Reset()
		if got := runWith(context.Background(), e, c.args); got != c.code || !strings.Contains(out.String(), c.want) {
			t.Errorf("%v: exit %d, want %d; %q %q", c.args, got, c.code, out.String(), errb.String())
		}
	}
	p, err := project.Load(dir)
	if err != nil || len(p.Windows.Installers) != 1 || !p.Windows.Installers[0].FirstStart {
		t.Errorf("the installer is gone after the import: %+v %v", p.Windows, err)
	}
}
