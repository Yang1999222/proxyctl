package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestNodeUnlockPutGet(t *testing.T) {
	dir := t.TempDir()
	_ = os.Setenv("PROXYCTL_HOME", filepath.Join(dir, "config"))
	_ = os.Setenv("PROXYCTL_STATE", filepath.Join(dir, "state"))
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

	st := store.Store{
		Version: store.Version,
		Revision: 1,
		Port:    store.DefaultPort,
		Auth:    store.Auth{Username: "u", Password: "p"},
		Sources: []store.Source{{ID: "s1", Name: "s1", Kind: store.SourceKindFile, Nodes: []store.Node{
			{ID: "n_test", Name: "hk", Type: "ss", Config: map[string]any{"server": "1.2.3.4", "port": 443}},
		}}},
	}
	if err := st.Save(storePath, lockPath, 0); err != nil {
		t.Fatal(err)
	}

	srv := NewServer(":0")
	body, _ := json.Marshal(map[string]any{
		"unlock": map[string]any{"netflix": map[string]any{"status": "unlocked", "region": "US"}},
	})
	req := httptest.NewRequest(http.MethodPut, "/api/nodes/n_test/unlock", bytes.NewReader(body))
	req.SetPathValue("id", "n_test")
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put status=%d body=%s", rec.Code, rec.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/nodes/n_test/unlock", nil)
	req2.SetPathValue("id", "n_test")
	rec2 := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("get status=%d", rec2.Code)
	}
	var out struct {
		Unlock map[string]store.UnlockEntry `json:"unlock"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Unlock["netflix"].Status != "unlocked" || out.Unlock["netflix"].Region != "US" {
		t.Fatalf("unlock=%+v", out.Unlock)
	}
}