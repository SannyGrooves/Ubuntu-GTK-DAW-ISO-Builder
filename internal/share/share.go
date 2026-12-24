// Package share puts a project's settings into one zip and reads such a zip (D-050). The zip has
// the settings and the user's own pictures and icon zip. It never has Windows installers and
// programs (mostly not the user's to pass on, and large), and never the paths of this computer.
//
// Taken from Nix-DAW-OS (github.com/SannyGrooves/Nix-DAW-OS, commit 77c993d) and adapted to Ubuntu.
package share

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"isobuilder/internal/history"
	"isobuilder/internal/project"
	"isobuilder/internal/theme"
)

const (
	settings = "project.json"
	// FilesDir is where an import puts the pictures and the icon zip, in the project folder.
	FilesDir = "shared-files"
	maxJSON  = 4 << 20
	// MaxBytes is the most a zip may hold when unpacked.
	MaxBytes = 2 << 30
)

// member is a file the zip may hold.
var member = regexp.MustCompile(`^files/(background\.(jpg|jpeg|png)|boot-menu\.(jpg|jpeg|png)|logo\.(svg|png)|icons\.zip)$`)

// files are the settings that name a file of the user, with the name it gets in the zip. Only
// files the project uses are listed.
func files(p *project.Project) map[string]*string {
	m := map[string]*string{}
	add := func(name string, field *string) {
		if *field != "" {
			m["files/"+name+strings.ToLower(path.Ext(strings.ReplaceAll(*field, `\`, "/")))] = field
		}
	}
	if p.Theme.Backdrop() == theme.BackgroundCustom {
		add("background", &p.Theme.BackgroundFile)
	}
	if p.Theme.Pack() == theme.IconsCustom {
		add("icons", &p.Theme.IconZip)
	}
	add("boot-menu", &p.Theme.GrubBackground)
	add("logo", &p.System.Logo)
	return m
}

// Export writes the zip and returns the names of Windows files that are not in it.
func Export(w io.Writer, p project.Project, now time.Time) ([]string, error) {
	var left []string
	for _, it := range p.Windows.Installers {
		left = append(left, it.Name)
	}
	for _, it := range p.Windows.Programs {
		left = append(left, it.Name)
	}
	p.Windows.Installers, p.Windows.Programs = nil, nil
	p.OutputDir, p.WorkDir, p.Source.ISO, p.Theme.IconFolder, p.Packages.Snapshot, p.Page = "", "", "", "", "", 1
	p.CustomSources = append([]project.AptSource(nil), p.CustomSources...)
	for i := range p.CustomSources {
		p.CustomSources[i].KeyFile = ""
	}
	z := zip.NewWriter(w)
	for name, field := range files(&p) {
		if !member.MatchString(name) {
			return nil, fmt.Errorf("share: %s is not a picture or zip that can be shared", filepath.Base(*field))
		}
		if err := addFile(z, name, *field, now); err != nil {
			return nil, err
		}
		*field = name
	}
	if p.Theme.Backdrop() != theme.BackgroundCustom {
		p.Theme.BackgroundFile = ""
	}
	if p.Theme.Pack() != theme.IconsCustom {
		p.Theme.IconZip = ""
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return nil, err
	}
	f, err := z.CreateHeader(&zip.FileHeader{Name: settings, Method: zip.Deflate, Modified: now})
	if err != nil {
		return nil, err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		return nil, err
	}
	return left, z.Close()
}

func addFile(z *zip.Writer, name, source string, now time.Time) error {
	in, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("share: %w", err)
	}
	defer in.Close()
	f, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now})
	if err != nil {
		return err
	}
	_, err = io.Copy(f, in)
	return err
}

// Import replaces the settings of the project in dir by those in the zip. The name, the source
// ISO, the folders and the user's Windows files of this project stay. Everything is checked before
// anything is written, and the old settings go into the history.
func Import(dir, file string, now time.Time) (project.Project, error) {
	cur, err := project.Load(dir)
	if err != nil {
		return cur, err
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		return cur, fmt.Errorf("share: %s is not a zip file: %w", filepath.Base(file), err)
	}
	defer z.Close()
	members := map[string]*zip.File{}
	var total uint64
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if f.Name != settings && !member.MatchString(f.Name) || !f.Mode().IsRegular() {
			return cur, fmt.Errorf("share: the zip holds %q, which does not belong in a settings zip", f.Name)
		}
		if members[f.Name] != nil {
			return cur, fmt.Errorf("share: the zip holds %s twice", f.Name)
		}
		members[f.Name] = f
		total += f.UncompressedSize64
	}
	if total > MaxBytes {
		return cur, errors.New("share: the zip is larger than 2 GB when unpacked")
	}
	if members[settings] == nil {
		return cur, errors.New("share: there is no project.json in the zip; use a zip made with \"Export settings\"")
	}
	b, err := read(members[settings], maxJSON)
	if err != nil {
		return cur, err
	}
	// The same rules as for a project file: options it does not name take the defaults Load gives.
	tmp, err := os.MkdirTemp("", "isobuilder-import-")
	if err != nil {
		return cur, err
	}
	defer os.RemoveAll(tmp)
	if err := os.WriteFile(filepath.Join(tmp, project.FileName), b, 0o600); err != nil {
		return cur, err
	}
	p, err := project.Load(tmp)
	if err != nil {
		return cur, fmt.Errorf("share: %w", err)
	}
	p.Name, p.ID, p.Version, p.ISOLabel, p.OutputDir, p.WorkDir, p.Source = cur.Name, cur.ID, cur.Version, cur.ISOLabel, cur.OutputDir, cur.WorkDir, cur.Source
	p.Windows.Installers, p.Windows.Programs = cur.Windows.Installers, cur.Windows.Programs
	p.Packages.Snapshot, p.Theme.IconFolder, p.Page = "", cur.Theme.IconFolder, cur.Page
	target, err := filepath.Abs(filepath.Join(dir, FilesDir, now.UTC().Format("20060102-150405")))
	if err != nil {
		return cur, err
	}
	wanted := files(&p)
	for name, field := range wanted {
		if *field != name || members[name] == nil {
			return cur, fmt.Errorf("share: the settings need %s, which is not in the zip", path.Base(name))
		}
		if err := sniff(members[name]); err != nil {
			return cur, err
		}
		*field = filepath.Join(target, path.Base(name))
	}
	for _, check := range []error{p.Theme.Validate(), p.System.Validate(), p.Audio.Validate(), p.Windows.Validate()} {
		if check != nil {
			return cur, fmt.Errorf("share: the settings do not fit this version of the builder: %w", check)
		}
	}
	for name, field := range wanted {
		if err := extract(members[name], *field); err != nil {
			return cur, err
		}
	}
	if _, err := history.Add(dir, cur, history.Entry{Kind: history.BeforeImport}, now); err != nil {
		return cur, fmt.Errorf("share: keep the current settings: %w", err)
	}
	return p, project.Save(dir, p, now)
}

func read(f *zip.File, limit int64) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("share: %s is damaged: %w", f.Name, err)
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("share: %s is too large", f.Name)
	}
	return b, nil
}

// sniff checks that a picture or zip is what its name says.
func sniff(f *zip.File) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	head := make([]byte, 4096)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("share: %s is damaged: %w", f.Name, err)
	}
	s := string(head[:n])
	ok := false
	switch path.Ext(f.Name) {
	case ".png":
		ok = strings.HasPrefix(s, "\x89PNG")
	case ".jpg", ".jpeg":
		ok = strings.HasPrefix(s, "\xff\xd8\xff")
	case ".svg":
		ok = strings.Contains(s, "<svg")
	case ".zip":
		ok = strings.HasPrefix(s, "PK\x03\x04")
	}
	if !ok {
		return fmt.Errorf("share: %s is not that kind of file", path.Base(f.Name))
	}
	return nil
}

func extract(f *zip.File, target string) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	// The size in the zip's directory can lie, so the limit counts what is really written.
	n, err := io.Copy(out, io.LimitReader(r, MaxBytes+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > MaxBytes {
		err = fmt.Errorf("share: %s is larger than 2 GB", f.Name)
	}
	if err != nil {
		_ = os.Remove(target)
	}
	return err
}
