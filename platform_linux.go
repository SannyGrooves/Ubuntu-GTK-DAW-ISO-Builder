//go:build linux

package main

import (
	_ "embed"
	"os"

	"github.com/wailsapp/wails/v2/pkg/options/linux"

	"isobuilder/internal/host/linuxnative"
)

//go:embed scripts/package/isobuilder-256.png
var windowIcon []byte

// init runs before GTK and WebKit start, which is the only time their environment variables
// count. Inside WSL2 (WSLg) WebKitGTK's DMA-BUF renderer often fails to create its buffers and
// leaves a blank window, and the accessibility bridge waits for a D-Bus service WSL does not
// run. Both are switched off unless the user already set them. Outside WSL nothing changes.
func init() {
	if !linuxnative.DetectWSL(linuxnative.OSProbe()).Active {
		return
	}
	for k, v := range map[string]string{"WEBKIT_DISABLE_DMABUF_RENDERER": "1", "NO_AT_BRIDGE": "1"} {
		if _, set := os.LookupEnv(k); !set {
			_ = os.Setenv(k, v)
		}
	}
}

// platformOptions are the Linux window options. ProgramName must match the .desktop file
// (isobuilder.desktop), which is how WSLg and desktop shells pair the window with its Start
// menu entry and icon; Icon is the window icon. Hardware acceleration stays off, which is
// also Wails' own default for Linux (wails issue 2977) and the safe choice under WSLg.
func platformOptions() *linux.Options {
	return &linux.Options{
		Icon:             windowIcon,
		ProgramName:      "isobuilder",
		WebviewGpuPolicy: linux.WebviewGpuPolicyNever,
	}
}
