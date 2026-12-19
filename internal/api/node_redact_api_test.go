package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

// Reverse security: node config usernames must not appear in list/status APIs (passwords already masked).
func TestStatusSourcesNodesNeverLeakNodeUsername(t *testing.T) {
	const secretUser = "node-user-must-not-appear-in-api"
	const secretPass = "node-pass-must-not-appear-in-api"

	dir := t.TempDir()
	t.Setenv("PROXYCTL_HOME", filepath.Join(dir, "config"))
	t.Setenv("PROXYCTL_STATE", filepath.Join(dir, "state"))
	t.Cleanup(func() {
		_ = os.Unsetenv("PROXYCTL_HOME")
		_ = os.Unsetenv("PROXYCTL_STATE")
	})
	cfg, err := paths.ConfigRoot()
	if err != nil {
		t.Fatal(err)
	}
	stRoot, err := paths.StateRoot()
	if err != nil {
		t.Fatal(err)
	}
	if err := paths.EnsureDirs(cfg, stRoot); err != nil {
		t.Fatal(err)
	}
	storePath := paths.StorePath(cfg)
	lockPath := paths.LockPath(cfg)

	node := store.Node{
		ID: "n_redact", Name: "hk-vmess", Type: "vmess",
		Config: map[string]any{
			"server": "203.0.113.10", "port": 443,
			"username": secretUser, "password": secretPass,
		},
	}
	st := store.Store{
		Version: store.Version, Revision: 1, Port: store.DefaultPort,
		Auth:     store.Auth{Username: "localproxy", Password: "localpass"},
		Selected: node.ID,
		Sources: []store.Source{{
			ID: "s1", Name: "test-sub", Kind: store.SourceKindFile, Nodes: []store.Node{node},
		}},
	}
	if err := st.Save(storePath, lockPath, 0); err != nil {
		t.Fatal(err)
	}

	srv := NewInProcessServer()
	endpoints := []string{"/api/status", "/api/sources", "/api/nodes"}
	for _, ep := range endpoints {
		rec := httptest.NewRecorder()
		srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, ep, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", ep, rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		for _, leak := range []string{secretUser, secretPass, "localproxy", "localpass"} {
			if strings.Contains(body, leak) {
				t.Fatalf("security violation: %s leaked credential %q: %s", ep, leak, body)
			}
		}
	}

	// Explicit copy-proxy for the local mixed port may still return plaintext local auth.
	recProxy := httptest.NewRecorder()
	srv.mux.ServeHTTP(recProxy, httptest.NewRequest(http.MethodPost, "/api/proxy-url", nil))
	if recProxy.Code != http.StatusOK {
		t.Fatalf("proxy-url status=%d body=%s", recProxy.Code, recProxy.Body.String())
	}
	if !strings.Contains(recProxy.Body.String(), "localproxy") {
		t.Fatalf("POST /api/proxy-url should return plaintext local proxy creds, got: %s", recProxy.Body.String())
	}
	if strings.Contains(recProxy.Body.String(), secretUser) {
		t.Fatal("proxy-url must not return upstream node username")
	}
}
