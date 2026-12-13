package main

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"
)

// bootReport describes the El Torito catalog, the MBR and the GPT of a hybrid ISO.
func (img *isoImage) bootReport() string {
	var b strings.Builder
	fmt.Fprintf(&b, "## El Torito boot catalog (LBA %d)\n\n", img.bootCatLBA)
	if img.bootCatLBA != 0 {
		cat := make([]byte, sector)
		if _, err := img.f.ReadAt(cat, int64(img.bootCatLBA)*sector); err == nil {
			platform := map[byte]string{0: "x86 BIOS", 0xEF: "UEFI", 1: "PowerPC", 2: "Mac"}
			for i := 0; i+32 <= len(cat); i += 32 {
				e := cat[i : i+32]
				switch e[0] {
				case 0x01:
					fmt.Fprintf(&b, "- validation entry, platform %s\n", platform[e[1]])
				case 0x88, 0x00:
					if e[0] == 0 && binary.LittleEndian.Uint32(e[8:12]) == 0 {
						continue
					}
					fmt.Fprintf(&b, "- boot entry: bootable=%v media=%d load-seg=0x%x sectors(512B)=%d image LBA=%d (%s)\n",
						e[0] == 0x88, e[1], binary.LittleEndian.Uint16(e[2:4]), binary.LittleEndian.Uint16(e[6:8]),
						binary.LittleEndian.Uint32(e[8:12]), img.fileAtLBA(int64(binary.LittleEndian.Uint32(e[8:12]))))
				case 0x90, 0x91:
					fmt.Fprintf(&b, "- section header: platform %s, entries %d, last=%v\n", platform[e[1]], binary.LittleEndian.Uint16(e[2:4]), e[0] == 0x91)
				}
			}
		}
	}

	mbr := make([]byte, 512)
	img.f.ReadAt(mbr, 0)
	fmt.Fprintf(&b, "\n## MBR (signature %x)\n\n", mbr[510:512])
	if !allZero(mbr[:440]) {
		fmt.Fprintf(&b, "- boot code present (first 440 bytes not empty)\n")
	}
	for i := 0; i < 4; i++ {
		e := mbr[446+16*i : 446+16*(i+1)]
		if e[4] == 0 {
			continue
		}
		start, n := binary.LittleEndian.Uint32(e[8:12]), binary.LittleEndian.Uint32(e[12:16])
		fmt.Fprintf(&b, "- partition %d: status 0x%02x type 0x%02x start %d (512B) sectors %d (%d MiB)\n", i+1, e[0], e[4], start, n, uint64(n)*512>>20)
	}

	gpt := make([]byte, 512)
	img.f.ReadAt(gpt, 512)
	if string(gpt[0:8]) == "EFI PART" {
		entLBA := binary.LittleEndian.Uint64(gpt[72:80])
		count := binary.LittleEndian.Uint32(gpt[80:84])
		size := binary.LittleEndian.Uint32(gpt[84:88])
		fmt.Fprintf(&b, "\n## GPT (entries at LBA %d, %d x %d bytes)\n\n", entLBA, count, size)
		ents := make([]byte, int(count)*int(size))
		img.f.ReadAt(ents, int64(entLBA)*512)
		for i := 0; i < int(count); i++ {
			e := ents[i*int(size) : (i+1)*int(size)]
			if allZero(e[0:16]) {
				continue
			}
			first, last := binary.LittleEndian.Uint64(e[32:40]), binary.LittleEndian.Uint64(e[40:48])
			fmt.Fprintf(&b, "- %d: type %s, LBA %d-%d (%d MiB), name %q\n", i+1, guid(e[0:16]), first, last, (last-first+1)*512>>20, utf16name(e[56:128]))
		}
	} else {
		fmt.Fprintf(&b, "\n## GPT\n\n- none at LBA 1\n")
	}
	return b.String()
}

func (img *isoImage) fileAtLBA(lba int64) string {
	for _, f := range img.files {
		if !f.Dir && f.Extents[0][0] == lba*sector {
			return f.Path
		}
	}
	return "not a file in the ISO tree (embedded image)"
}

func allZero(b []byte) bool {
	for _, c := range b {
		if c != 0 {
			return false
		}
	}
	return true
}

func guid(b []byte) string {
	return fmt.Sprintf("%08X-%04X-%04X-%X-%X", binary.LittleEndian.Uint32(b[0:4]), binary.LittleEndian.Uint16(b[4:6]),
		binary.LittleEndian.Uint16(b[6:8]), b[8:10], b[10:16])
}

func utf16name(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		c := binary.LittleEndian.Uint16(b[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return string(utf16.Decode(u))
}
