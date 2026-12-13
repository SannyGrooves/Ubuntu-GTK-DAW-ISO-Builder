// Command isoprobe is a Phase 0 spike: it analyses an Ubuntu desktop ISO without mounting it and
// without Linux tools, so the open checks of docs/cubic-analysis.md section 8 can be answered
// while the WSL2 build environment is unavailable (E-001).
//
// Usage: go run . <iso> <outdir>
//
// Writes to <outdir>: summary.md (the findings), iso-files.txt, layer-<name>.txt listings, and
// copies of the small files that matter (install-sources.yaml, grub configs, manifests, Ubuntu
// GSettings overrides, kernel config, seed.yaml, adduser.conf, extension metadata).
package main

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/CalebQ42/squashfs"
)

// Files copied out of each layer, as path.Match patterns relative to the root.
var interesting = []string{
	"etc/os-release",
	"etc/lsb-release",
	"etc/adduser.conf",
	"etc/default/grub",
	"etc/default/grub.d/*",
	"etc/apt/sources.list",
	"etc/apt/sources.list.d/*",
	"etc/security/limits.d/*",
	"etc/sysctl.d/*",
	"etc/dconf/profile/*",
	"etc/dconf/db/*.d/*",
	"etc/gdm3/*.conf",
	"etc/casper.conf",
	"etc/sudoers.d/*",
	"usr/share/glib-2.0/schemas/*.gschema.override",
	"usr/share/gnome-shell/extensions/*/metadata.json",
	"usr/share/gnome-shell/modes/*.json",
	"boot/config-*",
	"var/lib/snapd/seed/seed.yaml",
	"usr/lib/python3/dist-packages/*/autoinstall*",
	"usr/share/subiquity/*.yaml",
	"usr/share/ubuntu-desktop-provision/*",
	"etc/subiquity/*",
	"usr/share/xsessions/*",
	"usr/share/wayland-sessions/*",
	"usr/lib/casper/*",
}

type entry struct {
	path string
	kind string // f d l c b p s
	size int64
	link string
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: isoprobe <iso> <outdir>")
		os.Exit(2)
	}
	isoPath, out := os.Args[1], os.Args[2]
	if err := run(isoPath, out); err != nil {
		fmt.Fprintln(os.Stderr, "isoprobe:", err)
		os.Exit(1)
	}
}

func run(isoPath, out string) error {
	start := time.Now()
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	img, err := openISO(isoPath)
	if err != nil {
		return err
	}
	var sum strings.Builder
	fmt.Fprintf(&sum, "# isoprobe: %s\n\nVolume ID: `%s`\n\n", filepath.Base(isoPath), img.volumeID)

	// Full ISO file list.
	var lines []string
	for _, f := range img.files {
		t := "f"
		if f.Dir {
			t = "d"
		}
		if f.Link != "" {
			t = "l -> " + f.Link
		}
		lines = append(lines, fmt.Sprintf("%s\t%d\t%s\t@%d", f.Path, f.Size, t, f.Extents[0][0]))
	}
	writeLines(filepath.Join(out, "iso-files.txt"), lines)

	// casper/ listing.
	fmt.Fprintf(&sum, "## casper/ (%s)\n\n| File | Size |\n|---|---:|\n", "top level")
	var squashes []string
	for _, f := range img.files {
		if path.Dir(f.Path) == "casper" && !f.Dir {
			fmt.Fprintf(&sum, "| `%s` | %d |\n", path.Base(f.Path), f.Size)
			if strings.HasSuffix(f.Path, ".squashfs") {
				squashes = append(squashes, f.Path)
			}
		}
	}

	// Small ISO files.
	for _, p := range []string{"casper/install-sources.yaml", "boot/grub/grub.cfg", "boot/grub/loopback.cfg", ".disk/info",
		".disk/base_installable", ".disk/cd_type", "boot/grub/x86_64-efi/grub.cfg", "EFI/boot/grub.cfg", "efi/boot/grub.cfg"} {
		if b, err := img.readFile(p); err == nil {
			save(out, "iso", p, b)
		}
	}
	for _, f := range img.files {
		if path.Dir(f.Path) == "casper" && (strings.HasSuffix(f.Path, ".manifest") || strings.HasSuffix(f.Path, ".size")) {
			if b, err := img.readFile(f.Path); err == nil {
				save(out, "iso", f.Path, b)
			}
		}
	}

	sum.WriteString("\n" + img.bootReport())

	// casper scripts from the initrd (live user, groups, boot parameters).
	if b, err := img.readFileLarge("casper/initrd"); err == nil {
		files, ierr := readInitrd(b)
		n := 0
		for _, f := range files {
			if f.Mode&0o170000 == 0o100000 && (strings.HasPrefix(f.Name, "scripts/casper") || f.Name == "conf/conf.d/casper" || strings.HasPrefix(f.Name, "etc/casper")) {
				save(out, "initrd", f.Name, f.Data)
				n++
			}
		}
		fmt.Fprintf(&sum, "\n## initrd\n\n%d entries read, %d casper files copied", len(files), n)
		if ierr != nil {
			fmt.Fprintf(&sum, " (stopped: %v)", ierr)
		}
		sum.WriteString("\n")
	}

	// Layers.
	layers := map[string][]entry{}
	order := []string{}
	for _, sq := range squashes {
		name := strings.TrimSuffix(path.Base(sq), ".squashfs")
		sec, _, err := img.section(sq)
		if err != nil {
			fmt.Fprintf(&sum, "\n- %s: %v\n", name, err)
			continue
		}
		r, err := squashfs.NewReader(sec)
		if err != nil {
			fmt.Fprintf(&sum, "\n- %s: cannot read squashfs: %v\n", name, err)
			continue
		}
		ents := listLayer(r, name)
		layers[name] = ents
		order = append(order, name)
		var ll []string
		for _, e := range ents {
			ll = append(ll, fmt.Sprintf("%s\t%s\t%d\t%s", e.kind, e.path, e.size, e.link))
		}
		writeLines(filepath.Join(out, "layer-"+name+".txt"), ll)
		// Only the three main layers are mined for files (language layers are many).
		if name == "minimal" || name == "minimal.standard" || name == "minimal.standard.live" || name == "filesystem" {
			copyInteresting(r, ents, filepath.Join(out, "layers", name))
		}
	}

	fmt.Fprintf(&sum, "\n## Squashfs layers\n\n| Layer | Entries | Files | Whiteouts (char dev) | Bytes in files |\n|---|---:|---:|---:|---:|\n")
	for _, n := range order {
		var files, cdev int
		var bytes int64
		for _, e := range layers[n] {
			switch e.kind {
			case "f":
				files++
				bytes += e.size
			case "c":
				cdev++
			}
		}
		fmt.Fprintf(&sum, "| `%s` | %d | %d | %d | %d |\n", n, len(layers[n]), files, cdev, bytes)
	}

	// Live-layer duplicates (U6): non-directory paths in the live layer that a lower layer also has.
	if live, ok := layers["minimal.standard.live"]; ok {
		lower := map[string]string{}
		for _, n := range []string{"minimal", "minimal.standard"} {
			for _, e := range layers[n] {
				if e.kind != "d" {
					lower[e.path] = n
				}
			}
		}
		var dups []string
		watch := regexp.MustCompile(`^(usr/share/glib-2\.0/schemas/|etc/dconf/|etc/skel/|var/lib/dpkg/status|usr/share/gnome-shell/|etc/default/grub|etc/security/|etc/sysctl)`)
		var watched []string
		for _, e := range live {
			if e.kind == "d" {
				continue
			}
			if l, ok := lower[e.path]; ok {
				d := fmt.Sprintf("%s (also in %s)", e.path, l)
				dups = append(dups, d)
				if watch.MatchString(e.path) {
					watched = append(watched, d)
				}
			}
		}
		writeLines(filepath.Join(out, "live-duplicates.txt"), dups)
		fmt.Fprintf(&sum, "\n## Live layer shadows (U6)\n\n%d non-directory entries of `minimal.standard.live` also exist in a lower layer (full list: `live-duplicates.txt`).\nThose in theme/audio-relevant places:\n\n", len(dups))
		if len(watched) == 0 {
			sum.WriteString("- none\n")
		}
		for _, w := range watched {
			fmt.Fprintf(&sum, "- `%s`\n", w)
		}
		var skel []string
		for _, e := range live {
			if strings.HasPrefix(e.path, "etc/skel") || strings.HasPrefix(e.path, "usr/share/glib-2.0/schemas") || strings.HasPrefix(e.path, "etc/dconf") {
				skel = append(skel, e.kind+" "+e.path)
			}
		}
		fmt.Fprintf(&sum, "\nEntries of the live layer under `etc/skel`, `etc/dconf` and the schemas folder: %d\n\n", len(skel))
		for _, s := range skel {
			fmt.Fprintf(&sum, "- `%s`\n", s)
		}
	}

	// Package versions that matter, from the manifests.
	fmt.Fprintf(&sum, "\n## Package versions (from casper/*.manifest)\n\n")
	want := regexp.MustCompile(`^(gnome-shell|gnome-shell-extension-[a-z0-9-]+|linux-image-[^\s]+|linux-generic[^\s]*|linux-lowlatency[^\s]*|mutter|gdm3|pipewire|pipewire-jack|wireplumber|ubuntu-desktop-provision|subiquity|snapd|casper|grub-efi-amd64-signed|shim-signed|zstd|squashfs-tools|python3|libgtk-4-1|libadwaita-1-0|sassc|libglib2\.0-dev-bin|libxml2-utils|rtirq-init|zram-tools|systemd-zram-generator|ubuntu-session|yaru-theme-gtk|gnome-shell-ubuntu-extensions)\s`)
	for _, f := range img.files {
		if !strings.HasSuffix(f.Path, ".manifest") || path.Dir(f.Path) != "casper" {
			continue
		}
		b, err := img.readFile(f.Path)
		if err != nil {
			continue
		}
		var hits []string
		sc := bufio.NewScanner(strings.NewReader(string(b)))
		for sc.Scan() {
			if want.MatchString(sc.Text() + " ") {
				hits = append(hits, "`"+strings.Join(strings.Fields(sc.Text()), " ")+"`")
			}
		}
		if len(hits) > 0 {
			fmt.Fprintf(&sum, "- **%s**: %s\n", path.Base(f.Path), strings.Join(hits, ", "))
		}
	}

	for n, errs := range walkErrors {
		fmt.Fprintf(&sum, "\n**Read errors in %s: %d** (first: %s)\n", n, len(errs), errs[0])
	}
	fmt.Fprintf(&sum, "\nProbe time: %s\n", time.Since(start).Round(time.Second))
	return os.WriteFile(filepath.Join(out, "summary.md"), []byte(sum.String()), 0o644)
}

var walkErrors = map[string][]string{}

// The squashfs library joins nested paths with the host separator, which breaks on Windows, so
// every lookup below goes one path component at a time through Sub.
func subDir(fsys fs.FS, name string) (fs.FS, error) {
	if s, ok := fsys.(fs.SubFS); ok {
		return s.Sub(name)
	}
	return nil, fmt.Errorf("%T cannot Sub", fsys)
}

func listLayer(r squashfs.Reader, layer string) []entry {
	var ents []entry
	var walk func(fsys fs.FS, prefix string, depth int)
	walk = func(fsys fs.FS, prefix string, depth int) {
		if depth > 80 {
			return
		}
		des, err := fs.ReadDir(fsys, ".")
		if err != nil {
			walkErrors[layer] = append(walkErrors[layer], prefix+": "+err.Error())
			return
		}
		for _, d := range des {
			p := path.Join(prefix, d.Name())
			e := entry{path: p, kind: "f"}
			if info, ierr := d.Info(); ierr == nil {
				e.size = info.Size()
				if sf, ok := info.(squashfs.FileInfo); ok {
					switch {
					case sf.IsDir():
						e.kind = "d"
					case sf.IsSymlink():
						e.kind, e.link, e.size = "l", sf.SymlinkPath(), 0
					case sf.IsDevice():
						e.kind, e.size = "c", 0
					case sf.IsFifo():
						e.kind = "p"
					case sf.IsSocket():
						e.kind = "s"
					}
				} else if d.IsDir() {
					e.kind = "d"
				}
			} else if d.IsDir() {
				e.kind = "d"
			}
			ents = append(ents, e)
			if e.kind == "d" {
				sub, err := subDir(fsys, d.Name())
				if err != nil {
					walkErrors[layer] = append(walkErrors[layer], p+": "+err.Error())
					continue
				}
				walk(sub, p, depth+1)
			}
		}
	}
	walk(r, "", 0)
	sort.Slice(ents, func(i, j int) bool { return ents[i].path < ents[j].path })
	return ents
}

func readLayerFile(r squashfs.Reader, p string) ([]byte, error) {
	var fsys fs.FS = r
	parts := strings.Split(p, "/")
	for _, d := range parts[:len(parts)-1] {
		sub, err := subDir(fsys, d)
		if err != nil {
			return nil, err
		}
		fsys = sub
	}
	return fs.ReadFile(fsys, parts[len(parts)-1])
}

func copyInteresting(r squashfs.Reader, ents []entry, dest string) {
	for _, e := range ents {
		if e.kind != "f" || e.size > 8<<20 {
			continue
		}
		for _, pat := range interesting {
			if ok, _ := path.Match(pat, e.path); ok {
				if b, err := readLayerFile(r, e.path); err == nil {
					save(dest, "", e.path, b)
				} else {
					walkErrors["copy"] = append(walkErrors["copy"], e.path+": "+err.Error())
				}
				break
			}
		}
	}
}

func save(base, sub, rel string, b []byte) {
	p := filepath.Join(base, sub, filepath.FromSlash(rel))
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, b, 0o644)
}

func writeLines(p string, lines []string) {
	os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}
