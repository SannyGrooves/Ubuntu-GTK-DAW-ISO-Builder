package engine

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The Windows app integration (D-032) is checked here without Wine: msix-install unpacks into a
// prefix that already exists, and wine-run is pointed at a fake "wine" that prints its arguments.

const desktopManifest = `<?xml version="1.0" encoding="utf-8"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10"
         xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10"
         xmlns:rescap="http://schemas.microsoft.com/appx/manifest/foundation/windows10/restrictedcapabilities">
  <Identity Name="Contoso.Notes" Version="1.2.3.0" Publisher="CN=Contoso" ProcessorArchitecture="x64"/>
  <Properties><DisplayName>Contoso Notes</DisplayName><PublisherDisplayName>Contoso</PublisherDisplayName><Logo>Assets\StoreLogo.png</Logo></Properties>
  <Dependencies><PackageDependency Name="Microsoft.VCLibs.140.00.UWPDesktop" MinVersion="14.0.0.0" Publisher="CN=Microsoft"/></Dependencies>
  <Capabilities><rescap:Capability Name="runFullTrust"/></Capabilities>
  <Applications>
    <Application Id="App" Executable="VFS\ProgramFilesX64\Contoso Notes\notes.exe" EntryPoint="Windows.FullTrustApplication">
      <uap:VisualElements DisplayName="Contoso Notes" Description="Take notes" Square150x150Logo="Assets\Square150x150Logo.png" Square44x44Logo="Assets\Square44x44Logo.png" BackgroundColor="transparent"/>
    </Application>
  </Applications>
</Package>`

const uwpManifest = `<?xml version="1.0" encoding="utf-8"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10">
  <Identity Name="Contoso.Store" Version="1.0.0.0" Publisher="CN=Contoso" ProcessorArchitecture="x64"/>
  <Properties><DisplayName>ms-resource:AppName</DisplayName></Properties>
  <Applications><Application Id="App" Executable="Store.exe" EntryPoint="Contoso.Store.App"/></Applications>
</Package>`

func makeZip(t *testing.T, path string, files map[string][]byte) {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write(data)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func desktopPackage(t *testing.T, path string) {
	makeZip(t, path, map[string][]byte{
		"AppxManifest.xml":                              []byte(desktopManifest),
		"[Content_Types].xml":                           []byte("<Types/>"),
		"AppxBlockMap.xml":                              []byte("<BlockMap/>"),
		"AppxSignature.p7x":                             []byte("sig"),
		"AppxMetadata/CodeIntegrity.cat":                []byte("cat"),
		"VFS/ProgramFilesX64/Contoso%20Notes/notes.exe": []byte("MZ fake"),
		"VFS/SystemX64/vcruntime140.dll":                []byte("MZ dll"),
		"VFS/Fonts/contoso.ttf":                         []byte("font"),
		"Assets/Square150x150Logo.scale-100.png":        []byte("small"),
		"Assets/Square150x150Logo.scale-200.png":        []byte("larger logo"),
	})
}

type msixEnv struct {
	home, prefix string
}

// unixOnly skips on Windows: these files run inside the Linux image, and the tests drive them with
// Unix paths and a Unix shell.
func unixOnly(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("not run on Windows: the Windows app integration runs inside the Linux image")
	}
}

func newMsixEnv(t *testing.T) msixEnv {
	unixOnly(t)
	e := msixEnv{home: t.TempDir()}
	e.prefix = filepath.Join(e.home, ".wine")
	if err := os.MkdirAll(filepath.Join(e.prefix, "drive_c", "windows"), 0o755); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e msixEnv) run(t *testing.T, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(python(t), append([]string{"-I", filepath.Join("winapps", "msix-install")}, args...)...)
	cmd.Env = []string{"HOME=" + e.home, "PATH=/usr/bin:/bin", "WINEPREFIX=" + e.prefix}
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return string(out), code
}

func TestMsixInstallDesktopPackage(t *testing.T) {
	e := newMsixEnv(t)
	pkg := filepath.Join(t.TempDir(), "notes.msix")
	desktopPackage(t, pkg)
	out, code := e.run(t, pkg)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if !strings.Contains(out, "winetricks vcrun2022") {
		t.Errorf("VCLibs dependency note missing: %s", out)
	}
	dest := filepath.Join(e.prefix, "drive_c", "Program Files", "WindowsApps", "Contoso.Notes_1.2.3.0_x64")
	exeDir := filepath.Join(dest, "VFS", "ProgramFilesX64", "Contoso Notes")
	for _, f := range []string{filepath.Join(exeDir, "notes.exe"), filepath.Join(exeDir, "vcruntime140.dll"),
		filepath.Join(e.prefix, "drive_c", "windows", "Fonts", "contoso.ttf"), filepath.Join(dest, "AppxManifest.xml")} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	for _, f := range []string{"AppxSignature.p7x", "AppxBlockMap.xml", "[Content_Types].xml", "AppxMetadata"} {
		if _, err := os.Stat(filepath.Join(dest, f)); err == nil {
			t.Errorf("package metadata %s was copied", f)
		}
	}
	df := filepath.Join(e.home, ".local", "share", "applications", "msix-Contoso.Notes-App.desktop")
	b, err := os.ReadFile(df)
	if err != nil {
		t.Fatal(err)
	}
	d := string(b)
	for _, want := range []string{"Name=Contoso Notes", "Comment=Take notes", "--open \"" + filepath.Join(exeDir, "notes.exe") + "\"",
		"StartupWMClass=notes.exe", "Icon=" + filepath.Join(e.home, ".local", "share", "icons", "msix-install", "Contoso.Notes-App.png")} {
		if !strings.Contains(d, want) {
			t.Errorf("launcher lacks %q:\n%s", want, d)
		}
	}
	icon, _ := os.ReadFile(filepath.Join(e.home, ".local", "share", "icons", "msix-install", "Contoso.Notes-App.png"))
	if string(icon) != "larger logo" {
		t.Errorf("icon is %q, want the largest scale", icon)
	}
	list, _ := e.run(t, "--list")
	if !strings.Contains(list, "Contoso.Notes\t1.2.3.0") {
		t.Errorf("--list: %s", list)
	}
	// Installing again replaces the earlier install instead of failing.
	if out, code := e.run(t, pkg); code != 0 {
		t.Fatalf("reinstall exit %d: %s", code, out)
	}
	if out, code := e.run(t, "--remove", "Contoso.Notes"); code != 0 {
		t.Fatalf("remove exit %d: %s", code, out)
	}
	for _, f := range []string{dest, df, filepath.Join(e.prefix, "drive_c", "windows", "Fonts", "contoso.ttf")} {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("%s left after --remove", f)
		}
	}
}

func TestMsixInstallBundlePicksX64(t *testing.T) {
	e := newMsixEnv(t)
	dir := t.TempDir()
	inner := filepath.Join(dir, "inner.msix")
	desktopPackage(t, inner)
	b, _ := os.ReadFile(inner)
	bundle := filepath.Join(dir, "notes.msixbundle")
	makeZip(t, bundle, map[string][]byte{
		"AppxMetadata/AppxBundleManifest.xml": []byte(`<Bundle xmlns="http://schemas.microsoft.com/appx/2013/bundle"><Packages>
<Package Type="application" Architecture="arm64" FileName="Notes_arm64.msix"/>
<Package Type="application" Architecture="x64" FileName="Notes_x64.msix"/>
<Package Type="resource" FileName="Notes_language-de.msix"/></Packages></Bundle>`),
		"Notes_x64.msix":   b,
		"Notes_arm64.msix": []byte("not a zip"),
	})
	if out, code := e.run(t, bundle); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	var rec map[string]any
	rb, err := os.ReadFile(filepath.Join(e.home, ".local", "share", "msix-install", "Contoso.Notes.json"))
	if err != nil || json.Unmarshal(rb, &rec) != nil || rec["arch"] != "x64" {
		t.Errorf("record: %s %v", rb, err)
	}
}

func TestMsixInstallRefusals(t *testing.T) {
	e := newMsixEnv(t)
	dir := t.TempDir()
	cases := map[string]struct {
		files map[string][]byte
		want  string
	}{
		"uwp.msix":   {map[string][]byte{"AppxManifest.xml": []byte(uwpManifest)}, "Universal Windows Platform"},
		"arm.msix":   {map[string][]byte{"AppxManifest.xml": []byte(strings.Replace(desktopManifest, `ProcessorArchitecture="x64"`, `ProcessorArchitecture="arm64"`, 1))}, "arm64"},
		"evil.msix":  {map[string][]byte{"AppxManifest.xml": []byte(desktopManifest), "../../escape.txt": []byte("x")}, "unsafe path"},
		"plain.msix": {map[string][]byte{"readme.txt": []byte("x")}, "no AppxManifest.xml"},
	}
	for name, c := range cases {
		p := filepath.Join(dir, name)
		makeZip(t, p, c.files)
		out, code := e.run(t, p)
		if code == 0 || !strings.Contains(out, c.want) {
			t.Errorf("%s: exit %d, want refusal with %q: %s", name, code, c.want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(e.prefix, "drive_c", "Program Files")); err == nil {
		t.Errorf("a refused package wrote into the prefix")
	}
}

func TestWineRunDispatch(t *testing.T) {
	unixOnly(t)
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("not run: no sh")
	}
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "wine"), []byte("#!/bin/sh\necho \"wine $*\"\n"), 0o755)
	os.WriteFile(filepath.Join(bin, "msix-install"), []byte("#!/bin/sh\necho \"msix-install $*\"\n"), 0o755)
	work := t.TempDir()
	for _, f := range []string{"Setup.EXE", "tool.msi", "link.lnk", "lib.dll", "app.msix"} {
		os.WriteFile(filepath.Join(work, f), []byte("MZ"), 0o644)
	}
	run := func(args ...string) (string, int) {
		cmd := exec.Command(sh, append([]string{filepath.Join("winapps", "wine-run")}, args...)...)
		cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin"}
		out, err := cmd.CombinedOutput()
		if ee, ok := err.(*exec.ExitError); ok {
			return string(out), ee.ExitCode()
		}
		return string(out), 0
	}
	cases := []struct {
		args []string
		want string
		code int
	}{
		{[]string{filepath.Join(work, "Setup.EXE"), "/S"}, "wine " + filepath.Join(work, "Setup.EXE") + " /S", 0},
		{[]string{filepath.Join(work, "tool.msi")}, "wine msiexec /i " + filepath.Join(work, "tool.msi"), 0},
		{[]string{filepath.Join(work, "link.lnk")}, "wine start /unix " + filepath.Join(work, "link.lnk"), 0},
		{[]string{"--open", filepath.Join(work, "app.msix")}, "msix-install --gui " + filepath.Join(work, "app.msix"), 0},
		{[]string{filepath.Join(work, "lib.dll")}, "not a program", 2},
		{[]string{filepath.Join(work, "missing.exe")}, "does not exist", 2},
	}
	for _, c := range cases {
		out, code := run(c.args...)
		if code != c.code || !strings.Contains(out, c.want) {
			t.Errorf("%v: exit %d %q, want exit %d with %q", c.args, code, out, c.code, c.want)
		}
	}
}

func TestMimeappsMergeKeepsExisting(t *testing.T) {
	unixOnly(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "etc", "xdg", "mimeapps.list")
	os.MkdirAll(filepath.Dir(target), 0o755)
	os.WriteFile(target, []byte("[Default Applications]\napplication/x-msi=other.desktop\n\n[Added Associations]\ntext/plain=gedit.desktop\n"), 0o644)
	out, err := exec.Command(python(t), "-I", filepath.Join("lib", "mimeapps.py"), target, filepath.Join("winapps", "mimeapps.list")).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	b, _ := os.ReadFile(target)
	s := string(b)
	for _, want := range []string{"application/x-msi=other.desktop", "text/plain=gedit.desktop",
		"application/x-msdownload=wine-run.desktop", "application/msix=msix-install.desktop"} {
		if !strings.Contains(s, want) {
			t.Errorf("merged file lacks %q:\n%s", want, s)
		}
	}
}

// Every desktop entry the image gets names a MIME type that mimeapps.list maps to it, and the
// binfmt rule calls the launcher that is installed.
func TestWinappsFilesAgree(t *testing.T) {
	m, _ := Files.ReadFile("winapps/mimeapps.list")
	for _, d := range []string{"wine-run.desktop", "msix-install.desktop"} {
		b, err := Files.ReadFile("winapps/" + d)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range strings.Split(string(b), "\n") {
			if !strings.HasPrefix(l, "MimeType=") {
				continue
			}
			for _, mt := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(l, "MimeType="), ";"), ";") {
				if !strings.Contains(string(m), mt+"="+d) {
					t.Errorf("%s handles %s but mimeapps.list does not map it", d, mt)
				}
			}
		}
	}
	b, _ := Files.ReadFile("winapps/windows-exe.conf")
	if !strings.Contains(string(b), ":windows-exe:M::MZ::/usr/bin/wine-run:") {
		t.Errorf("binfmt rule: %s", b)
	}
}
