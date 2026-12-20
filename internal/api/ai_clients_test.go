package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestAIClientsScanRedactsPathsAndKeepsLaunchRefused(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROXYCTL_TEST_FAKE_BROWSER", "1")
	t.Setenv("PROXYCTL_BROWSER_PATH", exe)

	dir := t.TempDir()
	desktop := filepath.Join(dir, "hidden-claude-desktop", "Claude.exe")
	code := filepath.Join(dir, "hidden-claude-code", "claude.exe")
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

	cfgRoot, stateRoot, chainID := setupProfilesTestEnv(t)
	srv := NewServer(":0")
	profID := createAITestProfile(t, srv, chainID, 0, map[string]any{"enabled": true, "timeout_sec": 10})

	disk, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	prof, _, ok := disk.FindProfile(profID)
	if !ok {
		t.Fatal("profile missing")
	}

	desktopBody, _ := json.Marshal(map[string]any{
		"name": "工作主账号", "platform": "claude", "profile_id": profID, "launch_method": "claude_desktop",
	})
	recDesktop := httptest.NewRecorder()
	srv.mux.ServeHTTP(recDesktop, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", bytes.NewReader(desktopBody)))
	if recDesktop.Code != http.StatusOK {
		t.Fatalf("create desktop account: %d %s", recDesktop.Code, recDesktop.Body.String())
	}
	var desktopAcct struct {
		Account struct {
			ID          string `json:"id"`
			LaunchReady bool   `json:"launch_ready"`
		} `json:"account"`
	}
	if err := json.Unmarshal(recDesktop.Body.Bytes(), &desktopAcct); err != nil {
		t.Fatal(err)
	}

	codeBody, _ := json.Marshal(map[string]any{
		"name": "编程助手", "platform": "claude", "profile_id": profID, "launch_method": "claude_code",
	})
	recCode := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCode, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", bytes.NewReader(codeBody)))
	if recCode.Code != http.StatusOK {
		t.Fatalf("create code account: %d %s", recCode.Code, recCode.Body.String())
	}
	var codeAcct struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	if err := json.Unmarshal(recCode.Body.Bytes(), &codeAcct); err != nil {
		t.Fatal(err)
	}

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		path := "/api/ai-accounts/clients"
		if method == http.MethodPost {
			path = "/api/ai-accounts/clients/scan"
		}
		rec := httptest.NewRecorder()
		srv.mux.ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewReader([]byte("{}"))))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		assertAIAccountAPINoSecretsOrPaths(t, body, cfgRoot, stateRoot, prof.Auth.Password, prof.Auth.Username)
		for _, leak := range []string{desktop, code, dir, filepath.ToSlash(dir), "hidden-claude-desktop", "hidden-claude-code", exe} {
			if leak != "" && strings.Contains(body, leak) {
				t.Fatalf("security violation: client scan leaked %q in %s", leak, body)
			}
		}
		var payload struct {
			Clients []struct {
				ID             string   `json:"id"`
				Detected       bool     `json:"detected"`
				LaunchAllowed  bool     `json:"launch_allowed"`
				LinkedAccounts []string `json:"linked_accounts"`
			} `json:"clients"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if len(payload.Clients) != 3 {
			t.Fatalf("expected 3 clients, got %d %s", len(payload.Clients), body)
		}
		foundDesktop, foundCode := false, false
		for _, c := range payload.Clients {
			switch c.ID {
			case "claude_desktop":
				foundDesktop = true
				if !c.Detected {
					t.Fatal("Claude Desktop override should be detected")
				}
				if c.LaunchAllowed {
					t.Fatal("detected Claude Desktop must not become launchable")
				}
				if len(c.LinkedAccounts) != 1 || c.LinkedAccounts[0] != "工作主账号" {
					t.Fatalf("linked desktop accounts = %#v", c.LinkedAccounts)
				}
			case "claude_code":
				foundCode = true
				if !c.Detected {
					t.Fatal("Claude Code override should be detected")
				}
				if c.LaunchAllowed {
					t.Fatal("detected Claude Code must not become launchable")
				}
			}
		}
		if !foundDesktop || !foundCode {
			t.Fatalf("scan missing Claude clients: %s", body)
		}
	}

	if desktopAcct.Account.LaunchReady {
		t.Fatal("claude desktop must not be launch ready")
	}
	srv.profiles.coreAliveCheck = func(env) bool { return true }
	recDesktopLaunch := httptest.NewRecorder()
	srv.mux.ServeHTTP(recDesktopLaunch, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+desktopAcct.Account.ID+"/launch", bytes.NewReader([]byte("{}"))))
	if recDesktopLaunch.Code != http.StatusConflict {
		t.Fatalf("detected Claude Desktop must still refuse launch, got %d %s", recDesktopLaunch.Code, recDesktopLaunch.Body.String())
	}
	assertAIAccountAPINoSecretsOrPaths(t, recDesktopLaunch.Body.String(), cfgRoot, stateRoot, prof.Auth.Password, prof.Auth.Username)

	recCodeLaunch := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCodeLaunch, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+codeAcct.Account.ID+"/launch", bytes.NewReader([]byte("{}"))))
	if recCodeLaunch.Code != http.StatusConflict {
		t.Fatalf("detected Claude Code must still refuse launch, got %d %s", recCodeLaunch.Code, recCodeLaunch.Body.String())
	}
	assertAIAccountAPINoSecretsOrPaths(t, recCodeLaunch.Body.String(), cfgRoot, stateRoot, prof.Auth.Password, prof.Auth.Username)
}
