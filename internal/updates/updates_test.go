package updates

import (
	"strings"
	"testing"
)

func TestDefaultsTurnAutomaticUpdatesOff(t *testing.T) {
	if !Defaults().AutoUpdatesOff {
		t.Fatal("automatic updates must be off by default")
	}
}

func TestFilesWhenOff(t *testing.T) {
	o := Defaults()
	fs := o.Files("dawos")
	if err := fs.Validate(); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"/etc/apt/apt.conf.d/99dawos-no-auto-updates":         `APT::Periodic::Unattended-Upgrade "0";`,
		"/etc/skel/.config/autostart/update-notifier.desktop": "Hidden=true",
		"/etc/systemd/system/dawos-snap-refresh-hold.service": "ExecStart=/usr/bin/snap refresh --hold",
	}
	if len(fs) != len(want) {
		t.Fatalf("got %d files, want %d", len(fs), len(want))
	}
	for _, f := range fs {
		w, ok := want[f.Path]
		if !ok {
			t.Fatalf("unexpected file %s", f.Path)
		}
		if !strings.Contains(f.Content, w) {
			t.Errorf("%s lacks %q", f.Path, w)
		}
	}
	for _, k := range []string{"Update-Package-Lists", "Download-Upgradeable-Packages", "AutocleanInterval"} {
		if !strings.Contains(fs[0].Content, "APT::Periodic::"+k+` "0";`) {
			t.Errorf("apt file lacks %s", k)
		}
	}
	if u := o.Units("dawos"); len(u) != 1 || u[0] != "dawos-snap-refresh-hold.service" {
		t.Fatalf("units %v", u)
	}
}

func TestNothingWhenOn(t *testing.T) {
	o := Options{AutoUpdatesOff: false}
	if len(o.Files("dawos")) != 0 || len(o.Units("dawos")) != 0 {
		t.Fatal("automatic updates on must leave Ubuntu's defaults alone")
	}
}
