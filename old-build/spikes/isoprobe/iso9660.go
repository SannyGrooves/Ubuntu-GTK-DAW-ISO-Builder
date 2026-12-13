package main

// Minimal read-only ISO 9660 reader with Rock Ridge names and symlinks (ECMA-119, IEEE P1282).
// Spike code: enough to list an Ubuntu ISO and read files without mounting it.

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
)

const sector = 2048

type isoFile struct {
	Path    string
	Dir     bool
	Size    int64
	Extents [][2]int64 // [byte offset, length]
	Link    string
}

type isoImage struct {
	f          *os.File
	files      []*isoFile
	byPath     map[string]*isoFile
	bootCatLBA uint32
	volumeID   string
}

func openISO(name string) (*isoImage, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	img := &isoImage{f: f, byPath: map[string]*isoFile{}}
	var root []byte
	for lba := int64(16); lba < 64; lba++ {
		vd := make([]byte, sector)
		if _, err := f.ReadAt(vd, lba*sector); err != nil {
			return nil, err
		}
		if string(vd[1:6]) != "CD001" {
			return nil, fmt.Errorf("no ISO 9660 volume descriptor at LBA %d", lba)
		}
		switch vd[0] {
		case 0:
			if strings.HasPrefix(string(vd[7:39]), "EL TORITO SPECIFICATION") {
				img.bootCatLBA = binary.LittleEndian.Uint32(vd[71:75])
			}
		case 1:
			root = append([]byte(nil), vd[156:156+34]...)
			img.volumeID = strings.TrimSpace(string(vd[40:72]))
		}
		if vd[0] == 255 {
			break
		}
	}
	if root == nil {
		return nil, fmt.Errorf("no primary volume descriptor")
	}
	if err := img.walk(root, "", 0); err != nil {
		return nil, err
	}
	return img, nil
}

func le32(b []byte) int64 { return int64(binary.LittleEndian.Uint32(b)) }

func (img *isoImage) readDir(rec []byte) ([]byte, error) {
	buf := make([]byte, le32(rec[10:14]))
	_, err := img.f.ReadAt(buf, le32(rec[2:6])*sector)
	return buf, err
}

// walk lists the directory whose record is rec. skip is the Rock Ridge SUSP skip length.
func (img *isoImage) walk(rec []byte, dir string, depth int) error {
	if depth > 64 {
		return fmt.Errorf("directory tree too deep at %s", dir)
	}
	data, err := img.readDir(rec)
	if err != nil {
		return err
	}
	var pending *isoFile // multi-extent file being assembled
	for off := 0; off < len(data); {
		l := int(data[off])
		if l == 0 {
			off = (off/sector + 1) * sector
			continue
		}
		r := data[off : off+l]
		off += l
		nameLen := int(r[32])
		raw := r[33 : 33+nameLen]
		if nameLen == 1 && (raw[0] == 0 || raw[0] == 1) {
			continue // "." and ".."
		}
		su := r[33+nameLen:]
		if nameLen%2 == 0 && len(su) > 0 {
			su = su[1:]
		}
		name, link := img.rockRidge(su)
		if name == "" {
			name = strings.ToLower(strings.SplitN(string(raw), ";", 2)[0])
			name = strings.TrimSuffix(name, ".")
		}
		p := path.Join(dir, name)
		flags := r[25]
		ext := [2]int64{le32(r[2:6]) * sector, le32(r[10:14])}
		if pending != nil && pending.Path == p {
			pending.Extents = append(pending.Extents, ext)
			pending.Size += ext[1]
			if flags&0x80 == 0 {
				pending = nil
			}
			continue
		}
		fi := &isoFile{Path: p, Dir: flags&2 != 0, Size: ext[1], Extents: [][2]int64{ext}, Link: link}
		img.files = append(img.files, fi)
		img.byPath[p] = fi
		if flags&0x80 != 0 {
			pending = fi
		}
		if fi.Dir {
			if err := img.walk(r, p, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// rockRidge returns the NM name and SL target from a System Use area, following CE entries.
func (img *isoImage) rockRidge(su []byte) (string, string) {
	var name, link strings.Builder
	for hops := 0; hops < 8 && len(su) >= 4; hops++ {
		var next []byte
		for len(su) >= 4 {
			sig, l := string(su[0:2]), int(su[2])
			if l < 4 || l > len(su) {
				break
			}
			e := su[:l]
			switch sig {
			case "NM":
				if e[4]&0x6 == 0 { // not "." / ".." flags
					name.Write(e[5:])
				}
			case "SL":
				comps := e[5:]
				for len(comps) >= 2 {
					cf, cl := comps[0], int(comps[1])
					if 2+cl > len(comps) {
						break
					}
					c := string(comps[2 : 2+cl])
					if link.Len() > 0 && !strings.HasSuffix(link.String(), "/") {
						link.WriteByte('/')
					}
					switch {
					case cf&0x2 != 0:
						c = "."
					case cf&0x4 != 0:
						c = ".."
					case cf&0x8 != 0:
						link.WriteByte('/')
						c = ""
					}
					link.WriteString(c)
					comps = comps[2+cl:]
				}
			case "CE":
				blk, offs, ln := le32(e[4:8]), le32(e[12:16]), le32(e[20:24])
				buf := make([]byte, ln)
				if _, err := img.f.ReadAt(buf, blk*sector+offs); err == nil {
					next = buf
				}
			case "ST":
				su = nil
			}
			if su == nil {
				break
			}
			su = su[l:]
		}
		if next == nil {
			break
		}
		su = next
	}
	return name.String(), link.String()
}

// open returns a reader over a contiguous file.
func (img *isoImage) section(p string) (*io.SectionReader, *isoFile, error) {
	fi, ok := img.byPath[p]
	if !ok {
		return nil, nil, fmt.Errorf("%s: not in ISO", p)
	}
	start := fi.Extents[0][0]
	end := start
	for _, e := range fi.Extents {
		if e[0] != end && e[0] != start {
			// Extents of a multi-extent file are normally back to back.
			if e[0] != end {
				return nil, nil, fmt.Errorf("%s: extents are not contiguous", p)
			}
		}
		end = e[0] + e[1]
	}
	return io.NewSectionReader(img.f, start, fi.Size), fi, nil
}

func (img *isoImage) readFile(p string) ([]byte, error) {
	s, fi, err := img.section(p)
	if err != nil {
		return nil, err
	}
	if fi.Size > 64<<20 {
		return nil, fmt.Errorf("%s: too large to read whole", p)
	}
	var b bytes.Buffer
	_, err = io.Copy(&b, s)
	return b.Bytes(), err
}

// readFileLarge reads a file of up to 512 MiB.
func (img *isoImage) readFileLarge(p string) ([]byte, error) {
	s, fi, err := img.section(p)
	if err != nil {
		return nil, err
	}
	if fi.Size > 512<<20 {
		return nil, fmt.Errorf("%s: too large", p)
	}
	b := make([]byte, fi.Size)
	_, err = io.ReadFull(s, b)
	return b, err
}
