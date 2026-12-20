package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/probe"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestSourceFilterForBenchmark(t *testing.T) {
	if sourceFilterForBenchmark("source", "abc") != "abc" {
		t.Fatal("source scope")
	}
	if sourceFilterForBenchmark("all", "abc") != "" {
		t.Fatal("all scope")
	}
}

func TestPickTopBandwidthRelayIDs(t *testing.T) {
	rows := []map[string]any{
		{"node_id": "r1", "direct_ok": true, "res_ok": true},
		{"node_id": "exit", "direct_ok": true, "res_ok": true},
		{"node_id": "r2", "direct_ok": false},
		{"node_id": "r3", "direct_ok": true, "res_ok": false},
	}
	got := pickTopBandwidthRelayIDs(rows, "exit", 3, true)
	if len(got) != 1 || got[0] != "r1" {
		t.Fatalf("require res: %v", got)
	}
	got2 := pickTopBandwidthRelayIDs(rows, "exit", 3, false)
	if len(got2) != 2 || got2[0] != "r1" || got2[1] != "r3" {
		t.Fatalf("no res req: %v", got2)
	}
}

func TestBenchmarkRelaysTopBandwidthCapped(t *testing.T) {
	cfg := t.TempDir()
	stDir := t.TempDir()
	t.Setenv("PROXYCTL_HOME", cfg)
	t.Setenv("PROXYCTL_STATE", stDir)
	if err := writeMinimalStore(cfg); err != nil {
		t.Fatal(err)
	}
	applies := 0
	benchmarkApplyStore = func(e env, st store.Store) (bool, error) {
		applies++
		return false, nil
	}
	t.Cleanup(func() {
		benchmarkApplyStore = func(e env, st store.Store) (bool, error) { return e.applyStoreConfig(st) }
		benchmarkSampleThroughput = probe.SampleThroughputMBps
	})
	srv := NewInProcessServer()
	req := httptest.NewRequest(http.MethodPost, "/api/benchmark/relays", strings.NewReader(
		`{"scope":"all","limit":3,"top_bandwidth_n":99}`,
	))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d %s", rec.Code, rec.Body.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if n, _ := doc["top_bandwidth_n"].(float64); n != float64(maxTopBandwidthN) {
		t.Fatalf("top_bandwidth_n=%v want %d", doc["top_bandwidth_n"], maxTopBandwidthN)
	}
	if applies != 0 {
		t.Fatalf("expected no apply without core, got %d", applies)
	}
}

func TestFilterRankRowsPerSource(t *testing.T) {
	rows := []rankRow{
		{NodeID: "a1", SourceID: "s1", OK: true, DelayMS: 10},
		{NodeID: "a2", SourceID: "s1", OK: true, DelayMS: 20},
		{NodeID: "b1", SourceID: "s2", OK: true, DelayMS: 5},
	}
	out := filterRankRows(rows, "per_source_3", 1, 10)
	if len(out) != 2 {
		t.Fatalf("len=%d", len(out))
	}
}

func TestProbeResidentialHopMissingURI(t *testing.T) {
	st := store.Store{AdvancedFeatures: true, Residential: store.DefaultResidentialSlots()}
	got := probeResidentialHop(context.Background(), st, 1)
	if got["ok"] != false {
		t.Fatalf("%v", got)
	}
}

func TestBenchmarkRelaysHandlerNoInit(t *testing.T) {
	t.Setenv("PROXYCTL_HOME", t.TempDir())
	t.Setenv("PROXYCTL_STATE", t.TempDir())
	srv := NewInProcessServer()
	req := httptest.NewRequest(http.MethodPost, "/api/benchmark/relays", strings.NewReader(`{"scope":"all","limit":5}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d %s", rec.Code, rec.Body.String())
	}
}

func TestBenchmarkRelaysHandlerWithStore(t *testing.T) {
	cfg := t.TempDir()
	stDir := t.TempDir()
	t.Setenv("PROXYCTL_HOME", cfg)
	t.Setenv("PROXYCTL_STATE", stDir)
	if err := writeMinimalStore(cfg); err != nil {
		t.Fatal(err)
	}
	srv := NewInProcessServer()
	req := httptest.NewRequest(http.MethodPost, "/api/benchmark/relays", strings.NewReader(
		`{"scope":"all","limit":3,"residential_hop":1}`,
	))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d %s", rec.Code, rec.Body.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["bandwidth_note"] != "core_not_running" {
		t.Fatalf("note=%v", doc["bandwidth_note"])
	}
	if todo, _ := doc["bandwidth_todo"].(bool); !todo {
		t.Fatalf("expected bandwidth_todo true without core")
	}
}

func writeMinimalStore(configRoot string) error {
	p := store.Store{
		Version: 1, Port: 17890, AutoPort: true,
		Auth: store.Auth{Username: "u", Password: "p"},
		Sources: []store.Source{{
			ID: "s1", Name: "test",
			Nodes: []store.Node{{
				ID: "n1", Name: "node1", Type: "ss",
				Config: map[string]any{"server": "127.0.0.1", "port": 1},
			}},
		}},
	}
	if err := paths.EnsureDirs(configRoot, configRoot); err != nil {
		return err
	}
	return p.Save(paths.StorePath(configRoot), paths.LockPath(configRoot), 0)
}
