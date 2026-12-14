package legacy

import (
	"strings"
	"testing"
)

func TestDefaultsAndProtected(t *testing.T) {
	o := Defaults()
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	o.Compression = "brotli"
	if o.Validate() == nil {
		t.Fatal("unknown compression accepted")
	}
	if !Protected("casper") || Protected("thunderbird") {
		t.Fatal("protected list")
	}
}

func TestFilesZramAndAdaptive(t *testing.T) {
	o := Defaults()
	var zram, swap bool
	for _, f := range o.Files("studio", true) {
		if strings.HasSuffix(f.Path, "zram-generator.conf") {
			zram = strings.Contains(f.Content, "host-memory-limit = 4096") && strings.Contains(f.Content, "zstd")
		}
		if strings.Contains(f.Path, "zram-swappiness") {
			swap = true
		}
	}
	if !zram || !swap {
		t.Fatalf("zram=%v swappiness unit=%v", zram, swap)
	}
	s := AdaptiveScript("studio", 4096)
	for _, want := range []string{"renderD", "enable-animations", "4096"} {
		if !strings.Contains(s, want) {
			t.Fatalf("adaptive script lacks %q", want)
		}
	}
}
