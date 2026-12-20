//go:build !windows

package clientscan

func claudeDesktopCandidates() []string {
	return []string{
		"/Applications/Claude.app",
		joinHome("Applications", "Claude.app"),
		joinHome(".local", "share", "applications", "claude-desktop.desktop"),
		"/usr/bin/claude-desktop",
		"/usr/local/bin/claude-desktop",
	}
}

func claudeCodeCandidates() []string {
	return []string{
		joinHome(".local", "bin", "claude"),
		joinHome(".npm-global", "bin", "claude"),
		"/usr/local/bin/claude",
		"/opt/homebrew/bin/claude",
	}
}
