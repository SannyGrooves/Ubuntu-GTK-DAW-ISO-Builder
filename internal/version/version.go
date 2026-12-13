// Package version holds build metadata, set with -ldflags at release time.
package version

var (
	// Version is the app version (semver). Overridden by the release build.
	Version = "0.1.0-dev"
	// Commit is the git commit the binary was built from.
	Commit = "unknown"
)

// AppName is the product name shown to users (decision D-003).
const AppName = "ISO Builder"
