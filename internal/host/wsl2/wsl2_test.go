package wsl2

import (
	"context"
	"io"
	"reflect"
	"testing"
	"unicode/utf16"

	"isobuilder/internal/host"
)

func TestToLinuxPath(t *testing.T) {
	a := New("Ubuntu-26.04")
	cases := map[string]string{
		`C:\Users\me\Projects\os`:                "/mnt/c/Users/me/Projects/os",
		`d:/data/out`:                            "/mnt/d/data/out",
		`C:`:                                     "/mnt/c",
		`\\wsl.localhost\Ubuntu-26.04\home\me\x`: "/home/me/x",
		`\\wsl$\ubuntu-26.04\home\me`:            "/home/me",
		`C:\a\..\b`:                              "/mnt/c/b",
	}
	for in, want := range cases {
		got, err := a.ToLinuxPath(in)
		if err != nil || got != want {
			t.Errorf("ToLinuxPath(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{`relative\path`, `\\server\share\x`, `\\wsl.localhost\Other\home`} {
		if _, err := a.ToLinuxPath(bad); err == nil {
			t.Errorf("ToLinuxPath(%q) should fail", bad)
		}
	}
}

func TestToHostPath(t *testing.T) {
	a := New("Ubuntu")
	cases := map[string]string{
		"/mnt/c/Users/me/out.iso": `C:\Users\me\out.iso`,
		"/home/me/.cache/x":       `\\wsl.localhost\Ubuntu\home\me\.cache\x`,
		"/mnt/wsl/shared":         `\\wsl.localhost\Ubuntu\mnt\wsl\shared`,
	}
	for in, want := range cases {
		got, err := a.ToHostPath(in)
		if err != nil || got != want {
			t.Errorf("ToHostPath(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := a.ToHostPath("relative"); err == nil {
		t.Error("relative path should fail")
	}
}

func TestWorkDirRefusesWindowsDrive(t *testing.T) {
	a := New("U")
	a.Exec = func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
		io.WriteString(stdout, "/mnt/c/Users/me")
		return 0, nil
	}
	if _, err := a.WorkDir(context.Background()); err == nil {
		t.Fatal("work dir under /mnt/c must be refused")
	}
}

func TestCommandArgs(t *testing.T) {
	a := New("U")
	got := a.CommandArgs(host.Command{Args: []string{"podman", "info"}, Dir: "/w", Env: []string{"A=1"}})
	want := []string{"-d", "U", "--cd", "/w", "--exec", "env", "A=1", "podman", "info"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	got = a.CommandArgs(host.Command{Args: []string{"bash", "x.sh"}, Root: true})
	want = []string{"-d", "U", "-u", "root", "--exec", "bash", "x.sh"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("root: got %v want %v", got, want)
	}
}

func TestParseDistroListLocalizedHeader(t *testing.T) {
	out := "  NAAM              STATUS          VERSIE\r\n* Ubuntu-26.04      Stopped         2\r\n  docker-desktop    Running         2\r\n"
	got := ParseDistroList(out)
	want := []Distro{
		{Name: "Ubuntu-26.04", State: "Stopped", Version: 2, Default: true},
		{Name: "docker-desktop", State: "Running", Version: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestDecodeOutputUTF16(t *testing.T) {
	s := "  NAME STATE VERSION\n* Ubuntu Running 2\n"
	u := utf16.Encode([]rune(s))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	if got := DecodeOutput(b); got != s {
		t.Fatalf("got %q", got)
	}
	if got := DecodeOutput([]byte(s)); got != s {
		t.Fatalf("utf8 passthrough broken: %q", got)
	}
}
