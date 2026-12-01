package common

import (
	"runtime/debug"
	"strings"
)

// embeddedVersionFileContent carries the content of the repository VERSION
// file, injected by main via go:embed (this package cannot embed ../VERSION
// itself: go:embed patterns may not escape the package directory).
var embeddedVersionFileContent string

// SetEmbeddedVersion records the VERSION file content for ResolveVersion.
// Called once by main before InitEnv.
func SetEmbeddedVersion(v string) {
	embeddedVersionFileContent = strings.TrimSpace(v)
}

// ResolveVersion returns the effective version, highest priority first:
// ldflags-injected Version, the embedded VERSION file, then the VCS revision
// of the checkout (dev builds). It never returns an empty string.
func ResolveVersion() string {
	if v := strings.TrimSpace(Version); v != "" && v != "v0.0.0" {
		return v
	}
	if v := embeddedVersionFileContent; v != "" && v != "v0.0.0" {
		return v
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				return "v0.0.0-dev-" + s.Value[:7]
			}
		}
	}
	return "v0.0.0"
}
