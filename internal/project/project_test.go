package project

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSaveLoadKeepsBackup(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	p := New("Studio", "studio", "24.04", now)
	if p.Version != "2026.12.13" || p.Wine.Version != "9.21" || p.Audio.MitigationsOff {
		t.Fatalf("defaults %+v", p)
	}
	if err := Save(dir, p, now); err != nil {
		t.Fatal(err)
	}
	p.Name = "Studio 2"
	if err := Save(dir, p, now); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil || got.Name != "Studio 2" {
		t.Fatalf("%+v %v", got, err)
	}
	bak, err := os.ReadFile(filepath.Join(dir, FileName+".bak"))
	if err != nil || !strings.Contains(string(bak), `"name": "Studio"`) {
		t.Fatalf("backup: %v", err)
	}
}

// A project saved before Windows apps existed (D-032) loads with them on; a saved "off" stays off.
func TestLoadWindowsAppsDefault(t *testing.T) {
	for saved, want := range map[string]bool{`"enabled": true`: true, `"enabled": true, "windowsApps": false`: false} {
		dir := t.TempDir()
		body := `{"schema": ` + strconv.Itoa(Schema) + `, "name": "old", "wine": {` + saved + `}}`
		if err := os.WriteFile(filepath.Join(dir, FileName), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		p, err := Load(dir)
		if err != nil || p.Wine.WindowsApps != want {
			t.Errorf("%s: windowsApps=%v err=%v, want %v", saved, p.Wine.WindowsApps, err, want)
		}
	}
}

// A project saved before the Win32 subsystem existed (D-043) keeps it off: its recipe was
// confirmed without it.
func TestLoadWin32SubsystemDefault(t *testing.T) {
	for saved, want := range map[string]bool{`"enabled": true`: false, `"enabled": true, "win32Subsystem": true`: true} {
		dir := t.TempDir()
		body := `{"schema": ` + strconv.Itoa(Schema) + `, "name": "old", "wine": {` + saved + `}}`
		if err := os.WriteFile(filepath.Join(dir, FileName), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		p, err := Load(dir)
		if err != nil || p.Wine.Win32Subsystem != want {
			t.Errorf("%s: win32Subsystem=%v err=%v, want %v", saved, p.Wine.Win32Subsystem, err, want)
		}
	}
}
