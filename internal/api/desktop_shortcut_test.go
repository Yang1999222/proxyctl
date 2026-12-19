package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/testsandbox"
)

func TestDesktopShortcutWindowsFlag(t *testing.T) {
	s := NewInProcessServer().Handler()
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/desktop/shortcut", nil))
	if w.Code != 200 {
		t.Fatalf("GET: %d %s", w.Code, w.Body)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control=%q", cc)
	}
	var out map[string]any
	if json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatalf("json: %s", w.Body)
	}
	if runtime.GOOS != "windows" {
		if out["windows"] != false || len(out) != 1 {
			t.Fatalf("non-windows: %s", w.Body)
		}
		return
	}
	if out["windows"] != true {
		t.Fatalf("windows: %s", w.Body)
	}
	for _, leak := range []string{`:\\`, `/Users/`, os.Getenv("USERPROFILE"), os.Getenv("APPDATA")} {
		if leak != "" && strings.Contains(w.Body.String(), leak) {
			t.Fatalf("response leaked a path: %s", w.Body)
		}
	}
}

func TestDesktopShortcutRejectsPathOverride(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows shortcut API")
	}
	_, _, _ = testsandbox.Setenv(t)
	s := NewInProcessServer().Handler()
	body := `{"target":"C:\\Windows\\System32\\cmd.exe","path":"C:\\Temp\\evil.lnk"}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/desktop/shortcut", strings.NewReader(body))
	s.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("override POST: %d %s", w.Code, w.Body)
	}
	if strings.Contains(strings.ToLower(w.Body.String()), "cmd.exe") {
		t.Fatalf("error echoed override path: %s", w.Body)
	}
	w = httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/desktop/shortcut", nil))
	var out map[string]any
	if json.Unmarshal(w.Body.Bytes(), &out) != nil || out["present"] == true {
		t.Fatalf("override must not create a shortcut: %s", w.Body)
	}
}

func TestDesktopShortcutCreateAndRemove(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows shortcut API")
	}
	_, _, _ = testsandbox.Setenv(t)
	s := NewInProcessServer().Handler()

	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/desktop/shortcut", nil))
	var before map[string]any
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &before) != nil {
		t.Fatalf("GET before: %d %s", w.Code, w.Body)
	}

	w = httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/desktop/shortcut", strings.NewReader(`{}`)))
	if w.Code != 200 {
		t.Fatalf("POST: %d %s", w.Code, w.Body)
	}
	var created map[string]any
	if json.Unmarshal(w.Body.Bytes(), &created) != nil || created["owned"] != true {
		t.Fatalf("created: %s", w.Body)
	}
	programs := filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs", "proxyctl", "proxyctl.lnk")
	if _, err := os.Stat(programs); err != nil {
		t.Fatalf("shortcut missing in sandbox start menu: %v", err)
	}

	w = httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/desktop/shortcut", nil))
	if w.Code != 200 {
		t.Fatalf("DELETE: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(programs); !os.IsNotExist(err) {
		t.Fatal("owned shortcut remained after DELETE")
	}
}
