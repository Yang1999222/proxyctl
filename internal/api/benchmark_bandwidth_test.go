package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func writeBandwidthStore(t *testing.T, cfg string, selected string, hops []store.RouteHop) store.Store {
	t.Helper()
	st := store.Store{
		Version: 1, Revision: 1, Port: 17890, AutoPort: true, Selected: selected, RouteHops: hops,
		Auth: store.Auth{Username: "u", Password: "secret-pass"},
		Sources: []store.Source{{
			ID: "s1", Name: "test",
			Nodes: []store.Node{
				{ID: "n1", Name: "node1", Type: "ss", Config: map[string]any{"server": "192.0.2.1", "port": 1}},
				{ID: "n2", Name: "node2", Type: "ss", Config: map[string]any{"server": "192.0.2.2", "port": 2}},
			},
		}},
	}
	if err := paths.EnsureDirs(cfg, cfg); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(paths.StorePath(cfg), paths.LockPath(cfg), 0); err != nil {
		t.Fatal(err)
	}
	return st
}

func stubBandwidthCore(t *testing.T, sample func(context.Context, string, string, int64) (float64, int64, error)) *[]store.Store {
	t.Helper()
	applied := &[]store.Store{}
	origAlive := benchmarkCoreAlive
	origApply := benchmarkApplyStore
	origSample := benchmarkSampleThroughput
	benchmarkCoreAlive = func(e env) bool { return true }
	benchmarkApplyStore = func(e env, st store.Store) (bool, error) {
		cp := st
		cp.RouteHops = append([]store.RouteHop(nil), st.RouteHops...)
		*applied = append(*applied, cp)
		return true, nil
	}
	if sample != nil {
		benchmarkSampleThroughput = sample
	} else {
		benchmarkSampleThroughput = func(ctx context.Context, proxyURL, downloadURL string, maxBytes int64) (float64, int64, error) {
			if err := authenticatedLoopbackProxy(proxyURL); err != nil {
				t.Errorf("sample proxy: %v", err)
			}
			if !strings.Contains(proxyURL, "127.0.0.1") {
				t.Errorf("proxy not loopback: %s", proxyURL)
			}
			return 12.5, 512 << 10, nil
		}
	}
	t.Cleanup(func() {
		benchmarkApplyStore = origApply
		benchmarkSampleThroughput = origSample
		benchmarkCoreAlive = origAlive
	})
	return applied
}

func TestAuthenticatedLoopbackProxyRejectsDirect(t *testing.T) {
	if err := authenticatedLoopbackProxy(""); err == nil {
		t.Fatal("empty proxy must be rejected")
	}
	if err := authenticatedLoopbackProxy("socks5h://u:p@8.8.8.8:1080"); err == nil {
		t.Fatal("non-loopback proxy must be rejected")
	}
	if err := authenticatedLoopbackProxy("socks5h://127.0.0.1:17890"); err == nil {
		t.Fatal("unauthenticated proxy must be rejected")
	}
	if err := authenticatedLoopbackProxy("socks5h://u:p@127.0.0.1:17890"); err != nil {
		t.Fatal(err)
	}
}

func TestNodeBandwidthDoesNotPersistRouteOrLeakSecret(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("PROXYCTL_HOME", cfg)
	t.Setenv("PROXYCTL_STATE", cfg)
	writeBandwidthStore(t, cfg, "n1", []store.RouteHop{{NodeID: "n1"}})
	applied := stubBandwidthCore(t, nil)

	srv := NewInProcessServer()
	req := httptest.NewRequest(http.MethodPost, "/api/nodes/n2/bandwidth", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "secret-pass") || strings.Contains(body, "socks5") {
		t.Fatalf("credential leaked: %s", body)
	}
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["ok"] != true {
		t.Fatalf("doc=%v", doc)
	}
	if doc["route_changed_temporarily"] != true {
		t.Fatalf("expected temporary route change: %v", doc)
	}
	if doc["route_restored"] != true {
		t.Fatalf("route not restored: %v", doc)
	}

	loaded, err := store.Load(paths.StorePath(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Selected != "n1" || len(loaded.RouteHops) != 1 || loaded.RouteHops[0].NodeID != "n1" {
		t.Fatalf("persisted exit changed: selected=%s hops=%+v", loaded.Selected, loaded.RouteHops)
	}
	if len(*applied) < 2 {
		t.Fatalf("expected temp apply + restore, got %d", len(*applied))
	}
	last := (*applied)[len(*applied)-1]
	if last.Selected != "n1" {
		t.Fatalf("restore selected=%s", last.Selected)
	}
}

func TestNodeBandwidthNoChainRestoresRejectRoute(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("PROXYCTL_HOME", cfg)
	t.Setenv("PROXYCTL_STATE", cfg)
	writeBandwidthStore(t, cfg, "", nil)
	applied := stubBandwidthCore(t, nil)

	srv := NewInProcessServer()
	req := httptest.NewRequest(http.MethodPost, "/api/nodes/n1/bandwidth", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d %s", rec.Code, rec.Body.String())
	}
	loaded, err := store.Load(paths.StorePath(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Selected != "" || len(loaded.RouteHops) != 0 {
		t.Fatalf("empty route not restored: selected=%s hops=%+v", loaded.Selected, loaded.RouteHops)
	}
	last := (*applied)[len(*applied)-1]
	if last.Selected != "" || len(last.RouteHops) != 0 {
		t.Fatalf("restore apply kept temp route: %+v", last)
	}
}

func TestNodeBandwidthCancelRestoresRoute(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("PROXYCTL_HOME", cfg)
	t.Setenv("PROXYCTL_STATE", cfg)
	writeBandwidthStore(t, cfg, "n1", []store.RouteHop{{NodeID: "n1"}})

	started := make(chan struct{})
	var once sync.Once
	applied := stubBandwidthCore(t, func(ctx context.Context, proxyURL, downloadURL string, maxBytes int64) (float64, int64, error) {
		once.Do(func() { close(started) })
		<-ctx.Done()
		return 0, 0, ctx.Err()
	})

	srv := NewInProcessServer()
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodPost, "/api/nodes/n2/bandwidth", strings.NewReader(`{}`)).WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		srv.Handler().ServeHTTP(rec, req)
		close(done)
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("sample did not start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("handler did not return after cancel")
	}

	loaded, err := store.Load(paths.StorePath(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Selected != "n1" {
		t.Fatalf("cancel persisted selected=%s", loaded.Selected)
	}
	if len(*applied) == 0 {
		t.Fatal("expected apply during cancelled sample")
	}
	last := (*applied)[len(*applied)-1]
	if last.Selected != "n1" {
		t.Fatalf("cancel restore selected=%s", last.Selected)
	}
}

func TestNodeBandwidthWithoutCoreDoesNotApply(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("PROXYCTL_HOME", cfg)
	t.Setenv("PROXYCTL_STATE", cfg)
	writeBandwidthStore(t, cfg, "n1", []store.RouteHop{{NodeID: "n1"}})
	applies := 0
	benchmarkApplyStore = func(e env, st store.Store) (bool, error) {
		applies++
		return false, nil
	}
	t.Cleanup(func() {
		benchmarkApplyStore = func(e env, st store.Store) (bool, error) { return e.applyStoreConfig(st) }
	})

	srv := NewInProcessServer()
	req := httptest.NewRequest(http.MethodPost, "/api/nodes/n2/bandwidth", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d %s", rec.Code, rec.Body.String())
	}
	var doc map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &doc)
	if doc["error"] != "core_not_running" {
		t.Fatalf("doc=%v", doc)
	}
	if applies != 0 {
		t.Fatalf("applied without core: %d", applies)
	}
	loaded, err := store.Load(paths.StorePath(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Selected != "n1" {
		t.Fatalf("selected changed without core: %s", loaded.Selected)
	}
}

func TestNodeBandwidthIgnoresResidentialWhenAdvancedOff(t *testing.T) {
	cfg, _ := setupResidentialGateEnv(t)
	before := loadGateStore(t, cfg)
	srv := NewInProcessServer()
	req := httptest.NewRequest(http.MethodPost, "/api/nodes/relay/bandwidth", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "203.0.113.7") {
		t.Fatalf("residential endpoint leaked: %s", rec.Body.String())
	}
	st := loadGateStore(t, cfg)
	if st.Residential.ActiveSlot != before.Residential.ActiveSlot || st.Residential.Slots[0].URI != gateSlotURI {
		t.Fatalf("residential mutated: %+v", st.Residential)
	}
}
