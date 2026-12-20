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
	"sync/atomic"
	"testing"
	"time"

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

func installMismatchedPATHCore(t *testing.T) (bin, marker, lock string) {
	t.Helper()
	dir := t.TempDir()
	marker = filepath.Join(dir, "executed")
	name, body := "mihomo", []byte("#!/bin/sh\necho x > '"+marker+"'\n")
	if runtime.GOOS == "windows" {
		name, body = "mihomo.exe", []byte("not the pinned core")
	}
	pathDir := filepath.Join(dir, "pathbin")
	if err := os.MkdirAll(pathDir, 0o700); err != nil {
		t.Fatal(err)
	}
	bin = filepath.Join(pathDir, name)
	if err := os.WriteFile(bin, body, 0o755); err != nil {
		t.Fatal(err)
	}
	lock = filepath.Join(dir, "core.lock")
	content := fmt.Sprintf(`{"name":"mihomo","version":"v9.9.9","platform":"%s-%s","sha256":"%x"}`,
		runtime.GOOS, runtime.GOARCH, sha256.Sum256([]byte("the pinned core")))
	if err := os.WriteFile(lock, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROXYCTL_CORE", "")
	t.Setenv("PROXYCTL_CORE_LOCK", lock)
	t.Setenv("PATH", pathDir)
	return bin, marker, lock
}

func TestAPIApplyRefusesMismatchedCoreWithoutExecuting(t *testing.T) {
	_, stateRoot, _ := setupProfilesTestEnv(t)
	_, marker, _ := installMismatchedPATHCore(t)
	oldYAML := []byte("mixed-port: 1\nrules:\n  - MATCH,REJECT\n")
	if err := os.WriteFile(paths.ConfigYAML(stateRoot), oldYAML, 0o600); err != nil {
		t.Fatal(err)
	}

	srv := NewInProcessServer().Handler()
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/apply", strings.NewReader("{}")))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("apply with mismatched core: %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), "核心与 core.lock 不符") {
		t.Fatalf("apply error missing sha256 mismatch:\n%s", rec.Body)
	}
	if strings.Contains(rec.Body.String(), "global_secret_password") {
		t.Fatal("apply error leaked store credentials")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("mismatched core was executed during apply")
	}
	got, err := os.ReadFile(paths.ConfigYAML(stateRoot))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(oldYAML) {
		t.Fatal("mismatched apply rewrote runtime config")
	}
}

func TestAPIApplyReloadRefusesMismatchedCore(t *testing.T) {
	_, stateRoot, _ := setupProfilesTestEnv(t)
	if runtime.GOOS == "windows" {
		t.Setenv("PROXYCTL_CONTROLLER_PIPE", fmt.Sprintf(`\\.\pipe\proxyctl-test-reload-%d-%d`, os.Getpid(), time.Now().UnixNano()))
	}
	_, marker, _ := installMismatchedPATHCore(t)
	oldYAML := []byte("mixed-port: 1\nrules:\n  - MATCH,REJECT\n")
	if err := os.WriteFile(paths.ConfigYAML(stateRoot), oldYAML, 0o600); err != nil {
		t.Fatal(err)
	}

	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	var reloads atomic.Int64
	ln := listenFakeController(t, e.sock)
	mux := http.NewServeMux()
	mux.HandleFunc("/version", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"test"}`))
	})
	mux.HandleFunc("/configs", func(w http.ResponseWriter, _ *http.Request) {
		reloads.Add(1)
		w.WriteHeader(http.StatusNoContent)
	})
	srvHTTP := &http.Server{Handler: mux}
	go func() { _ = srvHTTP.Serve(ln) }()
	t.Cleanup(func() { _ = srvHTTP.Close() })

	deadline := time.Now().Add(2 * time.Second)
	for {
		recReady := httptest.NewRecorder()
		NewInProcessServer().Handler().ServeHTTP(recReady, httptest.NewRequest(http.MethodGet, "/api/status", nil))
		if recReady.Code == http.StatusOK && strings.Contains(recReady.Body.String(), `"controller_alive":true`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("fake controller did not become ready: %s", recReady.Body.String())
		}
		time.Sleep(20 * time.Millisecond)
	}

	rec := httptest.NewRecorder()
	NewInProcessServer().Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/apply", strings.NewReader("{}")))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("reload apply with mismatched core: %d %s", rec.Code, rec.Body)
	}
	if reloads.Load() != 0 {
		t.Fatal("mismatched core was used for hot reload")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("mismatched core was executed during reload apply")
	}
	got, err := os.ReadFile(paths.ConfigYAML(stateRoot))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(oldYAML) {
		t.Fatal("mismatched reload rewrote runtime config")
	}
}

func TestAPIApplyDoesNotFallBackToUnverifiedPATHCore(t *testing.T) {
	_, stateRoot, _ := setupProfilesTestEnv(t)
	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	dataMarker := filepath.Join(dir, "data-executed")
	pathMarker := filepath.Join(dir, "path-executed")
	name := "mihomo"
	dataBody := []byte("#!/bin/sh\necho x > '" + dataMarker + "'\n")
	pathBody := []byte("#!/bin/sh\necho x > '" + pathMarker + "'\n")
	if runtime.GOOS == "windows" {
		name = "mihomo.exe"
		dataBody, pathBody = []byte("mismatched data core"), []byte("mismatched path core")
	}
	dataBin := paths.DefaultCore(e.dataRoot)
	if err := os.MkdirAll(filepath.Dir(dataBin), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dataBin, dataBody, 0o755); err != nil {
		t.Fatal(err)
	}
	pathDir := filepath.Join(dir, "pathbin")
	if err := os.MkdirAll(pathDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pathDir, name), pathBody, 0o755); err != nil {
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

	oldYAML := []byte("mixed-port: 1\nrules:\n  - MATCH,REJECT\n")
	if err := os.WriteFile(paths.ConfigYAML(stateRoot), oldYAML, 0o600); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	NewInProcessServer().Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/apply", strings.NewReader("{}")))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("apply with mismatched data-dir core: %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(dataMarker); err == nil {
		t.Fatal("mismatched data-dir core was executed")
	}
	if _, err := os.Stat(pathMarker); err == nil {
		t.Fatal("apply fell back to an unverified PATH core")
	}
}
