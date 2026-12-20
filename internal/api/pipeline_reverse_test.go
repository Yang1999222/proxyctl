package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/compiler"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/pipeline"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestApplyRejectsRedlineViolatingCompileAndKeepsOldConfig(t *testing.T) {
	_, stateRoot, _ := setupProfilesTestEnv(t)
	t.Setenv("PROXYCTL_CORE", "")
	t.Setenv("PATH", t.TempDir())
	oldYAML := []byte("mixed-port: 1\nrules:\n  - MATCH,REJECT\n")
	if err := os.WriteFile(paths.ConfigYAML(stateRoot), oldYAML, 0o600); err != nil {
		t.Fatal(err)
	}

	restore := pipeline.SetCompileHookForTest(func(store.Store, compiler.Options) ([]byte, error) {
		return []byte(`
mixed-port: 17890
bind-address: 127.0.0.1
allow-lan: true
authentication:
  - "u:p"
skip-auth-prefixes: []
external-controller: ""
external-controller-unix: mihomo.sock
external-ui: ""
mode: rule
rules:
  - MATCH,DIRECT
`), nil
	})
	t.Cleanup(restore)

	var reloads atomic.Int64
	startApplyFakeController(t, &reloads, false)

	rec := httptest.NewRecorder()
	NewInProcessServer().Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/apply", strings.NewReader("{}")))
	if rec.Code == http.StatusOK {
		t.Fatalf("redline-violating apply succeeded: %s", rec.Body)
	}
	if reloads.Load() != 0 {
		t.Fatal("redline-violating config was hot-reloaded")
	}
	got, err := os.ReadFile(paths.ConfigYAML(stateRoot))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(oldYAML) {
		t.Fatalf("old runtime config was replaced:\n%s", got)
	}
}

func TestStartRecompilesIntentInsteadOfBootingLeftoverYAML(t *testing.T) {
	_, stateRoot, _ := setupProfilesTestEnv(t)
	t.Setenv("PROXYCTL_CORE", "")
	t.Setenv("PATH", t.TempDir())
	leftover := []byte("allow-lan: true\nrules:\n  - MATCH,DIRECT\n")
	if err := os.WriteFile(paths.ConfigYAML(stateRoot), leftover, 0o600); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	NewInProcessServer().Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/start", strings.NewReader("{}")))
	if rec.Code == http.StatusOK {
		t.Fatal("start succeeded without a core")
	}
	got, err := os.ReadFile(paths.ConfigYAML(stateRoot))
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if strings.Contains(text, "MATCH,DIRECT") || strings.Contains(text, "allow-lan: true") {
		t.Fatalf("start left hand-edited redline YAML in place:\n%s", text)
	}
	if !strings.Contains(text, "MATCH,") {
		t.Fatalf("start did not recompile intent YAML:\n%s", text)
	}
	if _, err := os.Stat(paths.PidPath(stateRoot)); err == nil {
		t.Fatal("hand-edited leftover YAML was started")
	}
}

func TestApplyReloadFailureRollsBackRuntimeYAML(t *testing.T) {
	_, stateRoot, _ := setupProfilesTestEnv(t)
	t.Setenv("PROXYCTL_CORE", "")
	t.Setenv("PATH", t.TempDir())

	srv := NewInProcessServer().Handler()
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/apply", strings.NewReader("{}")))
	if rec.Code != http.StatusOK {
		t.Fatalf("seed apply: %d %s", rec.Code, rec.Body)
	}
	before, err := os.ReadFile(paths.ConfigYAML(stateRoot))
	if err != nil {
		t.Fatal(err)
	}

	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	st, err := e.loadStore()
	if err != nil {
		t.Fatal(err)
	}
	st.Diagnostics.DNSPolicy = store.DNSPolicyCloudflare
	if err := st.Save(e.storePath, e.lockPath, st.Revision); err != nil {
		t.Fatal(err)
	}

	var reloads atomic.Int64
	startApplyFakeController(t, &reloads, true)

	rec = httptest.NewRecorder()
	NewInProcessServer().Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/apply", strings.NewReader("{}")))
	if rec.Code == http.StatusOK {
		t.Fatalf("reload failure reported success: %s", rec.Body)
	}
	if reloads.Load() == 0 {
		t.Fatal("reload was not attempted")
	}
	after, err := os.ReadFile(paths.ConfigYAML(stateRoot))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("failed reload did not restore previous YAML\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func startApplyFakeController(t *testing.T, reloads *atomic.Int64, reject bool) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Setenv("PROXYCTL_CONTROLLER_PIPE", uniqueTestPipe(t))
	}
	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	ln := listenFakeController(t, e.sock)
	mux := http.NewServeMux()
	mux.HandleFunc("/version", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"test"}`))
	})
	mux.HandleFunc("/configs", func(w http.ResponseWriter, _ *http.Request) {
		reloads.Add(1)
		if reject {
			http.Error(w, "bad config", http.StatusBadRequest)
			return
		}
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
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("fake controller did not become ready: %s", recReady.Body.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func uniqueTestPipe(t *testing.T) string {
	t.Helper()
	name := strings.ReplaceAll(t.Name(), "/", "-")
	return `\\.\pipe\proxyctl-pipeline-` + name + `-` + strings.ReplaceAll(time.Now().Format("150405.000000000"), ".", "")
}
