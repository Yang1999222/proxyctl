package api

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

type tcpHitCounter struct {
	ln   net.Listener
	hits atomic.Int64
}

func startTCPHitCounter(t *testing.T) *tcpHitCounter {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	c := &tcpHitCounter{ln: ln}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			c.hits.Add(1)
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return c
}

func (c *tcpHitCounter) uri() string {
	return "socks5h://u:probe-secret@" + c.ln.Addr().String()
}

func setupResidentialProbeEnv(t *testing.T, uri string) string {
	t.Helper()
	cfg, _ := setupResidentialGateEnv(t)
	st := loadGateStore(t, cfg)
	for i := range st.Residential.Slots {
		st.Residential.Slots[i].URI = uri
	}
	if err := st.Save(paths.StorePath(cfg), paths.LockPath(cfg), st.Revision); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func tunAndResidentialEndpoints() []struct{ method, path, body string } {
	return []struct{ method, path, body string }{
		{http.MethodGet, "/api/tun/capabilities", ""},
		{http.MethodPost, "/api/diagnostics", `{"dns_policy":"off","tun_enabled":true}`},
		{http.MethodGet, "/api/residential/slots", ""},
		{http.MethodPut, "/api/residential/slots", `{"active_slot":2,"slots":[{"index":1,"uri":""}]}`},
		{http.MethodPost, "/api/residential/slots/1/rotate", ""},
		{http.MethodPost, "/api/residential/slots/2/rotate", ""},
		{http.MethodPost, "/api/residential/slots/3/rotate", ""},
	}
}

func TestAdvancedOffTunAndResidentialRefuseAndProbeZero(t *testing.T) {
	probe := startTCPHitCounter(t)
	cfg := setupResidentialProbeEnv(t, probe.uri())
	before := loadGateStore(t, cfg)
	srv := NewInProcessServer()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	srv.StartExitSupervisor(ctx)
	t.Cleanup(srv.Shutdown)

	time.Sleep(200 * time.Millisecond)
	if n := probe.hits.Load(); n != 0 {
		t.Fatalf("background probe hit target %d times while advanced off", n)
	}

	for _, c := range tunAndResidentialEndpoints() {
		rec := serveGate(srv, c.method, c.path, c.body)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s: want 403, got %d %s", c.method, c.path, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "probe-secret") || strings.Contains(rec.Body.String(), probe.ln.Addr().String()) {
			t.Fatalf("%s %s leaked probe target: %s", c.method, c.path, rec.Body.String())
		}
	}

	rec := serveGate(srv, http.MethodPost, "/api/benchmark/relays",
		`{"scope":"source","source_id":"none","residential_hop":1}`)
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

	rec = serveGate(srv, http.MethodPost, "/api/benchmark/switch-relay",
		`{"node_id":"relay","source_id":"s1","residential_hop":3}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("switch-relay: %d %s", rec.Code, rec.Body.String())
	}

	rec = serveGate(srv, http.MethodPost, "/api/nodes/relay/bandwidth", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bandwidth: %d %s", rec.Code, rec.Body.String())
	}

	got := probeResidentialHop(context.Background(), loadGateStore(t, cfg), 1)
	if got["ok"] != false {
		t.Fatalf("direct probe succeeded while advanced off: %v", got)
	}

	time.Sleep(200 * time.Millisecond)
	if n := probe.hits.Load(); n != 0 {
		t.Fatalf("probe target received %d requests while advanced off", n)
	}

	st := loadGateStore(t, cfg)
	if st.Diagnostics.TunEnabled || st.Residential.ActiveSlot != before.Residential.ActiveSlot {
		t.Fatalf("gated calls mutated TUN/residential: %+v", st)
	}
	if st.Residential.Slots[0].URI != probe.uri() {
		t.Fatalf("slot URI changed while gated: %s", st.Residential.Slots[0].URI)
	}
}

func waitForProbeHits(t *testing.T, probe *tcpHitCounter, want int64) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for probe.hits.Load() < want && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := probe.hits.Load(); n < want {
		t.Fatalf("probe target hits=%d, want >= %d", n, want)
	}
}

func TestAdvancedOnTunAndResidentialUnchangedAndProbeHits(t *testing.T) {
	probe := startTCPHitCounter(t)
	setupResidentialProbeEnv(t, probe.uri())
	srv := NewInProcessServer()
	setAdvanced(t, srv, true)

	rec := serveGate(srv, http.MethodGet, "/api/tun/capabilities", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"os"`) {
		t.Fatalf("tun capabilities: %d %s", rec.Code, rec.Body.String())
	}

	rec = serveGate(srv, http.MethodGet, "/api/residential/slots", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("residential get: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "probe-secret") {
		t.Fatalf("credentials in residential response: %s", rec.Body.String())
	}
	if n := probe.hits.Load(); n != 0 {
		t.Fatalf("read-only advanced endpoints probed target %d times", n)
	}

	rec = serveGate(srv, http.MethodPost, "/api/benchmark/relays",
		`{"scope":"source","source_id":"none","residential_hop":1}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("relays: %d %s", rec.Code, rec.Body.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	res, _ := doc["residential"].(map[string]any)
	if res == nil {
		t.Fatalf("advanced on skipped residential probe: %s", rec.Body.String())
	}
	if ok, _ := res["ok"].(bool); !ok {
		t.Fatalf("advanced on residential probe failed: %v", res)
	}
	waitForProbeHits(t, probe, 1)
}

func TestProbeResidentialHopNoDialWhenAdvancedOff(t *testing.T) {
	probe := startTCPHitCounter(t)
	st := store.Store{
		Residential: store.DefaultResidentialSlots(),
	}
	st.Residential.Slots[0].URI = probe.uri()
	got := probeResidentialHop(context.Background(), st, 1)
	if got["ok"] != false {
		t.Fatalf("probe succeeded: %v", got)
	}
	if err, _ := got["error"].(string); err != "advanced disabled" {
		t.Fatalf("error=%v", got["error"])
	}
	time.Sleep(50 * time.Millisecond)
	if n := probe.hits.Load(); n != 0 {
		t.Fatalf("probe dialed target %d times while advanced off", n)
	}
}

func TestProbeResidentialHopDialsWhenAdvancedOn(t *testing.T) {
	probe := startTCPHitCounter(t)
	st := store.Store{
		AdvancedFeatures: true,
		Residential:      store.DefaultResidentialSlots(),
	}
	st.Residential.Slots[0].URI = probe.uri()
	got := probeResidentialHop(context.Background(), st, 1)
	if got["ok"] != true {
		t.Fatalf("probe failed while advanced on: %v", got)
	}
	waitForProbeHits(t, probe, 1)
}
