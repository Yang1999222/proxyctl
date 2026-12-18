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

func TestSwitchBenchmarkRelaySetsTransit(t *testing.T) {
	st := store.Store{
		Version: 1, Port: 17890, Selected: "exit",
		Auth: store.Auth{Username: "u", Password: "p"},
		Sources: []store.Source{{
			ID: "s1", Name: "test",
			Nodes: []store.Node{
				{ID: "relay", Name: "r1", Type: "ss", Config: map[string]any{"server": "1.1.1.1", "port": 443}},
				{ID: "exit", Name: "e1", Type: "ss", Config: map[string]any{"server": "2.2.2.2", "port": 443}},
			},
		}},
	}
	if err := switchBenchmarkRelay(&st, "relay", "s1", 2); err != nil {
		t.Fatal(err)
	}
	if len(st.RouteHops) != 2 || st.RouteHops[0].NodeID != "relay" || st.RouteHops[1].NodeID != "exit" {
		t.Fatalf("hops=%+v", st.RouteHops)
	}
	if st.Residential.ActiveSlot != 2 {
		t.Fatalf("slot=%d", st.Residential.ActiveSlot)
	}
}

func TestSwitchBenchmarkRelayRequiresExit(t *testing.T) {
	st := store.Store{
		Sources: []store.Source{{ID: "s1", Nodes: []store.Node{{ID: "n1", Type: "ss", Config: map[string]any{"server": "x", "port": 1}}}}},
	}
	if err := switchBenchmarkRelay(&st, "n1", "", 0); err == nil {
		t.Fatal("expected error without exit")
	}
}

func TestBenchmarkSwitchRelayHandler(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("PROXYCTL_HOME", cfg)
	t.Setenv("PROXYCTL_STATE", cfg)
	st := store.Store{
		Version: 1, Revision: 1, Port: 17890, Selected: "exit", AutoPort: true,
		Auth: store.Auth{Username: "u", Password: "p"},
		Sources: []store.Source{{
			ID: "s1",
			Nodes: []store.Node{
				{ID: "relay", Name: "jump", Type: "ss", Config: map[string]any{"server": "1.1.1.1", "port": 443}},
				{ID: "exit", Name: "out", Type: "ss", Config: map[string]any{"server": "2.2.2.2", "port": 443}},
			},
		}},
	}
	if err := paths.EnsureDirs(cfg, cfg); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(paths.StorePath(cfg), paths.LockPath(cfg), 0); err != nil {
		t.Fatal(err)
	}
	srv := NewInProcessServer()
	req := httptest.NewRequest(http.MethodPost, "/api/benchmark/switch-relay",
		strings.NewReader(`{"node_id":"relay","source_id":"s1","residential_hop":1}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var doc map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &doc)
	if doc["ok"] != true {
		t.Fatalf("%v", doc)
	}
}