package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
	"github.com/Yang1999222/proxyctl/internal/testsandbox"
	"github.com/Yang1999222/proxyctl/internal/unlockprobe"
)

func setupUnlockProbeEnv(t *testing.T, enabled bool, hops []store.RouteHop, selected string) string {
	t.Helper()
	cfg, state, _ := testsandbox.Setenv(t)
	st := store.Store{
		Version: 1, Revision: 1, Port: 17890, Selected: selected, AutoPort: true,
		Auth:      store.Auth{Username: "localuser", Password: "local-secret-pass"},
		RouteHops: hops,
		Diagnostics: store.Diagnostics{
			DNSPolicy:          store.DNSPolicyOff,
			UnlockProbeEnabled: enabled,
		},
		Sources: []store.Source{{
			ID: "s1", Name: "sub", Kind: store.SourceKindFile, URL: "https://sub.example/secret-token",
			Nodes: []store.Node{
				{ID: "n_exit", Name: "HK-01", Type: "ss", Config: map[string]any{
					"server": "203.0.113.10", "port": 443, "password": "node-secret-pass", "username": "node-secret-user",
				}},
				{ID: "n_other", Name: "JP-02", Type: "ss", Config: map[string]any{
					"server": "203.0.113.11", "port": 443, "password": "other-secret",
				}},
			},
		}},
	}
	if err := paths.EnsureDirs(cfg, state); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(paths.StorePath(cfg), paths.LockPath(cfg), 0); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func mockUnlockProbeHooks(t *testing.T, alive bool, fetch unlockprobe.FetchFunc) {
	t.Helper()
	prevAlive := unlockProbeCoreAlive
	prevFetch := unlockProbeFetch
	unlockProbeCoreAlive = func(env) bool { return alive }
	if fetch != nil {
		unlockProbeFetch = fetch
	}
	t.Cleanup(func() {
		unlockProbeCoreAlive = prevAlive
		unlockProbeFetch = prevFetch
	})
}

func postUnlockProbe(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	srv := NewInProcessServer()
	req := httptest.NewRequest(http.MethodPost, "/api/nodes/unlock-probe", strings.NewReader(body))
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, req)
	return rec
}

func TestUnlockProbeDisabledReturns403AndNeverFetches(t *testing.T) {
	setupUnlockProbeEnv(t, false, []store.RouteHop{{NodeID: "n_exit"}}, "n_exit")
	fetched := 0
	mockUnlockProbeHooks(t, true, func(context.Context, string, string, time.Duration) (unlockprobe.FetchResult, error) {
		fetched++
		return unlockprobe.FetchResult{StatusCode: 200, Body: []byte("Watch Now")}, nil
	})
	rec := postUnlockProbe(t, `{"node_ids":["n_exit"]}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "未启用") {
		t.Fatalf("body=%s", rec.Body.String())
	}
	if fetched != 0 {
		t.Fatalf("fetch called while disabled: %d", fetched)
	}
}

func TestUnlockProbeUsesSelectedAuthenticatedProxy(t *testing.T) {
	setupUnlockProbeEnv(t, true, []store.RouteHop{{NodeID: "n_exit"}}, "n_exit")
	var sawProxy, sawURL string
	mockUnlockProbeHooks(t, true, func(_ context.Context, proxyURL, rawURL string, _ time.Duration) (unlockprobe.FetchResult, error) {
		sawProxy, sawURL = proxyURL, rawURL
		return unlockprobe.FetchResult{
			StatusCode: 200,
			Body:       []byte(`<html data-country="US">Watch Now nflx</html>`),
			Latency:    12 * time.Millisecond,
		}, nil
	})
	rec := postUnlockProbe(t, `{"node_ids":["n_exit"],"targets":["netflix"],"persist":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.HasPrefix(sawProxy, "socks5h://") || !strings.Contains(sawProxy, "@127.0.0.1:") {
		t.Fatalf("proxy=%q", sawProxy)
	}
	if !strings.Contains(sawProxy, "localuser") || !strings.Contains(sawProxy, "local-secret-pass") {
		t.Fatalf("proxy missing local auth: %q", sawProxy)
	}
	if !strings.HasPrefix(sawURL, "https://") {
		t.Fatalf("url=%q", sawURL)
	}
	var out struct {
		Results []struct {
			OK        bool   `json:"ok"`
			RouteMode string `json:"route_mode"`
			Persisted bool   `json:"persisted"`
			Targets   map[string]struct {
				Status string `json:"status"`
				Region string `json:"region"`
			} `json:"targets"`
		} `json:"results"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Results) != 1 || !out.Results[0].OK || out.Results[0].RouteMode != "selected_exit" || !out.Results[0].Persisted {
		t.Fatalf("results=%+v body=%s", out.Results, rec.Body.String())
	}
	if out.Results[0].Targets["netflix"].Status != "unlocked" {
		t.Fatalf("targets=%+v", out.Results[0].Targets)
	}
	body := rec.Body.String()
	for _, leak := range []string{"local-secret-pass", "node-secret-pass", "node-secret-user", "secret-token", "socks5h://"} {
		if strings.Contains(body, leak) {
			t.Fatalf("response leaked %q: %s", leak, body)
		}
	}
}

func TestUnlockProbeRejectsNonSelectedWithoutFetch(t *testing.T) {
	setupUnlockProbeEnv(t, true, []store.RouteHop{{NodeID: "n_exit"}}, "n_exit")
	fetched := 0
	mockUnlockProbeHooks(t, true, func(context.Context, string, string, time.Duration) (unlockprobe.FetchResult, error) {
		fetched++
		return unlockprobe.FetchResult{StatusCode: 200}, nil
	})
	rec := postUnlockProbe(t, `{"node_ids":["n_other"],"persist":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if fetched != 0 {
		t.Fatalf("fetched non-selected node: %d", fetched)
	}
	if !strings.Contains(rec.Body.String(), "A1 仅探测当前选中出口") {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestUnlockProbeRejectsEmptyNodeIDs(t *testing.T) {
	setupUnlockProbeEnv(t, true, []store.RouteHop{{NodeID: "n_exit"}}, "n_exit")
	mockUnlockProbeHooks(t, true, nil)
	rec := postUnlockProbe(t, `{"node_ids":[]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestUnlockProbeOverwriteManualDefaultFalse(t *testing.T) {
	cfg := setupUnlockProbeEnv(t, true, []store.RouteHop{{NodeID: "n_exit"}}, "n_exit")
	st, err := store.Load(paths.StorePath(cfg))
	if err != nil {
		t.Fatal(err)
	}
	st.Sources[0].Nodes[0].Meta = &store.NodeMeta{Unlock: map[string]store.UnlockEntry{
		"netflix": {Status: "unlocked", Region: "JP", Source: "manual"},
	}}
	if err := st.Save(paths.StorePath(cfg), paths.LockPath(cfg), st.Revision); err != nil {
		t.Fatal(err)
	}
	mockUnlockProbeHooks(t, true, func(context.Context, string, string, time.Duration) (unlockprobe.FetchResult, error) {
		return unlockprobe.FetchResult{StatusCode: 200, Body: []byte("not available in your country")}, nil
	})
	rec := postUnlockProbe(t, `{"node_ids":["n_exit"],"targets":["netflix"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	st, err = store.Load(paths.StorePath(cfg))
	if err != nil {
		t.Fatal(err)
	}
	got := st.Sources[0].Nodes[0].Meta.Unlock["netflix"]
	if got.Source != "manual" || got.Status != "unlocked" || got.Region != "JP" {
		t.Fatalf("manual overwritten: %+v", got)
	}
}

func TestUnlockProbeUnknownTarget(t *testing.T) {
	setupUnlockProbeEnv(t, true, []store.RouteHop{{NodeID: "n_exit"}}, "n_exit")
	mockUnlockProbeHooks(t, true, func(context.Context, string, string, time.Duration) (unlockprobe.FetchResult, error) {
		t.Fatal("fetch must not run for unknown target")
		return unlockprobe.FetchResult{}, nil
	})
	rec := postUnlockProbe(t, `{"node_ids":["n_exit"],"targets":["hulu"]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestUnlockProbeInvalidJSON(t *testing.T) {
	setupUnlockProbeEnv(t, true, []store.RouteHop{{NodeID: "n_exit"}}, "n_exit")
	srv := NewInProcessServer()
	req := httptest.NewRequest(http.MethodPost, "/api/nodes/unlock-probe", bytes.NewReader([]byte("{")))
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}
