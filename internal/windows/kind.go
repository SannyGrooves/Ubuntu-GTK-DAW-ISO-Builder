package windows

import (
	"bytes"
	"io"
	"unicode/utf16"
)

func wide(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return b
}

// marks, in the order they are tried; engine/windows/kinds.py applies the same ones in the image,
// and TestKindsMatchTheImage keeps the two in step.
var marks = []struct {
	kind string
	any  [][]byte
}{
	{"nsis", [][]byte{[]byte("\xef\xbe\xad\xdeNullsoftInst")}},
	{"inno", [][]byte{[]byte("Inno Setup Setup Data"), []byte("JR.Inno.Setup")}},
	{"burn", [][]byte{[]byte(".wixburn")}},
	{"advanced", [][]byte{[]byte("Advanced Installer"), wide("Advanced Installer")}},
	{"installshield", [][]byte{[]byte("InstallShield"), wide("InstallShield")}},
}

// searchBytes: the marks are in the program part, before the packed files.
const searchBytes = 24 << 20

// Kind says what made a Windows installer: a key of Kinds, or ErrNotWindows.
func Kind(r io.Reader) (string, error) {
	b, err := io.ReadAll(io.LimitReader(r, searchBytes))
	if err != nil {
		return "", err
	}
	if bytes.HasPrefix(b, []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1")) {
		return "msi", nil
	}
	if !bytes.HasPrefix(b, []byte("MZ")) {
		return "", ErrNotWindows
	}
	for _, m := range marks {
		for _, mark := range m.any {
			if bytes.Contains(b, mark) {
				return m.kind, nil
			}
		}
	}
	return "other", nil
}
