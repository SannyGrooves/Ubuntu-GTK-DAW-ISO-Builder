package preflight

import (
	"context"
	"strings"
	"testing"

	"isobuilder/internal/host"
	"isobuilder/internal/host/hosttest"
)

func find(t *testing.T, rep Report, id string) Result {
	t.Helper()
	for _, r := range rep.Results {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no result %s in %+v", id, rep.Results)
	return Result{}
}

// The theme step runs WhiteSur's installer on the host; without sassc it fails late. The
// preflight must say so up front (decisions: PF-THEME-TOOLS).
func TestMissingThemeToolsFail(t *testing.T) {
	f := healthy()
	f.On("sh -c command -v sassc", hosttest.Response{Code: 1})
	f.On("sh -c command -v xmllint", hosttest.Response{Code: 1})
	rep := Run(context.Background(), f, Defaults())
	r := find(t, rep, "PF-THEME-TOOLS")
	if r.Status != Fail || !strings.Contains(r.Detail, "sassc") || !strings.Contains(r.Detail, "xmllint") {
		t.Fatalf("PF-THEME-TOOLS = %+v", r)
	}
	if !strings.Contains(r.Fix, "sassc") {
		t.Errorf("fix does not name the package: %q", r.Fix)
	}
	if !rep.Failed() {
		t.Error("report should be failed")
	}
}

func TestMissingPyYAMLFails(t *testing.T) {
	f := healthy()
	f.On("python3 -c import yaml", hosttest.Response{Code: 1, Stderr: "ModuleNotFoundError"})
	r := find(t, Run(context.Background(), f, Defaults()), "PF-ENGINE-TOOLS")
	if r.Status != Fail || !strings.Contains(r.Detail, "python3-yaml") {
		t.Fatalf("PF-ENGINE-TOOLS = %+v", r)
	}
}

func TestMissingFlockAndPyYAMLAreBothListed(t *testing.T) {
	f := healthy()
	f.On("sh -c command -v flock", hosttest.Response{Code: 1})
	f.On("python3 -c import yaml", hosttest.Response{Code: 1})
	r := find(t, Run(context.Background(), f, Defaults()), "PF-ENGINE-TOOLS")
	if r.Status != Fail || !strings.Contains(r.Detail, "flock") || !strings.Contains(r.Detail, "python3-yaml") {
		t.Fatalf("PF-ENGINE-TOOLS = %+v", r)
	}
}

func TestMissingPython3SkipsTheYAMLProbe(t *testing.T) {
	f := healthy()
	f.On("sh -c command -v python3", hosttest.Response{Code: 1})
	f.On("python3 -c import yaml", hosttest.Response{Code: 99}) // must not be asked
	r := find(t, Run(context.Background(), f, Defaults()), "PF-ENGINE-TOOLS")
	if r.Status != Fail || strings.Contains(r.Detail, "yaml") {
		t.Fatalf("PF-ENGINE-TOOLS = %+v", r)
	}
}

// A GUI cannot answer a sudo prompt. When root does not work, say so and say what to do.
func TestRootFailureIsReportedWithAFix(t *testing.T) {
	f := healthy()
	f.On("id -u", hosttest.Response{Code: 1, Stderr: "sudo: a terminal is required to read the password"})
	rep := Run(context.Background(), f, Defaults())
	r := find(t, rep, "PF-ROOT")
	if r.Status != Fail || !strings.Contains(r.Detail, "terminal is required") || r.Fix == "" {
		t.Fatalf("PF-ROOT = %+v", r)
	}
	if !rep.Failed() {
		t.Error("report should be failed")
	}
}

func TestRootThatIsNotRootFails(t *testing.T) {
	f := healthy()
	f.On("id -u", hosttest.Response{Stdout: "1000\n"})
	if r := find(t, Run(context.Background(), f, Defaults()), "PF-ROOT"); r.Status != Fail {
		t.Fatalf("PF-ROOT = %+v", r)
	}
}

// PF-ROOT asks for root: the fake records whether the command was run as root.
func TestRootCheckRunsAsRoot(t *testing.T) {
	f := healthy()
	Run(context.Background(), f, Defaults())
	for _, c := range f.Calls {
		if strings.Join(c.Args, " ") == "id -u" {
			if !c.Root {
				t.Fatal("id -u was not run with Root: true")
			}
			return
		}
	}
	t.Fatal("PF-ROOT never ran id -u")
}

// A work directory on a Windows drive (9P) loses symlinks, devices and ownership.
func TestWorkDirOnWindowsDriveFails(t *testing.T) {
	for _, fs := range []string{"v9fs", "9p", "drvfs", "ntfs", "fuseblk"} {
		f := healthy()
		f.On("stat -f -c %T /home/test/.cache/isobuilder/work", hosttest.Response{Stdout: fs + "\n"})
		r := find(t, Run(context.Background(), f, Defaults()), "PF-WORKDIR")
		if r.Status != Fail || !strings.Contains(r.Detail, fs) || r.Fix == "" {
			t.Errorf("%s: PF-WORKDIR = %+v", fs, r)
		}
	}
}

func TestWorkDirFileSystemUnknownStillPasses(t *testing.T) {
	f := healthy()
	f.On("stat -f -c %T /home/test/.cache/isobuilder/work", hosttest.Response{Code: 1})
	r := find(t, Run(context.Background(), f, Defaults()), "PF-WORKDIR")
	if r.Status != Pass || !strings.Contains(r.Detail, "not checked") {
		t.Fatalf("PF-WORKDIR = %+v", r)
	}
}

// wslFake is a fake adapter that also describes a WSL2 environment.
type wslFake struct {
	*hosttest.Fake
	env    host.EnvInfo
	method string
}

func (w wslFake) Environment(context.Context) host.EnvInfo { return w.env }
func (w wslFake) RootMethod(context.Context) (string, string) {
	return w.method, "wsl.exe -d Ubuntu-26.04 -u root (no password needed)"
}

func healthyWSL() wslFake {
	return wslFake{Fake: healthy(), method: "wsl-interop", env: host.EnvInfo{
		Kind: "wsl2", Distro: "Ubuntu-26.04", Automount: "/mnt", Interop: true, GUI: true, Systemd: true,
		WindowsHome: "/mnt/c/Users/test"}}
}

func TestWSLChecksPassOnAHealthyDistro(t *testing.T) {
	w := healthyWSL()
	w.On("cat /mnt/c/Users/test/.wslconfig", hosttest.Response{Stdout: "[wsl2]\nmemory=12GB\nprocessors=8\n"})
	rep := Run(context.Background(), w, Defaults())
	for _, id := range []string{"PF-WSL", "PF-WSLG", "PF-WSL-INTEROP", "PF-WSLCONFIG"} {
		if r := find(t, rep, id); r.Status != Pass {
			t.Errorf("%s = %+v, want pass", id, r)
		}
	}
	if r := find(t, rep, "PF-WSLCONFIG"); !strings.Contains(r.Detail, "memory=12GB") {
		t.Errorf("PF-WSLCONFIG detail %q", r.Detail)
	}
	if r := find(t, rep, "PF-ROOT"); r.Status != Pass || !strings.Contains(r.Detail, "wsl.exe") {
		t.Errorf("PF-ROOT = %+v", r)
	}
	if rep.Failed() {
		t.Fatalf("unexpected failure: %+v", rep.Results)
	}
}

func TestWSL1Fails(t *testing.T) {
	w := healthyWSL()
	w.env.Kind = "wsl1"
	r := find(t, Run(context.Background(), w, Defaults()), "PF-WSL")
	if r.Status != Fail || !strings.Contains(r.Fix, "--set-version Ubuntu-26.04 2") {
		t.Fatalf("PF-WSL = %+v", r)
	}
}

func TestNoDisplayAndNoInteropWarn(t *testing.T) {
	w := healthyWSL()
	w.env.GUI, w.env.Interop, w.env.WindowsHome = false, false, ""
	rep := Run(context.Background(), w, Defaults())
	for id, want := range map[string]Status{"PF-WSLG": Warn, "PF-WSL-INTEROP": Warn, "PF-WSLCONFIG": Skipped} {
		if got := find(t, rep, id).Status; got != want {
			t.Errorf("%s = %s, want %s", id, got, want)
		}
	}
	if rep.Failed() {
		t.Error("warnings must not fail the report")
	}
}

func TestWSLConfigProblemsWarn(t *testing.T) {
	w := healthyWSL()
	w.On("cat /mnt/c/Users/test/.wslconfig", hosttest.Response{Stdout: "[wsl2]\nmemory=4GB\nnestedVirtualization=false\n"})
	r := find(t, Run(context.Background(), w, Defaults()), "PF-WSLCONFIG")
	if r.Status != Warn || !strings.Contains(r.Detail, "memory=4GB") || !strings.Contains(r.Detail, "nestedVirtualization=false") {
		t.Fatalf("PF-WSLCONFIG = %+v", r)
	}
}

func TestMissingWSLConfigIsNotAProblem(t *testing.T) {
	w := healthyWSL() // no response registered for cat .wslconfig: exit 127
	if r := find(t, Run(context.Background(), w, Defaults()), "PF-WSLCONFIG"); r.Status != Pass {
		t.Fatalf("PF-WSLCONFIG = %+v", r)
	}
}

// A plain Linux machine (Kind "") gets no WSL rows at all.
func TestPlainLinuxHasNoWSLRows(t *testing.T) {
	w := healthyWSL()
	w.env = host.EnvInfo{}
	for _, r := range Run(context.Background(), w, Defaults()).Results {
		if strings.HasPrefix(r.ID, "PF-WSL") {
			t.Errorf("unexpected %s on plain Linux", r.ID)
		}
	}
}

func TestParseWSLConfig(t *testing.T) {
	kv := parseWSLConfig(byteOrderMark + "# comment\n[wsl2]\nMemory = 16GB\nprocessors=8\n[experimental]\nautoMemoryReclaim=gradual\n[WSL2]\nSwap=0\n")
	want := map[string]string{"memory": "16GB", "processors": "8", "swap": "0"}
	if len(kv) != len(want) {
		t.Fatalf("got %v", kv)
	}
	for k, v := range want {
		if kv[k] != v {
			t.Errorf("%s = %q, want %q", k, kv[k], v)
		}
	}
}

func TestParseSizeGiB(t *testing.T) {
	cases := map[string]float64{"8GB": 8, "8 gb": 8, "8G": 8, "16384MB": 16, "1TB": 1024, "8589934592": 8, "512M": 0.5}
	for in, want := range cases {
		got, ok := parseSizeGiB(in)
		if !ok || got < want-1e-9 || got > want+1e-9 {
			t.Errorf("parseSizeGiB(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	if _, ok := parseSizeGiB("lots"); ok {
		t.Error("parseSizeGiB(lots) parsed")
	}
}
