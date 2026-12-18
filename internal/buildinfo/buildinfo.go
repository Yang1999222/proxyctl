// Package buildinfo holds desktop app build metadata (set via -ldflags on release builds).
package buildinfo

import "runtime"

// AppVersion is the proxyctl desktop bundle version (wails.json productVersion).
var AppVersion = "0.0.0-dev"

// GOOS/GOARCH at runtime identify installable asset selection in update manifests.
func Platform() (goos, goarch string) {
	return runtime.GOOS, runtime.GOARCH
}