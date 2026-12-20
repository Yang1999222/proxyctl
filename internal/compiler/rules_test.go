package compiler

import (
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

func TestBuildRulesDirectWhitelist(t *testing.T) {
	rules, err := BuildRules(true, false, true, store.Diagnostics{DirectDomains: []string{"cn.example", "*.local"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 3 || rules[2] != "MATCH,ROUTE" {
		t.Fatalf("rules=%v", rules)
	}
	if !strings.Contains(rules[0], "DIRECT") {
		t.Fatalf("rules=%v", rules)
	}
}

func TestCompileWithDirectDomains(t *testing.T) {
	s := store.NewEmpty()
	s.AdvancedFeatures = true
	s.Diagnostics.DirectDomains = []string{"direct.test"}
	s.Sources = []store.Source{{
		ID: "src",
		Nodes: []store.Node{{
			ID: "n1", Name: "e", Type: "ss",
			Config: map[string]any{"type": "ss", "server": "203.0.113.1", "port": 1, "cipher": "aes-128-gcm", "password": "x"},
		}},
	}}
	if err := s.SelectNode("n1"); err != nil {
		t.Fatal(err)
	}
	out, err := Compile(s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "DOMAIN-SUFFIX,direct.test,DIRECT") {
		t.Fatalf("missing direct rule:\n%s", out)
	}
	if strings.Contains(string(out), "MATCH,DIRECT") {
		t.Fatal("MATCH,DIRECT")
	}
	var doc map[string]any
	_ = yaml.Unmarshal(out, &doc)
}

func TestBuildRulesRejectsDirectMode(t *testing.T) {
	_, err := BuildRules(true, false, true, store.Diagnostics{RuleMode: "direct"})
	if err == nil {
		t.Fatal("expected direct mode rejection")
	}
}

func TestBuildRulesNoRouteIgnoresGlobalAndDirectWhitelist(t *testing.T) {
	rules, err := BuildRules(false, false, false, store.Diagnostics{
		RuleMode:      store.RuleModeGlobal,
		DirectDomains: []string{"direct.test"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) == 0 || rules[len(rules)-1] != "MATCH,REJECT" {
		t.Fatalf("rules=%v", rules)
	}
	for _, line := range rules {
		if line == "MATCH,DIRECT" || strings.Contains(line, "DIRECT") {
			t.Fatalf("empty route leaked DIRECT in %v", rules)
		}
	}
}
