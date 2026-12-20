package clientscan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanDetectsOverridesWithoutReturningPaths(t *testing.T) {
	dir := t.TempDir()
	desktop := filepath.Join(dir, "secret-desktop-install", "Claude.exe")
	code := filepath.Join(dir, "secret-code-install", "claude.exe")
	if err := os.MkdirAll(filepath.Dir(desktop), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(code), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(desktop, []byte("fake"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(code, []byte("fake"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROXYCTL_CLAUDE_DESKTOP_PATH", desktop)
	t.Setenv("PROXYCTL_CLAUDE_CODE_PATH", code)

	clients := Scan()
	if len(clients) != 3 {
		t.Fatalf("expected 3 clients, got %d", len(clients))
	}
	byID := map[string]Client{}
	for _, c := range clients {
		byID[c.ID] = c
		if c.ID != ClientIsolatedBrowser && c.LaunchAllowed {
			t.Fatalf("%s must not allow per-account launch", c.ID)
		}
	}
	if !byID[ClientClaudeDesktop].Detected {
		t.Fatal("expected Claude Desktop to be detected from override")
	}
	if !byID[ClientClaudeCode].Detected {
		t.Fatal("expected Claude Code to be detected from override")
	}
	if byID[ClientClaudeDesktop].LaunchAllowed || byID[ClientClaudeCode].LaunchAllowed {
		t.Fatal("detected Claude clients must still refuse per-account launch")
	}

	raw, err := json.Marshal(clients)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, leak := range []string{desktop, code, dir, filepath.ToSlash(dir), "secret-desktop-install", "secret-code-install"} {
		if strings.Contains(body, leak) {
			t.Fatalf("scan leaked local path %q in %s", leak, body)
		}
	}
	lower := strings.ToLower(body)
	for _, key := range []string{`"password"`, `"token"`, `"email"`, `"path"`, `"install_path"`} {
		if strings.Contains(lower, key) {
			t.Fatalf("scan exposed forbidden field %s in %s", key, body)
		}
	}
}

func TestScanMissingOverridesStayUnlaunchable(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing-claude.exe")
	t.Setenv("PROXYCTL_CLAUDE_DESKTOP_PATH", missing)
	t.Setenv("PROXYCTL_CLAUDE_CODE_PATH", missing)
	for _, c := range Scan() {
		if c.ID == ClientIsolatedBrowser {
			continue
		}
		if c.Detected {
			t.Fatalf("%s should be missing when override path does not exist", c.ID)
		}
		if c.LaunchAllowed {
			t.Fatalf("%s must not allow launch when missing", c.ID)
		}
	}
}
