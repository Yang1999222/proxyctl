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

const refreshSecret = "refresh-token-must-not-appear-in-api"

func setupSourcesEnv(t *testing.T, sources []store.Source) {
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
	st.Sources = sources
	if err := st.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), 0); err != nil {
		t.Fatal(err)
	}
}

func postJSON(t *testing.T, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	NewInProcessServer().mux.ServeHTTP(rec, req)
	return rec
}

func getSources(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	NewInProcessServer().mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/sources", nil))
	return rec
}

func TestSourcesRefreshAllRouteFailureDoesNotDirectFetch(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = w.Write([]byte(clashYAML("n", "p")))
	}))
	defer srv.Close()

	setupSourcesEnv(t, []store.Source{{
		ID: "s1", Name: "route-sub", Kind: store.SourceKindURL,
		URL:      srv.URL + "/subscribe?token=" + refreshSecret,
		FetchVia: store.FetchViaRoute,
		Nodes: []store.Node{{
			ID: "n1", Name: "keep", Type: "ss",
			Config: map[string]any{"server": "203.0.113.10", "port": 8388, "password": editNodePass},
		}},
	}})

	rec := postJSON(t, "/api/sources/refresh-all", `{"direct":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if hits != 0 {
		t.Fatalf("refresh-all fell back to direct; hits=%d", hits)
	}
	if strings.Contains(rec.Body.String(), refreshSecret) || strings.Contains(rec.Body.String(), srv.URL) {
		t.Fatalf("security violation: refresh-all leaked subscription URL: %s", rec.Body.String())
	}

	st := loadEditStore(t)
	got, _, ok := st.FindSource("s1")
	if !ok || got.FetchVia != store.FetchViaRoute || len(got.Nodes) != 1 || got.Nodes[0].ID != "n1" {
		t.Fatalf("failed refresh mutated source: %+v", got)
	}
	if got.Error == "" {
		t.Fatal("expected persisted fetch error")
	}
	if strings.Contains(got.Error, refreshSecret) || strings.Contains(got.Error, srv.URL) {
		t.Fatalf("stored error leaked subscription URL: %s", got.Error)
	}

	list := getSources(t)
	if list.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", list.Code, list.Body.String())
	}
	body := list.Body.String()
	if strings.Contains(body, refreshSecret) || strings.Contains(body, srv.URL) {
		t.Fatalf("security violation: GET /api/sources leaked subscription URL after refresh-all: %s", body)
	}
	if strings.Contains(body, `"url":`) {
		t.Fatalf("security violation: GET /api/sources returned url field: %s", body)
	}
}

func TestSourceUpdateRetryDoesNotDirectFetch(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = w.Write([]byte(clashYAML("n", "p")))
	}))
	defer srv.Close()

	setupSourcesEnv(t, []store.Source{{
		ID: "s1", Name: "route-sub", Kind: store.SourceKindURL,
		URL:      srv.URL + "/subscribe?token=" + refreshSecret,
		FetchVia: store.FetchViaRoute,
		Nodes: []store.Node{{
			ID: "n1", Name: "keep", Type: "ss",
			Config: map[string]any{"server": "203.0.113.10", "port": 8388, "password": editNodePass},
		}},
	}})

	rec := postJSON(t, "/api/sources/s1/update", `{}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if hits != 0 {
		t.Fatalf("retry fell back to direct; hits=%d", hits)
	}
	if strings.Contains(rec.Body.String(), refreshSecret) || strings.Contains(rec.Body.String(), srv.URL) {
		t.Fatalf("security violation: update error leaked subscription URL: %s", rec.Body.String())
	}

	st := loadEditStore(t)
	got, _, _ := st.FindSource("s1")
	if got.FetchVia != store.FetchViaRoute || len(got.Nodes) != 1 || got.Error == "" {
		t.Fatalf("failed retry mutated source: %+v", got)
	}

	list := getSources(t)
	if strings.Contains(list.Body.String(), refreshSecret) {
		t.Fatalf("security violation: sources list leaked token after retry: %s", list.Body.String())
	}
}

func TestSourcesRefreshAllHTTPSourceKeepsInsecureFetch(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = w.Write([]byte(clashYAML("n", "p")))
	}))
	defer srv.Close()

	setupSourcesEnv(t, []store.Source{{
		ID: "s1", Name: "http-sub", Kind: store.SourceKindURL,
		URL:      srv.URL + "/subscribe?token=" + refreshSecret,
		FetchVia: store.FetchViaDirect,
		Nodes: []store.Node{{
			ID: "n1", Name: "keep", Type: "ss",
			Config: map[string]any{"server": "203.0.113.10", "port": 8388, "password": editNodePass},
		}},
	}})

	rec := postJSON(t, "/api/sources/refresh-all", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if hits != 1 {
		t.Fatalf("http source hits=%d want 1", hits)
	}
	if strings.Contains(rec.Body.String(), refreshSecret) {
		t.Fatalf("security violation: refresh-all leaked token: %s", rec.Body.String())
	}
	got, _, _ := loadEditStore(t).FindSource("s1")
	if got.Error != "" || got.FetchVia != store.FetchViaDirect || len(got.Nodes) != 1 {
		t.Fatalf("http refresh failed: %+v", got)
	}
}

func TestSourcesRefreshAllSkipsFileSources(t *testing.T) {
	setupSourcesEnv(t, []store.Source{{
		ID: "s-file", Name: "local", Kind: store.SourceKindFile,
		Nodes: []store.Node{{ID: "n1", Name: "n", Type: "ss"}},
	}})
	rec := postJSON(t, "/api/sources/refresh-all", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Count     int             `json:"count"`
		Refreshed json.RawMessage `json:"refreshed"`
	}
	if err := json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Count != 0 {
		t.Fatalf("file source was refreshed: %s", rec.Body.String())
	}
}
