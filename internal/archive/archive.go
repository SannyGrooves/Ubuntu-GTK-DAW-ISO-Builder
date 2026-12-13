// Package archive fetches, verifies and parses the Ubuntu package indexes for the three locked
// suites (section 6, S9, S10, S42). InRelease is verified against Ubuntu's archive keyring,
// which is pinned in this repository with its fingerprints; every Packages.xz is checked against
// the SHA256 list inside the verified InRelease. Unverified data is never used.
package archive

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/clearsign"
	"github.com/ulikunitz/xz"

	"isobuilder/internal/netretry"
)

//go:embed keys/ubuntu-archive-keyring.gpg
var archiveKeyring []byte

// TrustedFingerprints are the keys in the pinned keyring that may sign archive indexes and ISO
// checksums (ubuntu-keyring 2023.11.28.1, read with gpg --show-keys 2026-12-13).
var TrustedFingerprints = map[string]string{
	"790BC7277767219C42C86F933B4FE6ACC0B21F32": "Ubuntu Archive Automatic Signing Key (2012)",
	"F6ECB3762474EDA9D21B7022871920D1991BC93C": "Ubuntu Archive Automatic Signing Key (2018)",
	"843938DF228D22F7B3742BC0D94AA3F0EFE21092": "Ubuntu CD Image Automatic Signing Key (2012)",
}

// keyring is replaced in tests by a throwaway key.
var keyring = Keyring

// Keyring returns the pinned keyring after checking every key's fingerprint.
func Keyring() (openpgp.EntityList, error) {
	kr, err := openpgp.ReadKeyRing(bytes.NewReader(archiveKeyring))
	if err != nil {
		return nil, err
	}
	for _, e := range kr {
		fp := strings.ToUpper(hex.EncodeToString(e.PrimaryKey.Fingerprint))
		if _, ok := TrustedFingerprints[fp]; !ok {
			return nil, fmt.Errorf("pinned keyring holds an unexpected key %s", fp)
		}
	}
	return kr, nil
}

// ErrBadSignature means InRelease is not signed by a pinned key.
var ErrBadSignature = errors.New("InRelease signature does not verify with Ubuntu's archive keyring")

// ErrHashMismatch means a file differs from the hash in the verified Release data.
var ErrHashMismatch = errors.New("file hash does not match the signed Release")

// Release is the parsed, verified InRelease.
type Release struct {
	Suite  string
	Date   time.Time
	SHA256 map[string]FileHash // path relative to dists/<suite>/
	Signer string
}

// FileHash is one SHA256 entry.
type FileHash struct {
	Hash string
	Size int64
}

// VerifyInRelease checks the clear-signed InRelease and parses it.
func VerifyInRelease(data []byte) (Release, error) {
	var r Release
	kr, err := keyring()
	if err != nil {
		return r, err
	}
	b, _ := clearsign.Decode(data)
	if b == nil {
		return r, ErrBadSignature
	}
	signer, err := openpgp.CheckDetachedSignature(kr, bytes.NewReader(b.Bytes), b.ArmoredSignature.Body, nil)
	if err != nil || signer == nil {
		return r, ErrBadSignature
	}
	r.Signer = TrustedFingerprints[strings.ToUpper(hex.EncodeToString(signer.PrimaryKey.Fingerprint))]
	if r.Signer == "" {
		r.Signer = strings.ToUpper(hex.EncodeToString(signer.PrimaryKey.Fingerprint))
	}
	paras, err := ParseDeb822(bytes.NewReader(b.Plaintext))
	if err != nil || len(paras) == 0 {
		return r, fmt.Errorf("InRelease: %v", err)
	}
	p := paras[0]
	r.Suite = p.Get("Suite")
	if d := p.Get("Date"); d != "" {
		r.Date, _ = time.Parse(time.RFC1123, d)
		if r.Date.IsZero() {
			r.Date, _ = time.Parse("Mon, 2 Jan 2006 15:04:05 MST", d)
		}
	}
	r.SHA256 = map[string]FileHash{}
	for _, line := range strings.Split(p.Get("SHA256"), "\n") {
		f := strings.Fields(line)
		if len(f) == 3 {
			n, _ := strconv.ParseInt(f[1], 10, 64)
			r.SHA256[f[2]] = FileHash{Hash: f[0], Size: n}
		}
	}
	if len(r.SHA256) == 0 {
		return r, errors.New("InRelease has no SHA256 list")
	}
	return r, nil
}

// CheckFile verifies data against the Release entry for path.
func (r Release) CheckFile(path string, data []byte) error {
	fh, ok := r.SHA256[path]
	if !ok {
		return fmt.Errorf("%s is not listed in the signed Release", path)
	}
	h := sha256.Sum256(data)
	if hex.EncodeToString(h[:]) != fh.Hash || int64(len(data)) != fh.Size {
		return fmt.Errorf("%s: %w", path, ErrHashMismatch)
	}
	return nil
}

// Package is one binary package stanza (the fields the app uses).
type Package struct {
	Name          string `json:"name"`
	Version       string `json:"version"`
	Arch          string `json:"arch"`
	Component     string `json:"component"`
	Suite         string `json:"suite"`
	Section       string `json:"section"`
	InstalledSize int64  `json:"installedSizeKB"`
	Size          int64  `json:"size"`
	Description   string `json:"description"`
	Homepage      string `json:"homepage"`
	Depends       string `json:"depends"`
	PreDepends    string `json:"preDepends"`
	Conflicts     string `json:"conflicts"`
	Breaks        string `json:"breaks"`
	Provides      string `json:"provides"`
	Source        string `json:"source"`
}

// ParsePackages reads a Packages file.
func ParsePackages(r io.Reader, suite, component string) ([]Package, error) {
	paras, err := ParseDeb822(r)
	if err != nil {
		return nil, err
	}
	out := make([]Package, 0, len(paras))
	for _, p := range paras {
		if p.Get("Package") == "" {
			continue
		}
		is, _ := strconv.ParseInt(p.Get("Installed-Size"), 10, 64)
		sz, _ := strconv.ParseInt(p.Get("Size"), 10, 64)
		desc := p.Get("Description")
		if i := strings.IndexByte(desc, '\n'); i >= 0 {
			desc = desc[:i]
		}
		out = append(out, Package{Name: p.Get("Package"), Version: p.Get("Version"), Arch: p.Get("Architecture"), Component: component,
			Suite: suite, Section: p.Get("Section"), InstalledSize: is, Size: sz, Description: desc, Homepage: p.Get("Homepage"),
			Depends: p.Get("Depends"), PreDepends: p.Get("Pre-Depends"), Conflicts: p.Get("Conflicts"), Breaks: p.Get("Breaks"),
			Provides: p.Get("Provides"), Source: p.Get("Source")})
	}
	return out, nil
}

// Paragraph is one deb822 stanza; continuation lines are joined with "\n".
type Paragraph struct {
	keys   []string
	values map[string]string
}

// Get returns a field (case-insensitive key).
func (p Paragraph) Get(k string) string { return p.values[strings.ToLower(k)] }

// Keys returns the field names in order.
func (p Paragraph) Keys() []string { return p.keys }

// ParseDeb822 parses RFC 822-style stanzas separated by blank lines (S9).
func ParseDeb822(r io.Reader) ([]Paragraph, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	var out []Paragraph
	cur := Paragraph{values: map[string]string{}}
	last := ""
	flush := func() {
		if len(cur.keys) > 0 {
			out = append(out, cur)
		}
		cur = Paragraph{values: map[string]string{}}
		last = ""
	}
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimRight(sc.Text(), "\r")
		switch {
		case strings.TrimSpace(line) == "":
			flush()
		case strings.HasPrefix(line, "#"):
		case line[0] == ' ' || line[0] == '\t':
			if last == "" {
				return nil, fmt.Errorf("line %d: continuation without a field", n)
			}
			v := strings.TrimSpace(line)
			if v == "." {
				v = ""
			}
			if cur.values[last] == "" {
				cur.values[last] = v
			} else {
				cur.values[last] += "\n" + v
			}
		default:
			i := strings.IndexByte(line, ':')
			if i <= 0 {
				return nil, fmt.Errorf("line %d: no field name", n)
			}
			k := strings.ToLower(line[:i])
			cur.keys = append(cur.keys, line[:i])
			cur.values[k] = strings.TrimSpace(line[i+1:])
			last = k
		}
	}
	flush()
	return out, sc.Err()
}

// Store fetches into and reads from a cache directory.
type Store struct {
	Dir      string
	Mirror   string // default http://archive.ubuntu.com/ubuntu
	Security string // default http://security.ubuntu.com/ubuntu
	HTTP     *http.Client
	Retry    netretry.Policy
	Now      func() time.Time
}

// Components and the refresh interval.
var Components = []string{"main", "restricted", "universe", "multiverse"}

// RefreshAfter is the scheduled refresh interval; older data is marked stale.
const RefreshAfter = 24 * time.Hour

type meta struct {
	ETag         string    `json:"etag"`
	LastModified string    `json:"lastModified"`
	Fetched      time.Time `json:"fetched"`
}

// Result of a refresh.
type Result struct {
	Packages []Package `json:"-"`
	Stale    bool      `json:"stale"`
	Fetched  time.Time `json:"fetched"`
	Notes    []string  `json:"notes"`
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Store) base(suite string) string {
	if strings.HasSuffix(suite, "-security") {
		if s.Security != "" {
			return s.Security
		}
		return "http://security.ubuntu.com/ubuntu"
	}
	if s.Mirror != "" {
		return s.Mirror
	}
	return "http://archive.ubuntu.com/ubuntu"
}

// get fetches url with a conditional GET; a 304 returns the cached bytes.
func (s *Store) get(ctx context.Context, url, cacheFile string) ([]byte, error) {
	var m meta
	if b, err := os.ReadFile(cacheFile + ".meta"); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	cached, cerr := os.ReadFile(cacheFile)
	hc := s.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 5 * time.Minute}
	}
	pol := s.Retry
	if pol.Attempts == 0 {
		pol = netretry.Default()
	}
	var body []byte
	err := pol.Do(ctx, func(int) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		if cerr == nil {
			if m.ETag != "" {
				req.Header.Set("If-None-Match", m.ETag)
			}
			if m.LastModified != "" {
				req.Header.Set("If-Modified-Since", m.LastModified)
			}
		}
		resp, err := hc.Do(req)
		if err != nil {
			return &netretry.RetryableError{Err: err}
		}
		defer resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusNotModified && cerr == nil:
			body = cached
			return nil
		case resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests:
			return &netretry.RetryableError{Err: fmt.Errorf("%s: %s", url, resp.Status)}
		case resp.StatusCode != http.StatusOK:
			return fmt.Errorf("%s: %s", url, resp.Status)
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 256<<20))
		if err != nil {
			return &netretry.RetryableError{Err: err}
		}
		body = b
		m = meta{ETag: resp.Header.Get("ETag"), LastModified: resp.Header.Get("Last-Modified")}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return body, nil
}

func (s *Store) save(cacheFile string, data []byte, m meta) error {
	if err := os.MkdirAll(filepath.Dir(cacheFile), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(cacheFile, data, 0o644); err != nil {
		return err
	}
	b, _ := json.Marshal(m)
	return os.WriteFile(cacheFile+".meta", b, 0o644)
}

// Refresh fetches and verifies the three suites for arch. On a network failure it falls back to
// the verified cache and marks the result stale (section 12). Data that fails verification is
// never used, cached or not.
func (s *Store) Refresh(ctx context.Context, codename, arch string) (Result, error) {
	var res Result
	var errs []string
	for _, suite := range []string{codename, codename + "-updates", codename + "-security"} {
		pk, fetched, stale, err := s.suite(ctx, suite, arch)
		if err != nil {
			if errors.Is(err, ErrBadSignature) || errors.Is(err, ErrHashMismatch) {
				return res, err
			}
			errs = append(errs, err.Error())
			continue
		}
		if stale {
			res.Stale = true
			res.Notes = append(res.Notes, fmt.Sprintf("%s: network unavailable, using data from %s", suite, fetched.Format(time.RFC3339)))
		}
		if res.Fetched.IsZero() || fetched.Before(res.Fetched) {
			res.Fetched = fetched
		}
		res.Packages = append(res.Packages, pk...)
	}
	if len(errs) == 3 {
		return res, fmt.Errorf("no package data: %s", strings.Join(errs, "; "))
	}
	res.Notes = append(res.Notes, errs...)
	if s.now().Sub(res.Fetched) > RefreshAfter {
		res.Stale = true
	}
	return res, nil
}

func (s *Store) suite(ctx context.Context, suite, arch string) ([]Package, time.Time, bool, error) {
	dir := filepath.Join(s.Dir, suite)
	inrel := filepath.Join(dir, "InRelease")
	url := s.base(suite) + "/dists/" + suite + "/InRelease"
	data, netErr := s.get(ctx, url, inrel)
	stale := false
	if netErr != nil {
		b, err := os.ReadFile(inrel)
		if err != nil {
			return nil, time.Time{}, false, netErr
		}
		data, stale = b, true
	}
	rel, err := VerifyInRelease(data)
	if err != nil {
		return nil, time.Time{}, false, err
	}
	var m meta
	if b, err := os.ReadFile(inrel + ".meta"); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	if !stale {
		m.Fetched = s.now().UTC()
		if err := s.save(inrel, data, m); err != nil {
			return nil, time.Time{}, false, err
		}
	}
	var out []Package
	for _, comp := range Components {
		rp := comp + "/binary-" + arch + "/Packages.xz"
		cf := filepath.Join(dir, comp+"-"+arch+"-Packages.xz")
		var raw []byte
		if stale {
			raw, err = os.ReadFile(cf)
		} else {
			raw, err = s.get(ctx, s.base(suite)+"/dists/"+suite+"/"+rp, cf)
		}
		if err != nil {
			return nil, time.Time{}, false, err
		}
		if err := rel.CheckFile(rp, raw); err != nil {
			return nil, time.Time{}, false, err
		}
		if !stale {
			if err := s.save(cf, raw, meta{Fetched: s.now().UTC()}); err != nil {
				return nil, time.Time{}, false, err
			}
		}
		zr, err := xz.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, time.Time{}, false, err
		}
		pk, err := ParsePackages(zr, suite, comp)
		if err != nil {
			return nil, time.Time{}, false, err
		}
		out = append(out, pk...)
	}
	return out, m.Fetched, stale, nil
}

// Latest keeps the highest version of each package name (dpkg ordering).
func Latest(pk []Package) map[string]Package {
	m := make(map[string]Package, len(pk)/2)
	for _, p := range pk {
		if cur, ok := m[p.Name]; !ok || Compare(p.Version, cur.Version) > 0 {
			m[p.Name] = p
		}
	}
	return m
}
