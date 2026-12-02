// Package version holds build information injected with -ldflags.
package version

// Set at build time with -ldflags "-X github.com/josegonzalez/devcontainer-orbstack/internal/version.Version=...".
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// String returns a one-line description of the build.
func String() string {
	return Version + " (commit " + Commit + ", built " + Date + ")"
}
