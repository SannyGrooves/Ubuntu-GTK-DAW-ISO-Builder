package main

// Reads an Ubuntu initrd: concatenated newc cpio archives, the last one compressed.
// Used to read casper's own scripts (live-user creation, boot parameters) from the exact ISO.

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"path"
	"strconv"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

type cpioFile struct {
	Name string
	Mode uint32
	Data []byte
}

func readInitrd(b []byte) ([]cpioFile, error) {
	var out []cpioFile
	for len(b) > 0 {
		for len(b) > 0 && b[0] == 0 {
			b = b[1:]
		}
		if len(b) < 6 {
			break
		}
		if string(b[:6]) == "070701" || string(b[:6]) == "070702" {
			files, rest, err := parseCpio(b)
			if err != nil {
				return out, err
			}
			out = append(out, files...)
			b = rest
			continue
		}
		var r io.Reader
		var err error
		switch {
		case bytes.HasPrefix(b, []byte{0x28, 0xB5, 0x2F, 0xFD}):
			var d *zstd.Decoder
			d, err = zstd.NewReader(bytes.NewReader(b))
			r = d
		case bytes.HasPrefix(b, []byte{0xFD, '7', 'z', 'X', 'Z', 0}):
			r, err = xz.NewReader(bytes.NewReader(b))
		case bytes.HasPrefix(b, []byte{0x1F, 0x8B}):
			r, err = gzip.NewReader(bytes.NewReader(b))
		default:
			return out, fmt.Errorf("unknown initrd segment magic % x", b[:4])
		}
		if err != nil {
			return out, err
		}
		dec, err := io.ReadAll(r)
		if err != nil && len(dec) == 0 {
			return out, err
		}
		files, _, err := parseCpio(dec)
		out = append(out, files...)
		return out, err
	}
	return out, nil
}

func parseCpio(b []byte) ([]cpioFile, []byte, error) {
	var out []cpioFile
	hex := func(s []byte) uint32 { v, _ := strconv.ParseUint(string(s), 16, 32); return uint32(v) }
	pad4 := func(n int) int { return (n + 3) &^ 3 }
	off := 0
	for {
		if off+110 > len(b) {
			return out, nil, fmt.Errorf("truncated cpio header")
		}
		h := b[off : off+110]
		if string(h[:5]) != "07070" {
			return out, nil, fmt.Errorf("bad cpio magic at %d", off)
		}
		mode := hex(h[14:22])
		size := int(hex(h[54:62]))
		nameSize := int(hex(h[94:102]))
		name := string(b[off+110 : off+110+nameSize-1])
		dataOff := pad4(off + 110 + nameSize)
		if name == "TRAILER!!!" {
			return out, b[pad4(dataOff+size):], nil
		}
		out = append(out, cpioFile{Name: path.Clean(name), Mode: mode, Data: b[dataOff : dataOff+size]})
		off = pad4(dataOff + size)
	}
}
