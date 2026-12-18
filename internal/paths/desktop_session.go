package paths

import "path/filepath"

// DesktopSessionPath stores desktop-only launch preferences (state dir).
func DesktopSessionPath(stateRoot string) string {
	return filepath.Join(stateRoot, "desktop-session.json")
}