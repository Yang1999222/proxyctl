package api

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/paths"
)

func TestWindowsSetup(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PROXYCTL_HOME", dir)
	t.Setenv("PROXYCTL_STATE", t.TempDir())
	t.Setenv("PROXYCTL_DATA", t.TempDir())
	bin, lock := filepath.Join(dir, "stub.exe"), filepath.Join(dir, "core.lock")
	t.Setenv("PROXYCTL_CORE", bin)
	t.Setenv("PROXYCTL_CORE_LOCK", lock)
	payload := []byte("not an executable")
	if err := os.WriteFile(bin, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewInProcessServer().Handler()
	check := func(want string, missing bool) {
		t.Helper()
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/desktop/setup", nil))
		var out map[string]any
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out) != 3 ||
			out["core"] != want || out["windows"] != true || out["needs_init"] != missing {
			t.Fatalf("unexpected setup: %d %s", w.Code, w.Body)
		}
	}
	check("invalid", true)
	pin := func(platform string) {
		content := fmt.Sprintf(`{"version":"v1","platform":"%s","sha256":"%x"}`, platform, sha256.Sum256(payload))
		if err := os.WriteFile(lock, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pin("linux-amd64")
	check("invalid", true)
	pin("windows-" + runtime.GOARCH)
	check("verified", true)
	initStore := func(code int) {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/init", strings.NewReader(`{"auto_port":true}`)))
		if w.Code != code {
			t.Fatalf("init: %d %s", w.Code, w.Body)
		}
	}
	initStore(200)
	check("verified", false)
	before, err := os.ReadFile(paths.StorePath(dir))
	if err != nil {
		t.Fatal(err)
	}
	initStore(409)
	after, err := os.ReadFile(paths.StorePath(dir))
	if err != nil || string(after) != string(before) {
		t.Fatal("overwrote existing settings")
	}
	if err := os.WriteFile(bin, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	check("invalid", false)
}

func TestEnsureStoreOnDesktopLaunch(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PROXYCTL_HOME", dir)
	t.Setenv("PROXYCTL_STATE", t.TempDir())
	t.Setenv("PROXYCTL_DATA", t.TempDir())
	if err := EnsureStoreOnDesktopLaunch(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(paths.StorePath(dir)); err != nil {
		t.Fatalf("missing store: %v", err)
	}
	before, err := os.ReadFile(paths.StorePath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureStoreOnDesktopLaunch(); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(paths.StorePath(dir))
	if err != nil || string(after) != string(before) {
		t.Fatal("second run overwrote store")
	}
}
