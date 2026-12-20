//go:build windows

package clientscan

func claudeDesktopCandidates() []string {
	return []string{
		joinEnv("LocalAppData", "AnthropicClaude", "claude.exe"),
		joinEnv("LocalAppData", "AnthropicClaude", "Claude.exe"),
		joinEnv("LocalAppData", "Programs", "claude", "Claude.exe"),
		joinEnv("LocalAppData", "Programs", "Claude", "Claude.exe"),
		joinEnv("LocalAppData", "Claude", "Claude.exe"),
		joinEnv("ProgramFiles", "Claude", "Claude.exe"),
		joinEnv("ProgramFiles(x86)", "Claude", "Claude.exe"),
	}
}

func claudeCodeCandidates() []string {
	return []string{
		joinHome(".local", "bin", "claude.exe"),
		joinHome(".local", "bin", "claude.cmd"),
		joinEnv("LocalAppData", "claude", "claude.exe"),
		joinEnv("AppData", "npm", "claude.cmd"),
		joinEnv("AppData", "npm", "claude.exe"),
	}
}
