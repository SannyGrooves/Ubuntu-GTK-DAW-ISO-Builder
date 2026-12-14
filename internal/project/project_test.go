package project

import (
	"os"
	"path/filepath"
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
