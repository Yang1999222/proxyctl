package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

const editNodePass = "edit-node-pass-must-not-leak"

func setupSourceEditEnv(t *testing.T, src store.Source) {
	t.Helper()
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
	st.Sources = []store.Source{src}
	if err := st.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), 0); err != nil {
		t.Fatal(err)
	}
}

func putSourceEdit(t *testing.T, id string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/sources/"+id, bytes.NewReader(raw))
	NewInProcessServer().mux.ServeHTTP(rec, req)
	return rec
}

func loadEditStore(t *testing.T) store.Store {
	t.Helper()
	cfg, err := paths.ConfigRoot()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Load(paths.StorePath(cfg))
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func clashYAML(name, pass string) string {
	return "proxies:\n  - {name: " + name + ", type: ss, server: 203.0.113.10, port: 8388, cipher: aes-128-gcm, password: " + pass + "}\n"
}

func TestSourceEditRenameDoesNotFetch(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	setupSourceEditEnv(t, store.Source{
		ID: "s1", Name: "old", Kind: store.SourceKindURL, URL: srv.URL,
		FetchVia: store.FetchViaDirect, Interval: 3600,
		Nodes: []store.Node{{
			ID: "n1", Name: "keep", Type: "ss",
			Config: map[string]any{"server": "203.0.113.10", "port": 8388, "password": editNodePass},
		}},
	})

	rec := putSourceEdit(t, "s1", map[string]any{"name": "renamed"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if hits != 0 {
		t.Fatalf("rename fetched subscription %d times", hits)
	}
	st := loadEditStore(t)
	got, _, ok := st.FindSource("s1")
	if !ok || got.Name != "renamed" || got.URL != srv.URL || got.Interval != 3600 || len(got.Nodes) != 1 {
		t.Fatalf("store=%+v", got)
	}
	if strings.Contains(rec.Body.String(), editNodePass) {
		t.Fatalf("edit response leaked node password: %s", rec.Body.String())
	}
}

func TestSourceEditURLReplacesNodes(t *testing.T) {
	oldHits, newHits := 0, 0
	oldSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		oldHits++
		_, _ = w.Write([]byte(clashYAML("old-node", "old-pass")))
	}))
	defer oldSrv.Close()
	newSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		newHits++
		_, _ = w.Write([]byte(clashYAML("new-node", "new-pass-secret")))
	}))
	defer newSrv.Close()

	setupSourceEditEnv(t, store.Source{
		ID: "s1", Name: "sub", Kind: store.SourceKindURL, URL: oldSrv.URL,
		FetchVia: store.FetchViaDirect,
		Nodes: []store.Node{{
			ID: "n_old", Name: "old-node", Type: "ss",
			Config: map[string]any{"server": "203.0.113.10", "port": 8388, "password": "old-pass"},
		}},
	})

	rec := putSourceEdit(t, "s1", map[string]any{
		"name": "sub2", "url": newSrv.URL, "direct": true, "insecure_http": true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if oldHits != 0 || newHits != 1 {
		t.Fatalf("hits old=%d new=%d", oldHits, newHits)
	}
	st := loadEditStore(t)
	got, _, ok := st.FindSource("s1")
	if !ok || got.Name != "sub2" || got.URL != newSrv.URL || len(got.Nodes) != 1 || got.Nodes[0].Name != "new-node" {
		t.Fatalf("store=%+v", got)
	}
	if strings.Contains(rec.Body.String(), "new-pass-secret") {
		t.Fatalf("edit response leaked node password: %s", rec.Body.String())
	}
}

func TestSourceEditFailedFetchKeepsPrevious(t *testing.T) {
	hits := 0
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer bad.Close()

	const oldURL = "https://old.example/sub?token=keep-me"
	setupSourceEditEnv(t, store.Source{
		ID: "s1", Name: "sub", Kind: store.SourceKindURL, URL: oldURL,
		FetchVia: store.FetchViaDirect,
		Nodes: []store.Node{{
			ID: "n1", Name: "keep", Type: "ss",
			Config: map[string]any{"server": "203.0.113.10", "port": 8388, "password": editNodePass},
		}},
	})

	rec := putSourceEdit(t, "s1", map[string]any{
		"url": bad.URL, "direct": true, "insecure_http": true,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if hits != 1 {
		t.Fatalf("hits=%d want 1 (no retry)", hits)
	}
	st := loadEditStore(t)
	got, _, _ := st.FindSource("s1")
	if got.URL != oldURL || len(got.Nodes) != 1 || got.Nodes[0].ID != "n1" {
		t.Fatalf("failed edit mutated source: %+v", got)
	}
	if strings.Contains(rec.Body.String(), "keep-me") || strings.Contains(rec.Body.String(), oldURL) || strings.Contains(rec.Body.String(), bad.URL) {
		t.Fatalf("failed edit error leaked subscription URL: %s", rec.Body.String())
	}
}

func TestSourceEditRouteFailureDoesNotDirectFetch(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = w.Write([]byte(clashYAML("n", "p")))
	}))
	defer srv.Close()

	setupSourceEditEnv(t, store.Source{
		ID: "s1", Name: "sub", Kind: store.SourceKindURL, URL: "https://old.example/sub",
		FetchVia: store.FetchViaRoute,
		Nodes: []store.Node{{
			ID: "n1", Name: "keep", Type: "ss",
			Config: map[string]any{"server": "203.0.113.10", "port": 8388, "password": editNodePass},
		}},
	})

	rec := putSourceEdit(t, "s1", map[string]any{
		"url": srv.URL, "direct": false, "insecure_http": true,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if hits != 0 {
		t.Fatalf("route failure fell back to direct; hits=%d", hits)
	}
	st := loadEditStore(t)
	got, _, _ := st.FindSource("s1")
	if got.URL != "https://old.example/sub" || len(got.Nodes) != 1 {
		t.Fatalf("failed route edit mutated source: %+v", got)
	}
}

func TestSourceEditRejectsDuplicateNameAndFileURL(t *testing.T) {
	setupSourceEditEnv(t, store.Source{
		ID: "s1", Name: "file-src", Kind: store.SourceKindFile,
		Nodes: []store.Node{{ID: "n1", Name: "n", Type: "ss", Config: map[string]any{"password": editNodePass}}},
	})
	cfg, err := paths.ConfigRoot()
	if err != nil {
		t.Fatal(err)
	}
	st := loadEditStore(t)
	st.Sources = append(st.Sources, store.Source{ID: "s2", Name: "taken", Kind: store.SourceKindFile})
	if err := st.Save(paths.StorePath(cfg), paths.LockPath(cfg), st.Revision); err != nil {
		t.Fatal(err)
	}

	dup := putSourceEdit(t, "s1", map[string]any{"name": "taken"})
	if dup.Code != http.StatusBadRequest {
		t.Fatalf("duplicate status=%d body=%s", dup.Code, dup.Body.String())
	}
	fileURL := putSourceEdit(t, "s1", map[string]any{"url": "https://example.com/sub"})
	if fileURL.Code != http.StatusBadRequest {
		t.Fatalf("file url status=%d body=%s", fileURL.Code, fileURL.Body.String())
	}
	missing := putSourceEdit(t, "missing", map[string]any{"name": "x"})
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing status=%d body=%s", missing.Code, missing.Body.String())
	}
}

func TestSourceEditRenameFileSource(t *testing.T) {
	setupSourceEditEnv(t, store.Source{
		ID: "s1", Name: "pasted", Kind: store.SourceKindFile,
		Nodes: []store.Node{{ID: "n1", Name: "n", Type: "socks5"}},
	})
	rec := putSourceEdit(t, "s1", map[string]any{"name": "home-socks"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	got, _, _ := loadEditStore(t).FindSource("s1")
	if got.Name != "home-socks" || got.Kind != store.SourceKindFile || len(got.Nodes) != 1 {
		t.Fatalf("store=%+v", got)
	}
}
