package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAPIIgnoresRequestedCorePathReverse(t *testing.T) {
	setupProfilesTestEnv(t)
	dir := t.TempDir()
	marker := filepath.Join(dir, "executed")
	var evil string
	if runtime.GOOS == "windows" {
		evil = filepath.Join(dir, "evil.bat")
		if err := os.WriteFile(evil, []byte("@echo x > \""+marker+"\"\r\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	} else {
		evil = filepath.Join(dir, "evil.sh")
		if err := os.WriteFile(evil, []byte("#!/bin/sh\necho x > '"+marker+"'\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PROXYCTL_CORE", "")
	t.Setenv("PATH", t.TempDir())

	srv := NewServer(":0")
	body, _ := json.Marshal(map[string]string{"core": evil})
	for _, path := range []string{"/api/apply", "/api/start", "/api/stop"} {
		rec := httptest.NewRecorder()
		srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body)))
		if _, err := os.Stat(marker); err == nil {
			t.Fatalf("%s executed the core path supplied in the request body (status %d)", path, rec.Code)
		}
		if path == "/api/apply" && rec.Code != http.StatusOK {
			t.Fatalf("apply must reach core resolution for this test to be meaningful: %d %s", rec.Code, rec.Body.String())
		}
	}
}
