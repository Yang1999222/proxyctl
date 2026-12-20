package api

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
	"github.com/Yang1999222/proxyctl/internal/testsandbox"
)

const gateDirectDomain = "keep.example"

func setupDiagnosticsGateEnv(t *testing.T, diag store.Diagnostics) string {
	t.Helper()
	cfg, state, _ := testsandbox.Setenv(t)
	st := store.Store{
		Version: 1, Revision: 1, Port: 17890, Selected: "exit", AutoPort: true,
		Auth:        store.Auth{Username: "u", Password: "gate-secret"},
		Diagnostics: diag,
		Sources: []store.Source{{
			ID: "s1",
			Nodes: []store.Node{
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
	return cfg
}

func savedGatedDiagnostics() store.Diagnostics {
	return store.Diagnostics{
		DNSPolicy:     store.DNSPolicyOff,
		DirectDomains: []string{gateDirectDomain},
		TunEnabled:    true,
		TunStack:      store.TunStackGVisor,
	}
}

func diagnosticsBody(t *testing.T, d store.Diagnostics) string {
	t.Helper()
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func setAdvanced(t *testing.T, srv *Server, on bool) {
	t.Helper()
	body := `{"advanced_features":false}`
	if on {
		body = `{"advanced_features":true}`
	}
	if rec := serveGate(srv, http.MethodPatch, "/api/desktop/session", body); rec.Code != http.StatusOK {
		t.Fatalf("set advanced=%v: %d %s", on, rec.Code, rec.Body.String())
	}
}

func assertGatedDiagnosticsKept(t *testing.T, cfg string, rev int) {
	t.Helper()
	st := loadGateStore(t, cfg)
	d := st.Diagnostics
	if st.Revision != rev || !d.TunEnabled || d.TunStack != store.TunStackGVisor ||
		!slices.Equal(d.DirectDomains, []string{gateDirectDomain}) {
		t.Fatalf("gated diagnostics changed: rev=%d (want %d) %+v", st.Revision, rev, d)
	}
}

func TestTunAndDirectDomainsRejectedWhenAdvancedOff(t *testing.T) {
	cfg := setupDiagnosticsGateEnv(t, savedGatedDiagnostics())
	srv := NewInProcessServer()

	disableTun := savedGatedDiagnostics()
	disableTun.TunEnabled = false
	switchStack := savedGatedDiagnostics()
	switchStack.TunStack = store.TunStackSystem
	noAutoRoute := savedGatedDiagnostics()
	noAutoRoute.TunDisableAutoRoute = true
	addDirect := savedGatedDiagnostics()
	addDirect.DirectDomains = append(addDirect.DirectDomains, "new.example")
	clearDirect := savedGatedDiagnostics()
	clearDirect.DirectDomains = nil

	cases := []struct{ name, path, body string }{
		{"diagnostics disable tun", "/api/diagnostics", diagnosticsBody(t, disableTun)},
		{"diagnostics tun stack", "/api/diagnostics", diagnosticsBody(t, switchStack)},
		{"diagnostics tun auto-route", "/api/diagnostics", diagnosticsBody(t, noAutoRoute)},
		{"diagnostics add direct", "/api/diagnostics", diagnosticsBody(t, addDirect)},
		{"diagnostics clear direct", "/api/diagnostics", diagnosticsBody(t, clearDirect)},
		{"rules add direct", "/api/diagnostics/rules/apply", `{"direct_domains":["keep.example","new.example"],"apply":false}`},
		{"rules clear direct", "/api/diagnostics/rules/apply", `{"direct_domains":[],"apply":false}`},
		{"rules apply add direct", "/api/diagnostics/rules/apply", `{"direct_domains":["new.example"]}`},
	}
	for _, c := range cases {
		rec := serveGate(srv, http.MethodPost, c.path, c.body)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s: want 403, got %d %s", c.name, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "gate-secret") {
			t.Fatalf("%s leaked credentials: %s", c.name, rec.Body.String())
		}
	}
	assertGatedDiagnosticsKept(t, cfg, 1)
}

func TestTunEnableRejectedWhenAdvancedOff(t *testing.T) {
	cfg := setupDiagnosticsGateEnv(t, store.Diagnostics{DNSPolicy: store.DNSPolicyOff})
	srv := NewInProcessServer()

	rec := serveGate(srv, http.MethodPost, "/api/diagnostics", `{"dns_policy":"off","tun_enabled":true}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("enable tun: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	if st := loadGateStore(t, cfg); st.Revision != 1 || st.Diagnostics.TunEnabled {
		t.Fatalf("tun enabled while gated: rev=%d %+v", st.Revision, st.Diagnostics)
	}
}

func TestUngatedDiagnosticsAllowedWhenAdvancedOff(t *testing.T) {
	cfg := setupDiagnosticsGateEnv(t, savedGatedDiagnostics())
	srv := NewInProcessServer()

	d := savedGatedDiagnostics()
	d.FlushConnectionsAfterReload = true
	d.DirectDomains = []string{" KEEP.example "}
	if rec := serveGate(srv, http.MethodPost, "/api/diagnostics", diagnosticsBody(t, d)); rec.Code != http.StatusOK {
		t.Fatalf("diagnostics: %d %s", rec.Code, rec.Body.String())
	}
	assertGatedDiagnosticsKept(t, cfg, 2)

	rec := serveGate(srv, http.MethodPost, "/api/diagnostics/rules/apply",
		`{"dns_policy":"cloudflare","route_domains":["route.example"],"apply":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("rules apply: %d %s", rec.Code, rec.Body.String())
	}
	assertGatedDiagnosticsKept(t, cfg, 3)
	if st := loadGateStore(t, cfg); st.Diagnostics.DNSPolicy != store.DNSPolicyCloudflare {
		t.Fatalf("dns policy not saved: %+v", st.Diagnostics)
	}

	rec = serveGate(srv, http.MethodGet, "/api/diagnostics", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), gateDirectDomain) {
		t.Fatalf("read-only diagnostics: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "gate-secret") {
		t.Fatalf("credentials in diagnostics: %s", rec.Body.String())
	}
}

func TestTunAndDirectDomainsAllowedWhenAdvancedOn(t *testing.T) {
	cfg := setupDiagnosticsGateEnv(t, store.Diagnostics{DNSPolicy: store.DNSPolicyOff})
	srv := NewInProcessServer()
	setAdvanced(t, srv, true)

	if rec := serveGate(srv, http.MethodPost, "/api/diagnostics", diagnosticsBody(t, savedGatedDiagnostics())); rec.Code != http.StatusOK {
		t.Fatalf("diagnostics: %d %s", rec.Code, rec.Body.String())
	}
	assertGatedDiagnosticsKept(t, cfg, 3)

	rec := serveGate(srv, http.MethodPost, "/api/diagnostics/rules/apply",
		`{"direct_domains":["keep.example","new.example"],"apply":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("rules apply: %d %s", rec.Code, rec.Body.String())
	}
	if st := loadGateStore(t, cfg); !slices.Equal(st.Diagnostics.DirectDomains, []string{gateDirectDomain, "new.example"}) {
		t.Fatalf("direct domains not saved: %+v", st.Diagnostics.DirectDomains)
	}
}

func TestAdvancedOffOmitsCompiledTunDirectResidential(t *testing.T) {
	cfg := setupDiagnosticsGateEnv(t, savedGatedDiagnostics())
	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	st := loadGateStore(t, cfg)
	res := store.DefaultResidentialSlots()
	res.Slots[0].URI = gateSlotURI
	st.Residential = res
	st.Diagnostics.RouteDomains = []string{"route.example"}
	if err := st.Save(e.storePath, e.lockPath, st.Revision); err != nil {
		t.Fatal(err)
	}

	srv := NewInProcessServer()
	t.Setenv("PROXYCTL_CORE", "")
	t.Setenv("PATH", t.TempDir())

	assertSavedAdvancedIntent := func(t *testing.T) {
		t.Helper()
		got := loadGateStore(t, cfg)
		if !got.Diagnostics.TunEnabled || got.Diagnostics.TunStack != store.TunStackGVisor ||
			!slices.Equal(got.Diagnostics.DirectDomains, []string{gateDirectDomain}) ||
			got.Residential.Slots[0].URI != gateSlotURI {
			t.Fatalf("saved advanced intent changed: %+v res=%+v", got.Diagnostics, got.Residential)
		}
	}
	readRuntime := func(t *testing.T) string {
		t.Helper()
		b, err := os.ReadFile(e.configYAML)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	apply := func(t *testing.T) {
		t.Helper()
		if rec := serveGate(srv, http.MethodPost, "/api/apply", "{}"); rec.Code != http.StatusOK {
			t.Fatalf("apply: %d %s", rec.Code, rec.Body.String())
		}
	}

	// Default advanced off: saved intent must not appear in compiled runtime.
	off, err := e.compile(loadGateStore(t, cfg))
	if err != nil {
		t.Fatal(err)
	}
	assertAdvancedOffRuntimeYAML(t, string(off))
	assertSavedAdvancedIntent(t)

	setAdvanced(t, srv, true)
	apply(t)
	onYAML := readRuntime(t)
	for _, want := range []string{"tun:", "DOMAIN-SUFFIX," + gateDirectDomain + ",DIRECT", "res:slot1", store.GroupResidential, "MATCH,"} {
		if !strings.Contains(onYAML, want) {
			t.Fatalf("advanced-on apply missing %q:\n%s", want, onYAML)
		}
	}
	if strings.Contains(onYAML, "MATCH,DIRECT") {
		t.Fatalf("advanced-on apply has MATCH,DIRECT:\n%s", onYAML)
	}
	assertSavedAdvancedIntent(t)

	setAdvanced(t, srv, false)
	apply(t)
	assertAdvancedOffRuntimeYAML(t, readRuntime(t))
	assertSavedAdvancedIntent(t)
	if loadGateStore(t, cfg).AdvancedFeatures {
		t.Fatal("advanced remained on after toggle off")
	}

	setAdvanced(t, srv, true)
	apply(t)
	restored := readRuntime(t)
	for _, want := range []string{"tun:", "DOMAIN-SUFFIX," + gateDirectDomain + ",DIRECT", "res:slot1"} {
		if !strings.Contains(restored, want) {
			t.Fatalf("turning advanced back on did not restore %q:\n%s", want, restored)
		}
	}
	assertSavedAdvancedIntent(t)
}

func assertAdvancedOffRuntimeYAML(t *testing.T, out string) {
	t.Helper()
	for _, bad := range []string{"tun:", ",DIRECT", "res:slot", store.GroupResidential, "MATCH,DIRECT"} {
		if strings.Contains(out, bad) {
			t.Fatalf("advanced-off runtime contains %q:\n%s", bad, out)
		}
	}
	if !strings.Contains(out, "MATCH,") || strings.Contains(out, "MATCH,DIRECT") {
		t.Fatalf("advanced-off runtime lost MATCH fail-closed rules:\n%s", out)
	}
}

func TestTunCapabilitiesRejectedWhenAdvancedOff(t *testing.T) {
	cfg := setupDiagnosticsGateEnv(t, store.Diagnostics{DNSPolicy: store.DNSPolicyOff})
	srv := NewInProcessServer()

	rec := serveGate(srv, http.MethodGet, "/api/tun/capabilities", "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("tun capabilities: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "gate-secret") {
		t.Fatalf("tun capabilities leaked credentials: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"likely_ready"`) || strings.Contains(rec.Body.String(), `"dev_net_tun"`) {
		t.Fatalf("tun capabilities ran while gated: %s", rec.Body.String())
	}
	if st := loadGateStore(t, cfg); st.Revision != 1 || st.Diagnostics.TunEnabled {
		t.Fatalf("tun capabilities enabled TUN while gated: rev=%d %+v", st.Revision, st.Diagnostics)
	}
}

func TestTunCapabilitiesAllowedWhenAdvancedOn(t *testing.T) {
	setupDiagnosticsGateEnv(t, store.Diagnostics{DNSPolicy: store.DNSPolicyOff})
	srv := NewInProcessServer()
	setAdvanced(t, srv, true)

	rec := serveGate(srv, http.MethodGet, "/api/tun/capabilities", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("tun capabilities: want 200, got %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"os"`) {
		t.Fatalf("tun capabilities missing os: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "gate-secret") {
		t.Fatalf("tun capabilities leaked credentials: %s", rec.Body.String())
	}
}

func TestAdvancedOffDoesNotEnableTun(t *testing.T) {
	cfg := setupDiagnosticsGateEnv(t, store.Diagnostics{DNSPolicy: store.DNSPolicyOff})
	srv := NewInProcessServer()
	setAdvanced(t, srv, true)
	setAdvanced(t, srv, false)

	st := loadGateStore(t, cfg)
	if st.Revision != 3 || st.Diagnostics.TunEnabled || len(st.Diagnostics.DirectDomains) != 0 {
		t.Fatalf("toggling advanced changed tun/direct: rev=%d %+v", st.Revision, st.Diagnostics)
	}
	if st.AdvancedFeatures {
		t.Fatal("advanced remained on after toggle off")
	}
	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	out, err := e.compile(st)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "tun:") || strings.Contains(string(out), ",DIRECT") {
		t.Fatalf("toggling advanced enabled tun/direct:\n%s", out)
	}
}
