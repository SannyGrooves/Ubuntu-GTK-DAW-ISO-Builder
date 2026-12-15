package main

// Methods the wizard uses on the Linux app, and on it most when it runs inside a WSL2 distro
// (WSLg): where to start the file dialogs, which folders to suggest, how to show a result in
// Windows Explorer, and how to accept a Windows path typed or pasted into a field. They are
// bound to the frontend like every other App method. Outside WSL2 they return plain defaults.

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"isobuilder/internal/host"
	"isobuilder/internal/host/linuxnative"
)

// EnvironmentInfo is what the wizard shows and uses about the machine the build runs on.
type EnvironmentInfo struct {
	Host        string `json:"host"`                  // "linux-native", "windows-wsl2" or "unavailable"
	WSL2        bool   `json:"wsl2"`                  // the app itself runs inside a WSL2 distro
	Distro      string `json:"distro,omitempty"`      // WSL distro name
	GUI         bool   `json:"gui"`                   // WSLg display reachable
	Interop     bool   `json:"interop"`               // Windows programs can be started
	WindowsHome string `json:"windowsHome,omitempty"` // Linux path of the Windows profile
	Root        string `json:"root,omitempty"`        // how builds get root, in words
	ProjectsDir string `json:"projectsDir"`           // suggested parent of new project folders (Linux disk)
	OutputDir   string `json:"outputDir,omitempty"`   // suggested parent of the output folders ("" = inside the project)
	OutputWin   string `json:"outputWin,omitempty"`   // the same folder as Windows shows it (C:\Users\me\isobuilder-output)
	ISODir      string `json:"isoDir,omitempty"`      // where the ISO dialog starts
}

// pathMapper is implemented by the LinuxNative adapter; it knows the WSL distro.
type pathMapper interface{ WSL() linuxnative.WSL }

// Environment describes the build environment and suggests folders. It never fails: when the
// build environment cannot be selected (Windows without WSL2) it says "unavailable" and the
// Preflight page carries the guidance.
func (a *App) Environment() (EnvironmentInfo, error) {
	h, err := a.adapter()
	if err != nil {
		return EnvironmentInfo{Host: "unavailable", ProjectsDir: defaultProjectsDir()}, nil
	}
	info := EnvironmentInfo{Host: h.Name(), ProjectsDir: defaultProjectsDir()}
	ctx := a.context()
	if x, ok := h.(host.Elevator); ok {
		_, info.Root = x.RootMethod(ctx)
	}
	e, ok := h.(host.Environmental)
	if !ok {
		return info, nil
	}
	env := e.Environment(ctx)
	if env.Kind == "" {
		return info, nil
	}
	info.WSL2 = env.Kind == "wsl2"
	info.Distro, info.GUI, info.Interop, info.WindowsHome = env.Distro, env.GUI, env.Interop, env.WindowsHome
	if env.WindowsHome != "" {
		// Not under Documents or Desktop: OneDrive often redirects those, and a 6 GB ISO must
		// not be synced. A plain folder in the profile is predictable and easy to find.
		info.OutputDir = env.WindowsHome + "/isobuilder-output"
		if m, ok := h.(pathMapper); ok {
			info.OutputWin = m.WSL().ToWindows(info.OutputDir)
		}
		if d := env.WindowsHome + "/Downloads"; isDir(d) {
			info.ISODir = d
		}
	}
	return info, nil
}

func defaultProjectsDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "isobuilder-projects")
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// NormalizePath turns a Windows path typed or pasted into a field (C:\Users\me\a.iso,
// \\wsl.localhost\Ubuntu\home\me\p) into the Linux path inside WSL2. Any other input comes
// back unchanged, so the wizard can call it on every path field.
func (a *App) NormalizePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return p
	}
	h, err := a.adapter()
	if err != nil {
		return p
	}
	if m, ok := h.(pathMapper); ok {
		if s, err := m.WSL().FromWindows(p); err == nil {
			return s
		}
	}
	return p
}

// WindowsPath shows a Linux path the way Windows sees it (C:\... or \\wsl.localhost\...).
// Outside WSL2 it returns the path unchanged.
func (a *App) WindowsPath(p string) string {
	h, err := a.adapter()
	if err != nil {
		return p
	}
	if m, ok := h.(pathMapper); ok {
		return m.WSL().ToWindows(p)
	}
	return p
}

// Reveal shows a file or folder in the file manager: Windows Explorer from inside WSL2 (the
// file is selected), xdg-open elsewhere on Linux, Explorer on Windows.
func (a *App) Reveal(p string) error {
	st, statErr := os.Stat(p)
	h, _ := a.adapter()
	if m, ok := h.(pathMapper); ok && m.WSL().Interop {
		w := m.WSL()
		arg := "/select," + w.ToWindows(p)
		if statErr == nil && st.IsDir() {
			arg = w.ToWindows(p)
		}
		return explorer(a, w.Automount+"/c", "explorer.exe", arg)
	}
	if runtime.GOOS == "windows" {
		arg := "/select," + p
		if statErr == nil && st.IsDir() {
			arg = p
		}
		return explorer(a, "", "explorer.exe", arg)
	}
	dir := p
	if statErr != nil || !st.IsDir() {
		dir = filepath.Dir(p)
	}
	return exec.Command("xdg-open", dir).Start()
}

// explorer starts Explorer. It exits with status 1 even when it worked, so only a failure to
// start counts.
func explorer(a *App, dir, name, arg string) error {
	if dir != "" && !isDir(dir) {
		dir = ""
	}
	c := exec.CommandContext(a.context(), name, arg)
	c.Dir = dir
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }()
	return nil
}

// dialogDir is where the next file dialog starts: the Windows Downloads folder for the ISO
// inside WSL2, the projects folder for folders. Empty means the toolkit's own default.
func (a *App) dialogDir(forFile bool) string {
	info, err := a.Environment()
	if err != nil || !info.WSL2 {
		return ""
	}
	if forFile {
		return info.ISODir
	}
	if isDir(info.ProjectsDir) {
		return info.ProjectsDir
	}
	return ""
}
