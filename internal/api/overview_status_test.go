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

func TestStatusSeparatesAppliedRouteFromSelectedNode(t *testing.T) {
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

	disk, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	user, pass := disk.Auth.Username, disk.Auth.Password
	n1 := store.Node{ID: "n1", Name: "新加坡 01", Type: "ss", Config: map[string]any{"server": "203.0.113.10", "port": 443, "cipher": "aes-256-gcm", "password": "node-pass"}}
	n2 := store.Node{ID: "n2", Name: "东京 01", Type: "vless", Config: map[string]any{"server": "203.0.113.11", "port": 443, "uuid": "node-uuid"}}
	disk.Sources = []store.Source{{ID: "s1", Name: "airport1", Kind: store.SourceKindFile, Nodes: []store.Node{n1, n2}}}
	if err := disk.SelectNode("n1"); err != nil {
		t.Fatal(err)
	}
	if err := disk.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), disk.Revision); err != nil {
		t.Fatal(err)
	}

	recApply := httptest.NewRecorder()
	srv.mux.ServeHTTP(recApply, httptest.NewRequest(http.MethodPost, "/api/apply", strings.NewReader("{}")))
	if recApply.Code != http.StatusOK {
		t.Fatalf("apply status=%d body=%s", recApply.Code, recApply.Body.String())
	}

	recSelect := httptest.NewRecorder()
	srv.mux.ServeHTTP(recSelect, httptest.NewRequest(http.MethodPost, "/api/select", strings.NewReader(`{"node_id":"n2"}`)))
	if recSelect.Code != http.StatusOK {
		t.Fatalf("select status=%d body=%s", recSelect.Code, recSelect.Body.String())
	}

	recStatus := httptest.NewRecorder()
	srv.mux.ServeHTTP(recStatus, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if recStatus.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recStatus.Code, recStatus.Body.String())
	}
	body := recStatus.Body.String()
	assertNoProxyCreds(t, "GET /api/status", body, user, pass, "node-pass", "node-uuid")
	if strings.Contains(body, `"user"`) {
		t.Fatalf("status must not return user field: %s", body)
	}

	var st struct {
		Selected        string `json:"selected"`
		PendingApply    bool   `json:"pending_apply"`
		AppliedSelected string `json:"applied_selected"`
		MaskedSOCKS     string `json:"masked_socks_url"`
		MaskedHTTP      string `json:"masked_http_url"`
		Port            int    `json:"port"`
		SelectedNode    *struct {
			Name string `json:"name"`
		} `json:"selected_node"`
		AppliedHops []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"applied_hops"`
	}
	if err := json.Unmarshal(recStatus.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Selected != "n2" || st.SelectedNode == nil || st.SelectedNode.Name != "东京 01" {
		t.Fatalf("selected target=%+v", st)
	}
	if !st.PendingApply {
		t.Fatal("expected pending_apply after selecting a different node")
	}
	if st.AppliedSelected != "n1" {
		t.Fatalf("applied_selected=%q want n1", st.AppliedSelected)
	}
	if len(st.AppliedHops) != 1 || st.AppliedHops[0].Name != "新加坡 01" {
		t.Fatalf("applied hops=%+v", st.AppliedHops)
	}
	if st.MaskedSOCKS != store.MaskedSOCKSURL(st.Port) || st.MaskedHTTP != store.MaskedHTTPURL(st.Port) {
		t.Fatalf("masked urls socks=%q http=%q port=%d", st.MaskedSOCKS, st.MaskedHTTP, st.Port)
	}
	if strings.Contains(st.MaskedSOCKS, user) || strings.Contains(st.MaskedHTTP, pass) {
		t.Fatal("masked urls leaked credentials")
	}
	if !strings.Contains(st.MaskedSOCKS, "***") || !strings.Contains(st.MaskedHTTP, "***") {
		t.Fatal("overview masked urls must hide credentials")
	}

	appliedRaw, err := os.ReadFile(paths.AppliedRoute(stateRoot))
	if err != nil {
		t.Fatal(err)
	}
	assertNoProxyCreds(t, "applied-route.json", string(appliedRaw), user, pass, "node-pass")

	recApply2 := httptest.NewRecorder()
	srv.mux.ServeHTTP(recApply2, httptest.NewRequest(http.MethodPost, "/api/apply", strings.NewReader("{}")))
	if recApply2.Code != http.StatusOK {
		t.Fatalf("reapply status=%d body=%s", recApply2.Code, recApply2.Body.String())
	}
	recStatus2 := httptest.NewRecorder()
	srv.mux.ServeHTTP(recStatus2, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if recStatus2.Code != http.StatusOK {
		t.Fatalf("status2=%d body=%s", recStatus2.Code, recStatus2.Body.String())
	}
	var st2 struct {
		PendingApply    bool   `json:"pending_apply"`
		AppliedSelected string `json:"applied_selected"`
	}
	if err := json.Unmarshal(recStatus2.Body.Bytes(), &st2); err != nil {
		t.Fatal(err)
	}
	if st2.PendingApply || st2.AppliedSelected != "n2" {
		t.Fatalf("after apply pending=%v applied=%q", st2.PendingApply, st2.AppliedSelected)
	}
}

func TestStatusNeverReturnsPlaintextProxyURL(t *testing.T) {
	cfgRoot, stateRoot, _ := testsandbox.Setenv(t)
	if err := paths.EnsureDirs(cfgRoot, stateRoot); err != nil {
		t.Fatal(err)
	}
	const user = "overview-user-must-not-leak"
	const pass = "overview-pass-must-not-leak"
	st := store.Store{
		Version: store.Version, Revision: 1, Port: store.DefaultPort,
		Auth: store.Auth{Username: user, Password: pass},
	}
	if err := st.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), 0); err != nil {
		t.Fatal(err)
	}

	srv := NewInProcessServer()
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	assertNoProxyCreds(t, "GET /api/status", body, user, pass)
	if strings.Contains(body, "socks5h://"+user) || strings.Contains(body, "http://"+user) {
		t.Fatalf("status returned plaintext proxy url: %s", body)
	}
	if !strings.Contains(body, `"masked_socks_url":"socks5h://***@127.0.0.1:`) {
		t.Fatalf("missing masked socks url: %s", body)
	}
	if !strings.Contains(body, `"masked_http_url":"http://***@127.0.0.1:`) {
		t.Fatalf("missing masked http url: %s", body)
	}

	recGet := httptest.NewRecorder()
	srv.mux.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/api/proxy-url", nil))
	if recGet.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET proxy-url status=%d", recGet.Code)
	}
	assertNoProxyCreds(t, "GET /api/proxy-url", recGet.Body.String(), user, pass)

	recPost := httptest.NewRecorder()
	srv.mux.ServeHTTP(recPost, httptest.NewRequest(http.MethodPost, "/api/proxy-url", strings.NewReader("{}")))
	if recPost.Code != http.StatusOK {
		t.Fatalf("POST proxy-url status=%d body=%s", recPost.Code, recPost.Body.String())
	}
	if !strings.Contains(recPost.Body.String(), user) || !strings.Contains(recPost.Body.String(), pass) {
		t.Fatalf("explicit copy must return credentials: %s", recPost.Body.String())
	}
	if !strings.Contains(recPost.Body.String(), "http_proxy_url") {
		t.Fatalf("explicit copy must return http_proxy_url: %s", recPost.Body.String())
	}
}

func TestCompileStableForPendingCompare(t *testing.T) {
	cfgRoot, stateRoot, _ := testsandbox.Setenv(t)
	if err := paths.EnsureDirs(cfgRoot, stateRoot); err != nil {
		t.Fatal(err)
	}
	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	st := store.Store{
		Version: store.Version, Revision: 1, Port: store.DefaultPort,
		Auth: store.Auth{Username: "u", Password: "p"},
	}
	a, err := e.compile(st)
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.compile(st)
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatal("compiler output must be stable so pending-apply compare is reliable")
	}
}
