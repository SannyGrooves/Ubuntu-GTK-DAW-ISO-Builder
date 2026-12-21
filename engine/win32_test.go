package engine

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The Win32 subsystem tool (D-043) is checked here without Wine, on small DLL files that hold only
// an export table.

// makeDLL returns a 64-bit PE file with one section that exports the names.
func makeDLL(names ...string) []byte {
	const pe, opt, raw, rva = 0x40, 0x40 + 24, 0x200, 0x1000
	le := binary.LittleEndian
	b := make([]byte, raw)
	copy(b, "MZ")
	le.PutUint32(b[0x3c:], pe)
	copy(b[pe:], "PE\x00\x00")
	le.PutUint16(b[pe+6:], 1)      // one section
	le.PutUint16(b[pe+20:], 0x80)  // optional header size
	le.PutUint16(b[opt:], 0x20b)   // PE32+
	le.PutUint32(b[opt+112:], rva) // export directory
	section := b[opt+0x80:]        // name, virtual size, address, raw size, raw offset
	data := make([]byte, 40+4*len(names))
	le.PutUint32(data[24:], uint32(len(names)))
	le.PutUint32(data[32:], rva+40)
	for i, n := range names {
		le.PutUint32(data[40+4*i:], rva+uint32(len(data)))
		data = append(append(data, n...), 0)
	}
	le.PutUint32(section[8:], uint32(len(data)))
	le.PutUint32(section[12:], rva)
	le.PutUint32(section[16:], uint32(len(data)))
	le.PutUint32(section[20:], raw)
	return append(b, data...)
}

func TestWin32Subsystem(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the tool runs in the Linux image")
	}
	var tiers struct {
		Tiers []struct {
			Functions map[string][]string `json:"functions"`
		} `json:"tiers"`
	}
	list, err := Files.ReadFile("win32/api-tiers.json")
	if err == nil {
		err = json.Unmarshal(list, &tiers)
	}
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"ntdll.dll": nil, "kernel32.dll": nil, "kernelbase.dll": nil, "user32.dll": nil, "gdi32.dll": nil, "win32u.dll": nil, "advapi32.dll": nil}
	for _, tier := range tiers.Tiers {
		for dll, names := range tier.Functions {
			want[dll] = append(want[dll], names...)
		}
	}
	if len(want["kernel32.dll"]) == 0 || len(want["user32.dll"]) == 0 {
		t.Fatal("the function list has no kernel32 or user32")
	}
	root := t.TempDir()
	dlls := filepath.Join(root, "lib", "wine", "x86_64-windows")
	for _, f := range []string{"bin/wineserver", "lib/wine/x86_64-unix/ntdll.so", "lib/wine/x86_64-unix/win32u.so", "lib/wine/x86_64-windows/x.dll"} {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(dll string, data []byte) {
		if err := os.WriteFile(filepath.Join(dlls, dll), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for dll, names := range want {
		write(dll, makeDLL(names...))
	}
	// The tool looks for the system's Wine; this points it at the folder above.
	const driver = `import importlib.machinery, importlib.util, sys
l = importlib.machinery.SourceFileLoader("w", "win32/win32-subsystem")
m = importlib.util.module_from_spec(importlib.util.spec_from_loader("w", l)); l.exec_module(m)
m.TIERS = "win32/api-tiers.json"; m.find_wine = lambda: (sys.argv[1] + "/bin", sys.argv[1] + "/lib/wine/x86_64-windows")
sys.exit(m.main(sys.argv[2:]))`
	run := func(args ...string) (string, int) {
		cmd := exec.Command("python3", append([]string{"-B", "-c", driver, root}, args...)...)
		out, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil {
			t.Fatal(err)
		}
		return string(out), cmd.ProcessState.ExitCode()
	}
	if out, code := run("check"); code != 0 || strings.Contains(out, "missing") {
		t.Fatalf("complete DLLs: exit %d\n%s", code, out)
	}
	if out, code := run("status"); code != 0 || !strings.Contains(out, "kernel-ntsync: ") || !strings.Contains(out, "win32-dlls: ntdll=0 kernel32=") {
		t.Fatalf("status: exit %d\n%s", code, out)
	}
	gone := want["kernel32.dll"][0]
	write("kernel32.dll", makeDLL(want["kernel32.dll"][1:]...))
	if out, code := run("check"); code != 0 || !strings.Contains(out, "missing: kernel32.dll!"+gone) {
		t.Fatalf("one function less is reported, not fatal: exit %d\n%s", code, out)
	}
	write("kernel32.dll", []byte("not a DLL"))
	if out, code := run("check"); code != 1 || !strings.Contains(out, "missing or unreadable: kernel32.dll") {
		t.Fatalf("broken kernel32: exit %d\n%s", code, out)
	}
	write("kernel32.dll", makeDLL(want["kernel32.dll"]...))
	os.Remove(filepath.Join(root, "lib", "wine", "x86_64-unix", "ntdll.so"))
	if out, code := run("status"); code != 1 || !strings.Contains(out, "native-api: ntdll.so=missing") {
		t.Fatalf("no native API: exit %d\n%s", code, out)
	}
	// A stand-in for Wine: it answers as cmd does, and saves the file when told to.
	fake := func(save string) {
		script := "#!/bin/sh\necho 'Microsoft Windows 10.0.19045'\necho SYSTEM32-FOUND\necho '    ProgramFilesDir    REG_SZ    C:'\n" + save + "\necho TEST-DONE\n"
		if err := os.WriteFile(filepath.Join(root, "bin", "wine"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "bin", "wineserver"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	fake(`echo SAVED > "$(dirname "$(printf %s "${4#Z:}" | tr '\\' /)")/from-windows.txt"`)
	if out, code := run("test"); code != 0 || !strings.Contains(out, "windows-program: ran, Microsoft Windows") || !strings.Contains(out, "kernel-sync: unknown") {
		t.Fatalf("program test: exit %d\n%s", code, out)
	}
	fake("")
	if out, code := run("test"); code != 1 || !strings.Contains(out, "files: not saved") {
		t.Fatalf("the program saved nothing: exit %d\n%s", code, out)
	}
	if _, code := run("nonsense"); code != 2 {
		t.Fatalf("bad argument: exit %d", code)
	}
}
