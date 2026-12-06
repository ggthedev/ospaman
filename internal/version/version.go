// Package version provides build-time SemVer, commit, and platform metadata
// injected via Go -ldflags during build.
package version

import (
	"fmt"
	"runtime"
)

// Build metadata populated via -ldflags. Defaults apply to un-injected `go run` builds.
var (
	Version   = "0.1.0-dev"
	Commit    = "none"
	BuildDate = "unknown"
)

// Info returns a human-readable single-line version banner.
func Info() string {
	return fmt.Sprintf("ospaman v%s (commit %s, built %s, %s/%s)",
		Version, Commit, BuildDate, runtime.GOOS, runtime.GOARCH)
}
