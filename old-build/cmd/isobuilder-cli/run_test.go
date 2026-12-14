package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"isobuilder/internal/exitcode"
	"isobuilder/internal/host"
	"isobuilder/internal/host/hosttest"
	"isobuilder/internal/hostselect"
	"isobuilder/internal/preflight"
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
	f := hosttest.New() // nothing installed: engine, vib, tools fail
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
