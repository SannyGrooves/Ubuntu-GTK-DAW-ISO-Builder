package host

import "context"

// Optional contracts. An adapter implements them when it knows more about the machine than
// the Adapter interface asks for; callers test for them with a type assertion, so the Windows
// adapter and the test fakes need no change.

// EnvInfo describes where the Linux build environment runs. It is data for the preflight
// report and the wizard; the engine never branches on it.
type EnvInfo struct {
	// Kind is "wsl2" when the app itself runs inside a WSL2 distro (WSLg), "wsl1" for WSL 1,
	// and "" on a plain Linux machine.
	Kind string
	// Distro is the WSL distro name (WSL_DISTRO_NAME).
	Distro string
	// Automount is the root under which Windows drives appear, normally /mnt.
	Automount string
	// Interop reports that Windows programs (wsl.exe, explorer.exe, cmd.exe) can be started.
	Interop bool
	// GUI reports that a display server is reachable (WSLg: Wayland or X11 socket).
	GUI bool
	// Systemd reports that systemd runs as PID 1 in the distro.
	Systemd bool
	// WindowsHome is the Linux path of the Windows user profile (/mnt/c/Users/name), or "".
	WindowsHome string
}

// Environmental is implemented by adapters that can describe their environment.
type Environmental interface {
	Environment(ctx context.Context) EnvInfo
}

// Elevator is implemented by adapters that can say how Root commands get root, so the
// preflight can report the method and give the right fix when it does not work.
type Elevator interface {
	// RootMethod returns a stable id ("root", "sudo", "wsl-interop", "none") and a sentence
	// that says what will happen, for example "wsl.exe -d Ubuntu-26.04 -u root (no password)".
	RootMethod(ctx context.Context) (id, detail string)
}
