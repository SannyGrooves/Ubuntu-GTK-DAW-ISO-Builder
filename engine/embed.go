// Package engine embeds the Linux-side bash scripts (brief section 3) so the app and the CLI
// ship as single files; internal/build copies them into the build environment before a run.
package engine

import "embed"

// Files holds the scripts and their helpers.
//
//go:embed *.sh .shellcheckrc lib/*.py lib/*.sh
var Files embed.FS
