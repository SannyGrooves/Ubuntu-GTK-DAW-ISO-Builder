// Package isoinfo holds what the engine learns about a source ISO (engine/00-analyze.sh writes
// analysis.json) and the integrity checks on it: SHA-256 against Ubuntu's signed SHA256SUMS
// (S38). The signature itself is checked with gpgv in the build environment (engine/05-verify.sh),
// because the keyring lives there; this package checks size, hash and the sums file format.
package isoinfo

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"isobuilder/internal/release"
)

// Analysis mirrors engine/lib/analyze.py's output. Unknown fields are ignored.
type Analysis struct {
	VolumeID           string              `json:"volume_id"`
	DiskInfo           string              `json:"disk_info"`
	Release            string              `json:"release"`     // "24.04"
	Suite              string              `json:"suite"`       // "noble"
	GnomeShell         string              `json:"gnome_shell"` // package version
	GnomeShellMajor    string              `json:"gnome_shell_major"`
	InstallSourcesForm string              `json:"install_sources_form"` // "list" or "dict"
	Layers             []string            `json:"layers"`
	Packages           map[string]string   `json:"packages"`
	KernelPreempt      map[string][]string `json:"kernel_preempt_config"`
	UbuntuExtensions   []string            `json:"ubuntu_enabled_extensions"`
	DockSchemas        []string            `json:"dock_schemas"`
	HasXorg            bool                `json:"has_xorg"`
	ElTorito           []string            `json:"el_torito"`
}

// Tier returns 1 for 24.04 LTS and 2 for 26.04 LTS (SC1), 3 for the other releases from 24.10 to
// 26.10 (experimental, D-027), and 0 for anything else. The table is internal/release.
func (a Analysis) Tier() int {
	if r, ok := release.Get(a.Release); ok {
		return r.Tier
	}
	return 0
}

// Supported reports whether the release is one this app builds from (SC1, D-027).
func (a Analysis) Supported() error {
	if a.Tier() == 0 {
		return release.UnsupportedError(a.Release)
	}
	if a.InstallSourcesForm != "list" && a.InstallSourcesForm != "dict" {
		return fmt.Errorf("unexpected install-sources.yaml form %q", a.InstallSourcesForm)
	}
	return nil
}

// HasPreemptDynamic reports whether any kernel config in the image has CONFIG_PREEMPT_DYNAMIC=y,
// which preempt=full needs (U4, S50).
func (a Analysis) HasPreemptDynamic() bool {
	for _, opts := range a.KernelPreempt {
		for _, o := range opts {
			if o == "CONFIG_PREEMPT_DYNAMIC=y" {
				return true
			}
		}
	}
	return false
}

// NTSync tells whether the ISO's kernel has the NT synchronisation driver (CONFIG_NTSYNC) that the
// Win32 subsystem uses (D-043): "yes", "no", or "" when no kernel config was found.
func (a Analysis) NTSync() string {
	out := ""
	for _, opts := range a.KernelPreempt {
		for _, o := range opts {
			if o == "CONFIG_NTSYNC=m" || o == "CONFIG_NTSYNC=y" {
				return "yes"
			}
			out = "no"
		}
	}
	return out
}

// LoadAnalysis reads analysis.json.
func LoadAnalysis(path string) (Analysis, error) {
	var a Analysis
	b, err := os.ReadFile(path)
	if err != nil {
		return a, err
	}
	if err := json.Unmarshal(b, &a); err != nil {
		return a, fmt.Errorf("%s: %w", path, err)
	}
	return a, nil
}

// ErrNotListed means the ISO's file name is not in SHA256SUMS.
var ErrNotListed = errors.New("the ISO is not listed in SHA256SUMS")

// ErrMismatch means the hash differs: a partial download or a different file.
var ErrMismatch = errors.New("SHA-256 does not match SHA256SUMS")

// ParseSums reads a sha256sum-style file ("<hex> *<name>" or "<hex>  <name>").
func ParseSums(r io.Reader) (map[string]string, error) {
	out := map[string]string{}
	sc := bufio.NewScanner(r)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 2 || len(f[0]) != 64 {
			return nil, fmt.Errorf("SHA256SUMS line %d is not '<sha256> <file>'", n)
		}
		if _, err := hex.DecodeString(f[0]); err != nil {
			return nil, fmt.Errorf("SHA256SUMS line %d: %v", n, err)
		}
		name := strings.TrimPrefix(strings.Join(f[1:], " "), "*")
		out[name] = strings.ToLower(f[0])
	}
	return out, sc.Err()
}

// FileSHA256 hashes a file, calling progress (may be nil) with bytes read so far.
func FileSHA256(path string, progress func(done int64)) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 4<<20)
	var done int64
	for {
		n, err := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
			done += int64(n)
			if progress != nil {
				progress(done)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Result of VerifyISO.
type Result struct {
	File     string `json:"file"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
	Expected string `json:"expected"`
	OK       bool   `json:"ok"`
}

// VerifyISO checks iso against the sums file beside it (or sumsPath when given).
func VerifyISO(iso, sumsPath string, progress func(done int64)) (Result, error) {
	res := Result{File: filepath.Base(iso)}
	st, err := os.Stat(iso)
	if err != nil {
		return res, err
	}
	res.Size = st.Size()
	if sumsPath == "" {
		sumsPath = filepath.Join(filepath.Dir(iso), "SHA256SUMS")
	}
	sf, err := os.Open(sumsPath)
	if err != nil {
		return res, fmt.Errorf("SHA256SUMS: %w (download it from the same folder as the ISO)", err)
	}
	sums, err := ParseSums(sf)
	sf.Close()
	if err != nil {
		return res, err
	}
	want, ok := sums[res.File]
	if !ok {
		return res, ErrNotListed
	}
	res.Expected = want
	got, err := FileSHA256(iso, progress)
	if err != nil {
		return res, err
	}
	res.SHA256 = got
	if got != want {
		return res, ErrMismatch
	}
	res.OK = true
	return res, nil
}
