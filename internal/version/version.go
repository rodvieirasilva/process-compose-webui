// Package version carries build-time metadata injected with -ldflags.
package version

import "fmt"

// Set by GoReleaser / Makefile ldflags. Defaults are dev values.
var (
	Version    = "v0.1.0-dev"
	Commit     = "unknown"
	Date       = "unknown"
	ReleaseURL = "https://github.com/rodvieirasilva/process-compose-webui/releases/tag/v0.1.0"
)

// Info is the JSON shape of /version and /api/version.
type Info struct {
	Version    string `json:"version"`
	Commit     string `json:"commit"`
	BuiltAtUTC string `json:"built_at_utc"`
	ReleaseURL string `json:"release_url"`
}

// Current returns the build metadata.
func Current() Info {
	return Info{Version: Version, Commit: Commit, BuiltAtUTC: Date, ReleaseURL: ReleaseURL}
}

// String renders "v0.1.0 (abc1234, 2026-12-16T00:00:00Z)".
func (i Info) String() string {
	return fmt.Sprintf("%s (%s, %s)", i.Version, i.Commit, i.BuiltAtUTC)
}
