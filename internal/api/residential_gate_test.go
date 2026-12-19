package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

const gateSlotURI = "socks5h://u:p@203.0.113.7:1080"

func setupResidentialGateEnv(t *testing.T) (cfg, state string) {
	t.Helper()
	cfg = t.TempDir()
	state = t.TempDir()
	t.Setenv("PROXYCTL_HOME", cfg)
	t.Setenv("PROXYCTL_STATE", state)
	res := store.DefaultResidentialSlots()
	res.Slots[0].URI = gateSlotURI
	st := store.Store{
		Version: 1, Revision: 1, Port: 17890, Selected: "exit", AutoPort: true,
		Auth:        store.Auth{Username: "u", Password: "p"},
		Residential: res,
		Sources: []store.Source{{
			ID: "s1",
			Nodes: []store.Node{
				{ID: "relay", Name: "jump", Type: "ss", Config: map[string]any{"server": "192.0.2.1", "port": 443}},
				{ID: "exit", Name: "out", Type: "ss", Config: map[string]any{"server": "192.0.2.2", "port": 443}},
			},
		}},
	}
	if err := paths.EnsureDirs(cfg, state); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(paths.StorePath(cfg), paths.LockPath(cfg), 0); err != nil {
		t.Fatal(err)
	}
	return cfg, state
}

func loadGateStore(t *testing.T, cfg string) store.Store {
	t.Helper()
	st, err := store.Load(paths.StorePath(cfg))
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func serveGate(srv *Server, method, path, body string) *httptest.ResponseRecorder {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

func TestResidentialEndpointsRejectedWhenAdvancedOff(t *testing.T) {
	cfg, _ := setupResidentialGateEnv(t)
	before := loadGateStore(t, cfg)
	srv := NewInProcessServer()

	cases := []struct{ method, path, body string }{
		{http.MethodGet, "/api/residential/slots", ""},
		{http.MethodPut, "/api/residential/slots", `{"active_slot":2,"slots":[{"index":1,"uri":""}]}`},
		{http.MethodPost, "/api/residential/slots/3/rotate", ""},
	}
	for _, c := range cases {
		rec := serveGate(srv, c.method, c.path, c.body)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s: want 403, got %d %s", c.method, c.path, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "203.0.113.7") {
			t.Fatalf("%s %s leaked slot endpoint: %s", c.method, c.path, rec.Body.String())
		}
	}

	st := loadGateStore(t, cfg)
	if st.Revision != before.Revision || st.Residential.ActiveSlot != 1 || st.Residential.Slots[0].URI != gateSlotURI {
		t.Fatalf("residential data changed while gated: rev=%d %+v", st.Revision, st.Residential)
	}
}

func TestResidentialEndpointsAllowedWhenAdvancedOn(t *testing.T) {
	cfg, _ := setupResidentialGateEnv(t)
	srv := NewInProcessServer()

	if rec := serveGate(srv, http.MethodPatch, "/api/desktop/session", `{"advanced_features":true}`); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"advanced_features":true`) {
		t.Fatalf("enable advanced: %d %s", rec.Code, rec.Body.String())
	}
	rec := serveGate(srv, http.MethodGet, "/api/residential/slots", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "u:p@") {
		t.Fatalf("credentials in response: %s", rec.Body.String())
	}
	if st := loadGateStore(t, cfg); st.Residential.Slots[0].URI != gateSlotURI {
		t.Fatal("existing slot URI lost after enabling advanced")
	}
}

func TestBenchmarkIgnoresResidentialHopWhenAdvancedOff(t *testing.T) {
	cfg, _ := setupResidentialGateEnv(t)
	srv := NewInProcessServer()

	rec := serveGate(srv, http.MethodPost, "/api/benchmark/switch-relay",
		`{"node_id":"relay","source_id":"s1","residential_hop":3}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("switch-relay: %d %s", rec.Code, rec.Body.String())
	}
	if st := loadGateStore(t, cfg); st.Residential.ActiveSlot != 1 {
		t.Fatalf("active slot changed while gated: %d", st.Residential.ActiveSlot)
	}

	rec = serveGate(srv, http.MethodPost, "/api/benchmark/relays", `{"scope":"source","source_id":"none","residential_hop":1}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("relays: %d %s", rec.Code, rec.Body.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if _, ok := doc["residential"]; ok {
		t.Fatalf("residential probe ran while gated: %v", doc["residential"])
	}
	if hop, _ := doc["residential_hop"].(float64); hop != 0 {
		t.Fatalf("residential_hop=%v", doc["residential_hop"])
	}
}
