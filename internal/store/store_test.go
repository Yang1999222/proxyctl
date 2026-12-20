package store

import (
	"path/filepath"
	"testing"
)

func TestSaveLoadRevisionConflict(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sources.json")
	lock := filepath.Join(dir, "store.lock")

	s := NewEmpty()
	if err := s.Save(path, lock, 0); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Revision != 1 {
		t.Fatalf("revision=%d", loaded.Revision)
	}

	other := loaded
	other.Selected = "x"
	if err := other.Save(path, lock, loaded.Revision); err != nil {
		t.Fatal(err)
	}
	stale := loaded
	stale.Selected = "y"
	if err := stale.Save(path, lock, loaded.Revision); err == nil {
		t.Fatal("expected revision conflict")
	}
}

func TestNormalizeRouteFromSelected(t *testing.T) {
	s := NewEmpty()
	s.Sources = []Source{{
		ID: "src",
		Nodes: []Node{{
			ID: "n1", Name: "exit", Type: "ss",
			Config: map[string]any{"server": "203.0.113.1", "port": 8388},
		}},
	}}
	if err := s.SelectNode("n1"); err != nil {
		t.Fatal(err)
	}
	s.RouteHops = nil
	if err := s.NormalizeRoute(); err != nil {
		t.Fatal(err)
	}
	if len(s.RouteHops) != 1 || s.RouteHops[0].NodeID != "n1" {
		t.Fatalf("hops=%+v", s.RouteHops)
	}
}

func TestSetRouteTwoHop(t *testing.T) {
	s := NewEmpty()
	s.Sources = []Source{{
		ID: "src",
		Nodes: []Node{
			{ID: "a", Name: "t", Type: "ss", Config: map[string]any{"server": "203.0.113.1", "port": 1}},
			{ID: "b", Name: "e", Type: "ss", Config: map[string]any{"server": "203.0.113.2", "port": 2}},
		},
	}}
	if err := s.SetRoute("a", "b"); err != nil {
		t.Fatal(err)
	}
	if len(s.RouteHops) != 2 || s.Selected != "b" {
		t.Fatalf("hops=%+v sel=%s", s.RouteHops, s.Selected)
	}
	if err := s.SetRoute("b", "b"); err == nil {
		t.Fatal("expected same-node error")
	}
}

func TestDiagnosticsNormalize(t *testing.T) {
	d := Diagnostics{DNSPolicy: "off", BoundIPv4: "203.0.113.1"}
	if err := d.NormalizeDiagnostics(); err != nil {
		t.Fatal(err)
	}
	if d.DNSPolicy != DNSPolicyOff {
		t.Fatalf("dns=%s", d.DNSPolicy)
	}
	d3 := Diagnostics{TunEnabled: true, TunStack: "nope"}
	if err := d3.NormalizeDiagnostics(); err == nil {
		t.Fatal("bad tun stack")
	}
	d2 := Diagnostics{DNSPolicy: "nope"}
	if err := d2.NormalizeDiagnostics(); err == nil {
		t.Fatal("expected bad dns")
	}
	dMode := Diagnostics{DNSPolicy: "off"}
	if err := dMode.NormalizeDiagnostics(); err != nil {
		t.Fatal(err)
	}
	if dMode.RuleMode != RuleModeRule {
		t.Fatalf("default rule_mode=%s", dMode.RuleMode)
	}
	dDirect := Diagnostics{DNSPolicy: "off", RuleMode: "direct"}
	if err := dDirect.NormalizeDiagnostics(); err == nil {
		t.Fatal("expected direct mode rejection")
	}
	if w := IPRuleWarning(Diagnostics{StaticIP: true, BoundIPv4: "1.2.3.4"}, "5.6.7.8"); w == "" {
		t.Fatal("expected warning")
	}
}

func TestBlockedLoopback(t *testing.T) {
	n := Node{Config: map[string]any{"server": "127.0.0.1"}}
	if BlockedReason(n) == "" {
		t.Fatal("expected loopback block")
	}
	n.Config["server"] = "203.0.113.9"
	if BlockedReason(n) != "" {
		t.Fatal("public should pass")
	}
}

func TestNodeIDStable(t *testing.T) {
	cfg := map[string]any{"password": "secret"}
	a := NodeID("ss", "1.2.3.4", 8388, cfg)
	b := NodeID("ss", "1.2.3.4", 8388, cfg)
	if a != b || a[:2] != "n_" {
		t.Fatalf("%s vs %s", a, b)
	}
}
