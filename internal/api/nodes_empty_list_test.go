package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

// Empty node lists must be JSON [] (not null). The nodes page calls forEach on
// the payload; null blanks the whole desktop window.
func TestHandleNodesEmptyListIsJSONArray(t *testing.T) {
	dir := t.TempDir()
	cfgRoot := filepath.Join(dir, "config")
	stateRoot := filepath.Join(dir, "state")
	t.Setenv("PROXYCTL_HOME", cfgRoot)
	t.Setenv("PROXYCTL_STATE", stateRoot)
	t.Setenv("PROXYCTL_DATA", filepath.Join(dir, "data"))
	if err := paths.EnsureDirs(cfgRoot, stateRoot); err != nil {
		t.Fatal(err)
	}
	st := store.NewEmpty()
	st.Port = store.DefaultPort
	st.Auth = store.Auth{Username: "localproxy", Password: "localpass"}
	if err := st.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), 0); err != nil {
		t.Fatal(err)
	}

	assertNodesJSONArray(t, "/api/nodes", 0)
	assertNodesJSONArray(t, "/api/nodes?source=missing", 0)
}

func TestHandleNodesSourceWithNoNodesIsJSONArray(t *testing.T) {
	dir := t.TempDir()
	cfgRoot := filepath.Join(dir, "config")
	stateRoot := filepath.Join(dir, "state")
	t.Setenv("PROXYCTL_HOME", cfgRoot)
	t.Setenv("PROXYCTL_STATE", stateRoot)
	t.Setenv("PROXYCTL_DATA", filepath.Join(dir, "data"))
	if err := paths.EnsureDirs(cfgRoot, stateRoot); err != nil {
		t.Fatal(err)
	}
	st := store.NewEmpty()
	st.Port = store.DefaultPort
	st.Auth = store.Auth{Username: "localproxy", Password: "localpass"}
	st.Sources = []store.Source{{
		ID: "s_empty", Name: "empty-src", Kind: store.SourceKindFile, Nodes: nil,
	}}
	if err := st.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), 0); err != nil {
		t.Fatal(err)
	}

	assertNodesJSONArray(t, "/api/nodes", 0)
	assertNodesJSONArray(t, "/api/nodes?source=s_empty", 0)
}

func assertNodesJSONArray(t *testing.T, path string, wantLen int) {
	t.Helper()
	srv := NewInProcessServer()
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s status=%d body=%s", path, rec.Code, rec.Body.String())
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	nodes, ok := raw["nodes"]
	if !ok {
		t.Fatalf("%s missing nodes field: %s", path, rec.Body.String())
	}
	if string(nodes) == "null" {
		t.Fatalf("%s encoded empty node list as null: %s", path, rec.Body.String())
	}
	var list []json.RawMessage
	if err := json.Unmarshal(nodes, &list); err != nil {
		t.Fatalf("%s nodes is not an array: %s", path, rec.Body.String())
	}
	if list == nil {
		t.Fatalf("%s nodes decoded as nil slice", path)
	}
	if len(list) != wantLen {
		t.Fatalf("%s want %d items, got %d: %s", path, wantLen, len(list), rec.Body.String())
	}
}
