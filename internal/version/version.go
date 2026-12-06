// Package version provides build-time SemVer, commit, and platform metadata
// injected via Go -ldflags during build.
package version

import "fmt"

// Build metadata populated via -ldflags. Defaults apply to un-injected `go run` builds.
var (
	Version   = "0.1.0-dev"
	Commit    = "none"
	BuildDate = "unknown"
)

// Info returns the one-line banner printed by --version: the name and the version only.
func Info() string {
	return fmt.Sprintf("ospaman v%s", Version)
}
