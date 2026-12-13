package isoinfo

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSums(t *testing.T) {
	in := "# comment\n" +
		"f00dbabef00dbabef00dbabef00dbabef00dbabef00dbabef00dbabef00dbabe *ubuntu-24.04.5.1-desktop-amd64.iso\n" +
		"0000000000000000000000000000000000000000000000000000000000000001  other file.iso\n"
	m, err := ParseSums(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if m["ubuntu-24.04.5.1-desktop-amd64.iso"][:8] != "f00dbabe" || m["other file.iso"] == "" {
		t.Fatalf("got %v", m)
	}
	if _, err := ParseSums(strings.NewReader("nothex *x\n")); err == nil {
		t.Fatal("bad line accepted")
	}
}

func TestVerifyISO(t *testing.T) {
	d := t.TempDir()
	iso := filepath.Join(d, "a.iso")
	os.WriteFile(iso, []byte("hello"), 0o644)
	good := "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	os.WriteFile(filepath.Join(d, "SHA256SUMS"), []byte(good+" *a.iso\n"), 0o644)
	r, err := VerifyISO(iso, "", nil)
	if err != nil || !r.OK {
		t.Fatalf("good ISO: %v %+v", err, r)
	}
	// A partial download has another hash.
	os.WriteFile(iso, []byte("hell"), 0o644)
	if _, err := VerifyISO(iso, "", nil); !errors.Is(err, ErrMismatch) {
		t.Fatalf("partial ISO: %v", err)
	}
	os.WriteFile(filepath.Join(d, "SHA256SUMS"), []byte(good+" *b.iso\n"), 0o644)
	if _, err := VerifyISO(iso, "", nil); !errors.Is(err, ErrNotListed) {
		t.Fatalf("unlisted ISO: %v", err)
	}
}

func TestTierAndPreempt(t *testing.T) {
	a := Analysis{Release: "24.04", InstallSourcesForm: "list",
		KernelPreempt: map[string][]string{"config-7.0.0-31-generic": {"CONFIG_PREEMPT_DYNAMIC=y"}}}
	if a.Tier() != 1 || a.Supported() != nil || !a.HasPreemptDynamic() {
		t.Fatal("24.04 analysis")
	}
	if (Analysis{Release: "22.04"}).Supported() == nil {
		t.Fatal("22.04 accepted")
	}
	if (Analysis{Release: "26.04", InstallSourcesForm: "dict"}).Tier() != 2 {
		t.Fatal("26.04 tier")
	}
}
