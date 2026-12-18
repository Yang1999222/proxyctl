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

func TestAPIStartRefusesMismatchedCoreWithHint(t *testing.T) {
	_, stateRoot, _ := setupProfilesTestEnv(t)
	dir := t.TempDir()
	marker := filepath.Join(dir, "executed")
	name, body := "mihomo", []byte("#!/bin/sh\necho x > '"+marker+"'\n")
	if runtime.GOOS == "windows" {
		name, body = "mihomo.exe", []byte("not the pinned core")
	}
	pathDir := filepath.Join(dir, "pathbin")
	if err := os.MkdirAll(pathDir, 0o700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(pathDir, name)
	if err := os.WriteFile(bin, body, 0o755); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, "core.lock")
	content := fmt.Sprintf(`{"name":"mihomo","version":"v9.9.9","platform":"%s-%s","sha256":"%x"}`,
		runtime.GOOS, runtime.GOARCH, sha256.Sum256([]byte("the pinned core")))
	if err := os.WriteFile(lock, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROXYCTL_CORE", "")
	t.Setenv("PROXYCTL_CORE_LOCK", lock)
	t.Setenv("PATH", pathDir)

	srv := NewInProcessServer().Handler()
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/start", strings.NewReader("{}")))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("start with mismatched core: %d %s", rec.Code, rec.Body)
	}
	var out map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	msg := out["error"]
	for _, want := range []string{"v9.9.9", "PATH", bin, "proxyctl core verify", "已拒绝启动"} {
		if !strings.Contains(msg, want) {
			t.Errorf("start error missing %q:\n%s", want, msg)
		}
	}
	if strings.Contains(rec.Body.String(), "global_secret_password") {
		t.Fatal("start error leaked store credentials")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("mismatched core was executed")
	}
	if _, err := os.Stat(paths.PidPath(stateRoot)); err == nil {
		t.Fatal("mismatched core left a pid file")
	}
}
