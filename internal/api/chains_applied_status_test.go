package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
	"github.com/Yang1999222/proxyctl/internal/testsandbox"
)

// Nodes-page 使用 writes route hops and clears active_chain_id. Status must still
// report the applied route so the chains page can follow runtime YAML, and an
// empty route must stay MATCH,REJECT.
func TestStatusAppliedHopsAfterNodeSelectWithoutNamedChain(t *testing.T) {
	cfgRoot, stateRoot, _ := testsandbox.Setenv(t)
	if err := paths.EnsureDirs(cfgRoot, stateRoot); err != nil {
		t.Fatal(err)
	}

	srv := NewInProcessServer()
	recInit := httptest.NewRecorder()
	srv.mux.ServeHTTP(recInit, httptest.NewRequest(http.MethodPost, "/api/init", strings.NewReader(`{"auto_port":true}`)))
	if recInit.Code != http.StatusOK {
		t.Fatalf("init status=%d body=%s", recInit.Code, recInit.Body.String())
	}

	recApplyEmpty := httptest.NewRecorder()
	srv.mux.ServeHTTP(recApplyEmpty, httptest.NewRequest(http.MethodPost, "/api/apply", strings.NewReader("{}")))
	if recApplyEmpty.Code != http.StatusOK {
		t.Fatalf("empty apply status=%d body=%s", recApplyEmpty.Code, recApplyEmpty.Body.String())
	}
	assertChainsRunningView(t, srv, stateRoot, false, "")

	disk, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	user, pass := disk.Auth.Username, disk.Auth.Password
	node := store.Node{
		ID: "n-local", Name: "local-test-node", Type: "ss",
		Config: map[string]any{"server": "203.0.113.10", "port": 443, "cipher": "aes-256-gcm", "password": "node-pass"},
	}
	disk.Sources = []store.Source{{ID: "s1", Name: "clash", Kind: store.SourceKindFile, Nodes: []store.Node{node}}}
	if err := disk.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), disk.Revision); err != nil {
		t.Fatal(err)
	}

	recSelect := httptest.NewRecorder()
	srv.mux.ServeHTTP(recSelect, httptest.NewRequest(http.MethodPost, "/api/select", strings.NewReader(`{"node_id":"n-local"}`)))
	if recSelect.Code != http.StatusOK {
		t.Fatalf("select status=%d body=%s", recSelect.Code, recSelect.Body.String())
	}

	recApply := httptest.NewRecorder()
	srv.mux.ServeHTTP(recApply, httptest.NewRequest(http.MethodPost, "/api/apply", strings.NewReader("{}")))
	if recApply.Code != http.StatusOK {
		t.Fatalf("apply status=%d body=%s", recApply.Code, recApply.Body.String())
	}
	assertChainsRunningView(t, srv, stateRoot, true, "local-test-node")

	stBody := statusBody(t, srv)
	assertNoProxyCreds(t, "GET /api/status", stBody, user, pass, "node-pass")

	cleared, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	cleared.ClearRoute()
	if err := cleared.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), cleared.Revision); err != nil {
		t.Fatal(err)
	}
	recApplyReject := httptest.NewRecorder()
	srv.mux.ServeHTTP(recApplyReject, httptest.NewRequest(http.MethodPost, "/api/apply", strings.NewReader("{}")))
	if recApplyReject.Code != http.StatusOK {
		t.Fatalf("reject apply status=%d body=%s", recApplyReject.Code, recApplyReject.Body.String())
	}
	assertChainsRunningView(t, srv, stateRoot, false, "")
}

func statusBody(t *testing.T, srv *Server) string {
	t.Helper()
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func assertChainsRunningView(t *testing.T, srv *Server, stateRoot string, wantRoute bool, hopName string) {
	t.Helper()
	body := statusBody(t, srv)
	var st struct {
		ActiveChainID string `json:"active_chain_id"`
		AppliedHops   []struct {
			Name string `json:"name"`
		} `json:"applied_hops"`
		RouteHops []store.RouteHop `json:"route_hops"`
	}
	if err := json.Unmarshal([]byte(body), &st); err != nil {
		t.Fatal(err)
	}

	recChains := httptest.NewRecorder()
	srv.mux.ServeHTTP(recChains, httptest.NewRequest(http.MethodGet, "/api/chains", nil))
	if recChains.Code != http.StatusOK {
		t.Fatalf("chains status=%d body=%s", recChains.Code, recChains.Body.String())
	}
	var chains struct {
		ActiveChainID string `json:"active_chain_id"`
		Chains        []any  `json:"chains"`
	}
	if err := json.Unmarshal(recChains.Body.Bytes(), &chains); err != nil {
		t.Fatal(err)
	}
	if chains.ActiveChainID != "" || len(chains.Chains) != 0 {
		t.Fatalf("node-page route must not invent a named chain: %+v", chains)
	}
	if st.ActiveChainID != "" {
		t.Fatalf("status active_chain_id=%q want empty after node select", st.ActiveChainID)
	}

	yamlBytes, err := os.ReadFile(paths.ConfigYAML(stateRoot))
	if err != nil {
		t.Fatal(err)
	}
	yamlText := string(yamlBytes)
	if wantRoute {
		if len(st.AppliedHops) != 1 || st.AppliedHops[0].Name != hopName {
			t.Fatalf("applied hops=%+v want %s", st.AppliedHops, hopName)
		}
		if len(st.RouteHops) != 1 {
			t.Fatalf("route hops=%+v", st.RouteHops)
		}
		if !strings.Contains(yamlText, "MATCH,ROUTE") || strings.Contains(yamlText, "MATCH,REJECT") {
			t.Fatalf("applied node YAML want MATCH,ROUTE:\n%s", yamlText)
		}
		if strings.Contains(yamlText, "MATCH,DIRECT") {
			t.Fatal("runtime YAML leaked MATCH,DIRECT")
		}
		return
	}
	if len(st.AppliedHops) != 0 {
		t.Fatalf("empty route applied hops=%+v", st.AppliedHops)
	}
	if !strings.Contains(yamlText, "MATCH,REJECT") {
		t.Fatalf("empty route YAML missing MATCH,REJECT:\n%s", yamlText)
	}
	if strings.Contains(yamlText, "MATCH,ROUTE") || strings.Contains(yamlText, "MATCH,DIRECT") {
		t.Fatalf("empty route YAML left a live match:\n%s", yamlText)
	}
}
