// Package engine embeds the Linux-side bash scripts (brief section 3) so the app and the CLI
// ship as single files; internal/build copies them into the build environment before a run.
package engine

import "embed"

// Files holds the scripts, their helpers, the vendored builds and artwork (vendor/README.md) and
// the Windows app integration (winapps/, D-032) and Win32 subsystem files (win32/, D-043) installed
// into the image.
//
//go:embed *.sh .shellcheckrc lib/*.py lib/*.sh vendor/*.zip vendor/*.jpg vendor/*.md winapps/* win32/*
var Files embed.FS

// Sandbox is run-sandboxed.sh, the build sandbox keeper (D-023). internal/build starts it with
// "bash -c" before the engine is copied into the work dir, so it also guards that copy.
//
//go:embed run-sandboxed.sh
var Sandbox string
