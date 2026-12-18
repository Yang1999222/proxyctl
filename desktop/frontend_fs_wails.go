//go:build wails

package desktop

import "io/fs"

// FrontendRootFS serves files from embedded ui/desktop build (dist root).
func FrontendRootFS() (fs.FS, error) {
	return fs.Sub(FrontendAssets, "frontend/dist")
}