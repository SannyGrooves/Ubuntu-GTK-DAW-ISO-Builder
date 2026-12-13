package hostselect

import (
	"context"
	"errors"
	"io"
	"testing"

	"isobuilder/internal/host/wsl2"
)

func listing(out string, code int) wsl2.ExecFunc {
	return func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
		io.WriteString(stdout, out)
		return code, nil
	}
}

func TestLinuxPicksNative(t *testing.T) {
	a, err := Select(context.Background(), Options{GOOS: "linux"})
	if err != nil || a.Name() != "linux-native" {
		t.Fatalf("got %v %v", a, err)
	}
}

func TestOtherHostsRefused(t *testing.T) {
	if _, err := Select(context.Background(), Options{GOOS: "freebsd"}); err == nil {
		t.Fatal("expected refusal")
	}
}

func TestWindowsPicksDefaultWSL2Distro(t *testing.T) {
	out := "  NAME STATE VERSION\n* Ubuntu-26.04 Stopped 2\n  docker-desktop Running 2\n"
	a, err := Select(context.Background(), Options{GOOS: "windows", WSLExec: listing(out, 0)})
	if err != nil {
		t.Fatal(err)
	}
	if w := a.(*wsl2.Adapter); w.Distro != "Ubuntu-26.04" {
		t.Fatalf("distro = %q", w.Distro)
	}
}

func TestWindowsSkipsDockerDefault(t *testing.T) {
	out := "  NAME STATE VERSION\n* docker-desktop Running 2\n  Debian Stopped 2\n"
	a, err := Select(context.Background(), Options{GOOS: "windows", WSLExec: listing(out, 0)})
	if err != nil || a.(*wsl2.Adapter).Distro != "Debian" {
		t.Fatalf("got %v %v", a, err)
	}
}

func TestWindowsGuidance(t *testing.T) {
	var g *GuidanceError
	_, err := Select(context.Background(), Options{GOOS: "windows", WSLExec: listing("", 1)})
	if !errors.As(err, &g) {
		t.Fatalf("want guidance, got %v", err)
	}
	_, err = Select(context.Background(), Options{GOOS: "windows", Distro: "Old", WSLExec: listing("  NAME STATE VERSION\n  Old Stopped 1\n", 0)})
	if !errors.As(err, &g) {
		t.Fatalf("want WSL1 guidance, got %v", err)
	}
	_, err = Select(context.Background(), Options{GOOS: "windows", Distro: "Missing", WSLExec: listing("  NAME STATE VERSION\n* Ubuntu Stopped 2\n", 0)})
	if !errors.As(err, &g) {
		t.Fatalf("want not-found guidance, got %v", err)
	}
}
