// Package buildinfo reports which build of git-drill is running.
package buildinfo

import "runtime/debug"

// version is set at link time for release builds:
//
//	-ldflags "-X github.com/kencyke/git-drill/internal/buildinfo.version=v1.2.3"
var version string

// Version is the release version, or the module version for a binary built
// with "go install", or "dev" when neither is known.
func Version() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			return v
		}
	}
	return "dev"
}
