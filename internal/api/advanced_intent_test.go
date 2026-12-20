package api

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
	"github.com/Yang1999222/proxyctl/internal/testsandbox"
)

func TestAdvancedDefaultOffOnStore(t *testing.T) {
	cfg := setupDiagnosticsGateEnv(t, store.Diagnostics{DNSPolicy: store.DNSPolicyOff})
	srv := NewInProcessServer()

	st := loadGateStore(t, cfg)
	if st.AdvancedFeatures {
		t.Fatal("fresh store must keep advanced off")
	}
	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	if advancedEnabled(e) {
		t.Fatal("advancedEnabled true on default store")
	}

	rec := serveGate(srv, http.MethodGet, "/api/desktop/session", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"advanced_features":false`) {
		t.Fatalf("session get: %d %s", rec.Code, rec.Body.String())
	}
	assertAdvancedWritesForbidden(t, srv)
}

func TestAdvancedPersistsOnStoreNotSession(t *testing.T) {
	cfg, state := setupResidentialGateEnv(t)
	srv := NewInProcessServer()

	if rec := serveGate(srv, http.MethodPatch, "/api/desktop/session", `{"advanced_features":true}`); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"advanced_features":true`) {
		t.Fatalf("enable: %d %s", rec.Code, rec.Body.String())
	}
	st := loadGateStore(t, cfg)
	if !st.AdvancedFeatures {
		t.Fatal("PATCH did not persist advanced_features on the store")
	}
	sess, err := loadDesktopSession(state)
	if err != nil {
		t.Fatal(err)
	}
	if sess.AdvancedFeatures {
		t.Fatal("session file still reports advanced_features")
	}
	raw, err := os.ReadFile(paths.DesktopSessionPath(state))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"advanced_features": true`) || strings.Contains(string(raw), `"advanced_features":true`) {
		t.Fatalf("session file persisted advanced_features: %s", raw)
	}

	if rec := serveGate(srv, http.MethodGet, "/api/residential/slots", ""); rec.Code != http.StatusOK {
		t.Fatalf("residential get while on: %d %s", rec.Code, rec.Body.String())
	}
}

func TestLeftoverSessionAdvancedCannotEnable(t *testing.T) {
	cfg := setupDiagnosticsGateEnv(t, store.Diagnostics{DNSPolicy: store.DNSPolicyOff})
	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(e.stateRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.DesktopSessionPath(e.stateRoot), []byte(`{"advanced_features":true,"last_desired":"stopped"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if advancedEnabled(e) {
		t.Fatal("leftover session flag enabled advanced")
	}

	srv := NewInProcessServer()
	rec := serveGate(srv, http.MethodGet, "/api/desktop/session", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"advanced_features":false`) {
		t.Fatalf("session get used leftover flag: %d %s", rec.Code, rec.Body.String())
	}
	assertAdvancedWritesForbidden(t, srv)
	if st := loadGateStore(t, cfg); st.AdvancedFeatures || st.Diagnostics.TunEnabled {
		t.Fatalf("store mutated by leftover session: %+v", st)
	}
}

func TestCorruptSessionCannotEnableAdvanced(t *testing.T) {
	setupDiagnosticsGateEnv(t, store.Diagnostics{DNSPolicy: store.DNSPolicyOff})
	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(e.stateRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.DesktopSessionPath(e.stateRoot), []byte(`{"advanced_features":true`), 0o600); err != nil {
		t.Fatal(err)
	}
	if advancedEnabled(e) {
		t.Fatal("corrupt session enabled advanced")
	}

	srv := NewInProcessServer()
	assertAdvancedWritesForbidden(t, srv)
}

func TestCorruptStoreCannotEnableAdvanced(t *testing.T) {
	cfg := setupDiagnosticsGateEnv(t, store.Diagnostics{DNSPolicy: store.DNSPolicyOff})
	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.StorePath(cfg), []byte(`{"advanced_features":true`), 0o600); err != nil {
		t.Fatal(err)
	}
	if advancedEnabled(e) {
		t.Fatal("corrupt store enabled advanced")
	}

	srv := NewInProcessServer()
	rec := serveGate(srv, http.MethodGet, "/api/residential/slots", "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("residential get with corrupt store: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	rec = serveGate(srv, http.MethodPost, "/api/diagnostics", `{"dns_policy":"off","tun_enabled":true}`)
	if rec.Code == http.StatusOK {
		t.Fatalf("tun write succeeded with corrupt store: %s", rec.Body.String())
	}
	rec = serveGate(srv, http.MethodGet, "/api/desktop/session", "")
	if rec.Code == http.StatusOK && strings.Contains(rec.Body.String(), `"advanced_features":true`) {
		t.Fatalf("session reported advanced on with corrupt store: %s", rec.Body.String())
	}
}

func TestMissingStoreCannotEnableAdvanced(t *testing.T) {
	cfg, _, _ := testsandbox.Setenv(t)
	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	if advancedEnabled(e) {
		t.Fatal("missing store enabled advanced")
	}
	srv := NewInProcessServer()
	rec := serveGate(srv, http.MethodPatch, "/api/desktop/session", `{"advanced_features":true}`)
	if rec.Code == http.StatusOK {
		t.Fatalf("enabled advanced without a store: %s", rec.Body.String())
	}
	if advancedEnabled(e) {
		t.Fatal("PATCH without store enabled advanced")
	}
	if _, err := os.Stat(paths.StorePath(cfg)); err == nil {
		t.Fatal("PATCH created a store")
	}
}

func TestAdvancedOffKeepsTunDirectResidentialForbidden(t *testing.T) {
	cfg := setupDiagnosticsGateEnv(t, savedGatedDiagnostics())
	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	st := loadGateStore(t, cfg)
	res := store.DefaultResidentialSlots()
	res.Slots[0].URI = gateSlotURI
	st.Residential = res
	if err := st.Save(e.storePath, e.lockPath, st.Revision); err != nil {
		t.Fatal(err)
	}

	srv := NewInProcessServer()
	assertAdvancedWritesForbidden(t, srv)
	got := loadGateStore(t, cfg)
	if got.Diagnostics.TunEnabled != true || len(got.Diagnostics.DirectDomains) == 0 || got.Residential.Slots[0].URI != gateSlotURI {
		t.Fatalf("gated writes mutated saved advanced intent: %+v", got)
	}
}

func assertAdvancedWritesForbidden(t *testing.T, srv *Server) {
	t.Helper()
	cases := []struct{ method, path, body string }{
		{http.MethodGet, "/api/tun/capabilities", ""},
		{http.MethodPost, "/api/diagnostics", `{"dns_policy":"off","tun_enabled":true}`},
		{http.MethodPost, "/api/diagnostics/rules/apply", `{"direct_domains":["new.example"],"apply":false}`},
		{http.MethodGet, "/api/residential/slots", ""},
		{http.MethodPut, "/api/residential/slots", `{"active_slot":2,"slots":[{"index":1,"uri":""}]}`},
		{http.MethodPost, "/api/residential/slots/3/rotate", ""},
	}
	for _, c := range cases {
		rec := serveGate(srv, c.method, c.path, c.body)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s: want 403, got %d %s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}
}
