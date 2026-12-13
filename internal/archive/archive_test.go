package archive

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/clearsign"
	"github.com/ulikunitz/xz"

	"isobuilder/internal/netretry"
)

func TestRealInReleaseVerifies(t *testing.T) {
	b, err := os.ReadFile("../../testdata/archive/noble-updates-InRelease")
	if err != nil {
		t.Fatal(err)
	}
	r, err := VerifyInRelease(b)
	if err != nil {
		t.Fatal(err)
	}
	if r.Suite != "noble-updates" || !strings.Contains(r.Signer, "2018") {
		t.Fatalf("%+v", r.Suite)
	}
	px, _ := os.ReadFile("../../testdata/archive/noble-updates-multiverse-amd64-Packages.xz")
	if err := r.CheckFile("multiverse/binary-amd64/Packages.xz", px); err != nil {
		t.Fatal(err)
	}
	px[100] ^= 1
	if err := r.CheckFile("multiverse/binary-amd64/Packages.xz", px); !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("tampered Packages.xz: %v", err)
	}
	tampered := bytes.Replace(b, []byte("Suite: noble-updates"), []byte("Suite: noble-hacked "), 1)
	if _, err := VerifyInRelease(tampered); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("tampered InRelease: %v", err)
	}
}

func TestParseExcerpt(t *testing.T) {
	f, _ := os.Open("../../testdata/archive/Packages-excerpt")
	defer f.Close()
	pk, err := ParsePackages(f, "noble", "universe")
	if err != nil || len(pk) < 3 {
		t.Fatalf("%v %d", err, len(pk))
	}
	m := Latest(pk)
	if p := m["rtirq-init"]; p.Version != "20150216-3" || p.InstalledSize == 0 || p.Description == "" {
		t.Fatalf("%+v", p)
	}
}

func TestDeb822(t *testing.T) {
	ps, err := ParseDeb822(strings.NewReader("Package: a\nDescription: short\n long\n .\n more\n\n# c\nPackage: b\n"))
	if err != nil || len(ps) != 2 || ps[0].Get("description") != "short\nlong\n\nmore" || ps[1].Get("Package") != "b" {
		t.Fatalf("%v %+v", err, ps)
	}
	if _, err := ParseDeb822(strings.NewReader(" orphan\n")); err == nil {
		t.Fatal("continuation without field accepted")
	}
}

func TestCompare(t *testing.T) {
	// From deb-version(7) and dpkg's own test cases.
	less := [][2]string{
		{"1.0~rc1", "1.0"}, {"1.0", "1.0+b1"}, {"1.0", "1:0.1"}, {"1.0-1", "1.0-2"}, {"1.2.3", "1.10"},
		{"9.21~noble-1", "9.22~noble-1"}, {"1.0a", "1.0b"}, {"1.0~~", "1.0~"}, {"1.0", "1.0a"}, {"2.80.0-6ubuntu1", "2.80.0-6ubuntu3.10"},
	}
	for _, p := range less {
		if Compare(p[0], p[1]) >= 0 || Compare(p[1], p[0]) <= 0 {
			t.Errorf("%s < %s", p[0], p[1])
		}
	}
	if Compare("1.0-1", "1.0-1") != 0 || Compare("0:1.0", "1.0") != 0 || Compare("1.01", "1.1") != 0 {
		t.Error("equal versions")
	}
}

// fakeArchive serves a suite signed with a throwaway key.
func fakeArchive(t *testing.T, tamper bool) (*httptest.Server, *int32) {
	ent, err := openpgp.NewEntity("test", "", "t@example", nil)
	if err != nil {
		t.Fatal(err)
	}
	keyring = func() (openpgp.EntityList, error) { return openpgp.EntityList{ent}, nil }
	t.Cleanup(func() { keyring = Keyring })
	files := map[string][]byte{}
	var sums strings.Builder
	for _, c := range Components {
		var raw bytes.Buffer
		w, _ := xz.NewWriter(&raw)
		fmt.Fprintf(w, "Package: pkg-%s\nVersion: 1.0-1\nArchitecture: amd64\nInstalled-Size: 10\nDescription: test %s\n\n", c, c)
		w.Close()
		p := c + "/binary-amd64/Packages.xz"
		files[p] = raw.Bytes()
		h := sha256.Sum256(raw.Bytes())
		fmt.Fprintf(&sums, " %s %d %s\n", hex.EncodeToString(h[:]), raw.Len(), p)
	}
	var signed bytes.Buffer
	ws, _ := clearsign.Encode(&signed, ent.PrivateKey, nil)
	fmt.Fprintf(ws, "Suite: SUITE\nDate: Sat, 13 Dec 2026 00:00:00 UTC\nSHA256:\n%s", sums.String())
	ws.Close()
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/dists/"), "/", 2)
		if len(parts) != 2 {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		if parts[1] == "InRelease" {
			w.Write(signed.Bytes())
			return
		}
		b := files[parts[1]]
		if tamper {
			b = append([]byte{0}, b...)
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func store(t *testing.T, url string) *Store {
	return &Store{Dir: t.TempDir(), Mirror: url, Security: url, Retry: netretry.Policy{Attempts: 2, Sleep: func(context.Context, time.Duration) error { return nil }}}
}

func TestRefreshVerifiedAndCached(t *testing.T) {
	srv, _ := fakeArchive(t, false)
	s := store(t, srv.URL)
	res, err := s.Refresh(context.Background(), "noble", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Packages) != 12 || res.Stale {
		t.Fatalf("%d packages, stale %v", len(res.Packages), res.Stale)
	}
	// Second refresh: conditional GET (304) reuses the verified cache.
	if res, err = s.Refresh(context.Background(), "noble", "amd64"); err != nil || len(res.Packages) != 12 {
		t.Fatal(err)
	}
	// Offline: the cache is used and marked stale.
	srv.Close()
	res, err = s.Refresh(context.Background(), "noble", "amd64")
	if err != nil || !res.Stale || len(res.Packages) != 12 {
		t.Fatalf("offline: %v stale=%v", err, res.Stale)
	}
}

func TestRefreshRejectsTamperedIndex(t *testing.T) {
	srv, _ := fakeArchive(t, true)
	if _, err := store(t, srv.URL).Refresh(context.Background(), "noble", "amd64"); !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("got %v", err)
	}
}

func TestRefreshRejectsForeignSignature(t *testing.T) {
	srv, _ := fakeArchive(t, false)
	keyring = Keyring // the real pinned keyring does not know the test key
	if _, err := store(t, srv.URL).Refresh(context.Background(), "noble", "amd64"); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("got %v", err)
	}
}
