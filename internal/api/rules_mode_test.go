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

func TestRulesApplyRejectsDirectMode(t *testing.T) {
	cfg := setupDiagnosticsGateEnv(t, store.Diagnostics{DNSPolicy: store.DNSPolicyOff})
	srv := NewInProcessServer()

	rec := serveGate(srv, http.MethodPost, "/api/diagnostics/rules/apply", `{"rule_mode":"direct","apply":false}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "直连") {
		t.Fatalf("missing direct-mode error: %s", rec.Body.String())
	}
	if st := loadGateStore(t, cfg); st.Revision != 1 || st.Diagnostics.RuleMode == "direct" {
		t.Fatalf("direct mode persisted: rev=%d %+v", st.Revision, st.Diagnostics)
	}

	rec = serveGate(srv, http.MethodPost, "/api/diagnostics", `{"dns_policy":"off","static_ip":false,"rule_mode":"direct"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("diagnostics direct: want 400, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestRulesApplyGlobalModeKeepsMatchRejectWithoutRoute(t *testing.T) {
	cfg, state, _ := testsandbox.Setenv(t)
	st := store.Store{
		Version: 1, Revision: 1, Port: 17890, AutoPort: true,
		Auth:        store.Auth{Username: "u", Password: "gate-secret"},
		Diagnostics: store.Diagnostics{DNSPolicy: store.DNSPolicyOff},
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

	srv := NewInProcessServer()
	rec := serveGate(srv, http.MethodPost, "/api/diagnostics/rules/apply", `{"rule_mode":"global"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("apply global: %d %s", rec.Code, rec.Body.String())
	}
	got := loadGateStore(t, cfg)
	if got.Diagnostics.RuleMode != store.RuleModeGlobal {
		t.Fatalf("rule_mode=%s", got.Diagnostics.RuleMode)
	}
	yamlBytes, err := os.ReadFile(paths.ConfigYAML(state))
	if err != nil {
		t.Fatal(err)
	}
	text := string(yamlBytes)
	if !strings.Contains(text, "MATCH,REJECT") {
		t.Fatalf("expected MATCH,REJECT:\n%s", text)
	}
	if strings.Contains(text, "MATCH,DIRECT") || strings.Contains(text, "mode: direct") {
		t.Fatalf("direct fallback leaked:\n%s", text)
	}
	if !strings.Contains(text, "mode: rule") {
		t.Fatalf("no-route compile must stay mode=rule:\n%s", text)
	}
}

func TestDiagnosticsPostPreservesRuleModeWhenOmitted(t *testing.T) {
	cfg := setupDiagnosticsGateEnv(t, store.Diagnostics{DNSPolicy: store.DNSPolicyOff, RuleMode: store.RuleModeGlobal})
	srv := NewInProcessServer()
	rec := serveGate(srv, http.MethodPost, "/api/diagnostics", `{"dns_policy":"off","static_ip":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("diagnostics: %d %s", rec.Code, rec.Body.String())
	}
	if st := loadGateStore(t, cfg); st.Diagnostics.RuleMode != store.RuleModeGlobal {
		t.Fatalf("rule_mode wiped: %+v", st.Diagnostics)
	}
}
