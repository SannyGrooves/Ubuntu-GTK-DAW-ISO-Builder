// Package hostselect picks the host adapter for the machine the app runs on: WindowsWSL2 on
// Windows, LinuxNative on Linux. No other host is supported (brief rule 1).
package hostselect

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	"isobuilder/internal/host"
	"isobuilder/internal/host/linuxnative"
	"isobuilder/internal/host/wsl2"
)

// Options for Select.
type Options struct {
	// Distro names the WSL2 distro to use on Windows. Empty picks the default WSL2 distro.
	Distro string
	// GOOS overrides runtime.GOOS in tests.
	GOOS string
	// WSLExec overrides how wsl.exe is run, in tests.
	WSLExec wsl2.ExecFunc
}

// GuidanceError explains what the user must do; the app never runs `wsl --install` itself.
type GuidanceError struct {
	Problem string
	Steps   []string
}

func (e *GuidanceError) Error() string {
	return e.Problem + "\n- " + strings.Join(e.Steps, "\n- ")
}

// notBuildHosts are distros that exist for other tools and cannot run builds.
var notBuildHosts = map[string]bool{"docker-desktop": true, "docker-desktop-data": true}

// Select returns the adapter for this machine.
func Select(ctx context.Context, o Options) (host.Adapter, error) {
	goos := o.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	switch goos {
	case "linux":
		return linuxnative.New(), nil
	case "windows":
		return selectWSL(ctx, o)
	}
	return nil, fmt.Errorf("unsupported host %q: this app runs on Windows 11 x64 and Linux x64 only", goos)
}

func selectWSL(ctx context.Context, o Options) (host.Adapter, error) {
	a := wsl2.New(o.Distro)
	exec := o.WSLExec
	if exec == nil {
		exec = a.Exec
	}
	distros, err := wsl2.ListDistros(ctx, exec)
	if err != nil {
		return nil, &GuidanceError{
			Problem: "WSL2 is not installed or not working: " + err.Error(),
			Steps: []string{
				"Open Terminal as administrator and run: wsl --install -d Ubuntu",
				"Restart Windows when asked, then open Ubuntu once to create your user.",
				"Run the preflight check again.",
			},
		}
	}
	var pick *wsl2.Distro
	for i := range distros {
		d := &distros[i]
		if o.Distro != "" {
			if strings.EqualFold(d.Name, o.Distro) {
				pick = d
				break
			}
			continue
		}
		if d.Default && !notBuildHosts[strings.ToLower(d.Name)] {
			pick = d
			break
		}
	}
	if pick == nil && o.Distro == "" {
		for i := range distros {
			if distros[i].Version == 2 && !notBuildHosts[strings.ToLower(distros[i].Name)] {
				pick = &distros[i]
				break
			}
		}
	}
	if pick == nil {
		if o.Distro != "" {
			return nil, &GuidanceError{Problem: fmt.Sprintf("WSL distro %q was not found", o.Distro),
				Steps: []string{"Run `wsl -l -v` to list your distros, then choose one of them."}}
		}
		return nil, &GuidanceError{Problem: "no WSL2 Linux distro is installed",
			Steps: []string{"Open Terminal as administrator and run: wsl --install -d Ubuntu", "Run the preflight check again."}}
	}
	if notBuildHosts[strings.ToLower(pick.Name)] {
		return nil, &GuidanceError{Problem: fmt.Sprintf("%q is an internal distro of another tool and cannot run builds", pick.Name),
			Steps: []string{"Install a Linux distro: wsl --install -d Ubuntu", "Choose it in Settings → Build environment."}}
	}
	if pick.Version != 2 {
		return nil, &GuidanceError{Problem: fmt.Sprintf("distro %q uses WSL version %d; builds need WSL2", pick.Name, pick.Version),
			Steps: []string{fmt.Sprintf("Run: wsl --set-version %s 2", pick.Name)}}
	}
	a.Distro = pick.Name
	if o.WSLExec != nil {
		a.Exec = o.WSLExec
	}
	return a, nil
}
