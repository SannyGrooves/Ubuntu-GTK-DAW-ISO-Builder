package engine

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The unpacked size of a layer comes from `unsquashfs -lls` (v2 U7, D-042): files rounded up to
// 4 KiB, 4 KiB per directory, links free, and a large file repeated under the same name, size
// and time (a hard link, as in snapd's seed and snaps folders) counted once.
func TestUnpackedBytesFromListing(t *testing.T) {
	listing := strings.Join([]string{
		"drwxr-xr-x root/root               357 2026-09-14 19:04 squashfs-root",
		"lrwxrwxrwx root/root                 7 2024-04-22 13:08 squashfs-root/bin -> usr/bin",
		"-rw-r--r-- root/root                 1 2024-04-08 16:12 squashfs-root/boot/a",
		"-rw-r--r-- root/root              4097 2024-04-08 16:12 squashfs-root/boot/b c",
		"-rw------- root/root         644382720 2026-09-14 19:08 squashfs-root/var/lib/snapd/snaps/gnome.snap",
		"-rw------- root/root         644382720 2026-09-14 19:08 squashfs-root/var/lib/snapd/seed/snaps/gnome.snap",
		"-rw-r--r-- root/root                 1 2024-04-08 16:12 squashfs-root/other/a",
		"crw-r--r-- root/root             1,  3 2024-04-08 16:12 squashfs-root/dev/null",
		"",
	}, "\n")
	cmd := exec.Command(python(t), "-I", filepath.Join("lib", "analyze.py"), "unpacked")
	cmd.Stdin = strings.NewReader(listing)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	// dir 4096 + a 4096 + "b c" 8192 + one snap 644382720 + small duplicate a 4096 (kept: small files are not deduplicated)
	want := 4096 + 4096 + 8192 + 644382720 + 4096
	if got := strings.TrimSpace(string(out)); got != strconv.Itoa(want) {
		t.Fatalf("unpacked = %s, want %d", got, want)
	}
}
