package system

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	for _, o := range []Options{{}, Defaults(), {Language: "de_DE.UTF-8", Keyboard: "de", Timezone: "Europe/Berlin", HomeURL: "https://example.org/x"},
		{Keyboard: "us:altgr-intl", Timezone: "America/Argentina/Buenos_Aires", Logo: `C:\Pictures\Logo.SVG`}, {Timezone: "UTC"}} {
		if err := o.Validate(); err != nil {
			t.Errorf("%+v: %v", o, err)
		}
	}
	for _, o := range []Options{{Language: "de"}, {Keyboard: "de latin1"}, {Keyboard: "us:"}, {Timezone: "../etc/passwd"}, {Timezone: "Berlin"},
		{HomeURL: "javascript:x"}, {HomeURL: "https://x\nID=y"}, {Logo: "/a/b.jpg"}} {
		if o.Validate() == nil {
			t.Errorf("%+v accepted", o)
		}
	}
}

func TestFilesAndParams(t *testing.T) {
	if len((Options{}).Files("studio", "Studio", "2026.12.13")) != 0 || len((Options{}).LiveParams()) != 0 || len((Options{}).KernelParams()) != 0 {
		t.Fatal("the zero value changes something")
	}
	o := Options{Language: "de_AT.UTF-8", Keyboard: "de:nodeadkeys"}
	if got := strings.Join(o.LiveParams(), " "); got != "locale=de_AT.UTF-8 keyboard-configuration/layoutcode=de keyboard-configuration/variantcode=nodeadkeys" {
		t.Fatal(got)
	}
	if got := strings.Join(o.Packages(), " "); got != "language-pack-de language-pack-gnome-de" {
		t.Fatal(got)
	}
	for _, l := range Languages {
		if err := (Options{Language: l.Code}).Validate(); err != nil || l.Pack == "" || l.Name == "" {
			t.Errorf("%+v: %v", l, err)
		}
	}
}

// The branding script changes the chosen lines only, can run twice, and copes with special signs.
func TestBrandingScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("not run: a shell script for the Linux image")
	}
	dir := t.TempDir()
	o := Options{Branding: true, HomeURL: "https://example.org/", Logo: "x.png"}
	var data, script string
	for _, f := range o.Files("studio", "Synth $HOME \"`x`\" \\ Ü", "2026.12.13") {
		switch {
		case strings.HasSuffix(f.Path, "/os-release"):
			data = f.Content
		case strings.HasSuffix(f.Path, "/branding"):
			script = f.Content
		}
	}
	file, d := filepath.Join(dir, "os-release"), filepath.Join(dir, "data")
	os.WriteFile(file, []byte("PRETTY_NAME=\"Ubuntu 24.04.5 LTS\"\nNAME=\"Ubuntu\"\nVERSION_ID=\"24.04\"\nID=ubuntu\nHOME_URL=\"https://www.ubuntu.com/\"\nLOGO=ubuntu-logo\n"), 0o644)
	os.WriteFile(d, []byte(data), 0o644)
	script = strings.NewReplacer("/usr/lib/os-release", file, "/usr/share/studio/os-release", d).Replace(script)
	for range 2 {
		if out, err := exec.Command("sh", "-c", script).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	out, err := exec.Command("sh", "-c", ". "+file+`; printf '%s|%s|%s|%s|%s|%s' "$PRETTY_NAME" "$NAME" "$VERSION_ID" "$ID" "$HOME_URL" "$LOGO"`).Output()
	if err != nil || string(out) != "Synth $HOME \"`x`\" \\ Ü 2026.12.13|Ubuntu|24.04|ubuntu|https://example.org/|studio-logo" {
		t.Fatalf("%v: %s", err, out)
	}
	left, _ := filepath.Glob(file + ".*")
	if len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}
