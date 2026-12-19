package compiler

import (
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

func TestCompileSingleHop(t *testing.T) {
	s := store.NewEmpty()
	s.Sources = []store.Source{{
		ID: "src", Name: "src",
		Nodes: []store.Node{{
			ID: "n_abc", Name: "exit", Type: "ss",
			Config: map[string]any{
				"name": "exit", "type": "ss", "server": "203.0.113.1",
				"port": 8388, "cipher": "aes-128-gcm", "password": "secret",
			},
		}},
	}}
	if err := s.SelectNode("n_abc"); err != nil {
		t.Fatal(err)
	}
	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "DIRECT") {
		t.Fatal("DIRECT leaked")
	}
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["bind-address"] != "127.0.0.1" || doc["allow-lan"] != false {
		t.Fatalf("bind/allow-lan")
	}
	dns, _ := doc["dns"].(map[string]any)
	if dns["enable"] != false {
		t.Fatalf("dns.enable=%v", dns["enable"])
	}
	rules, _ := doc["rules"].([]any)
	if len(rules) != 1 || rules[0] != "MATCH,ROUTE" {
		t.Fatalf("rules=%v", rules)
	}
	proxies, _ := doc["proxies"].([]any)
	p0, _ := proxies[0].(map[string]any)
	if p0["name"] != "src:exit" {
		t.Fatalf("hop name=%v", p0["name"])
	}
	if p0["server"] != "203.0.113.1" {
		t.Fatalf("server hostname changed=%v", p0["server"])
	}
}

func TestCompilePreservesServerHostname(t *testing.T) {
	s := store.NewEmpty()
	s.Sources = []store.Source{{
		ID: "src", Name: "src",
		Nodes: []store.Node{{
			ID: "n_dns", Name: "dns-node", Type: "ss",
			Config: map[string]any{
				"name": "dns-node", "type": "ss", "server": "node.example.test",
				"port": 8388, "cipher": "aes-128-gcm", "password": "secret",
			},
		}},
	}}
	if err := s.SelectNode("n_dns"); err != nil {
		t.Fatal(err)
	}
	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "node.example.test") {
		t.Fatalf("hostname not preserved:\n%s", out)
	}
}

func TestCompileTwoHopDialerProxy(t *testing.T) {
	s := store.NewEmpty()
	mk := func(id, name string) store.Node {
		return store.Node{
			ID: id, Name: name, Type: "ss",
			Config: map[string]any{
				"name": name, "type": "ss", "server": map[string]string{"n_tr": "203.0.113.2", "n_ex": "203.0.113.3"}[id],
				"port": 8388, "cipher": "aes-128-gcm", "password": "secret",
			},
		}
	}
	s.Sources = []store.Source{{
		ID: "src", Name: "src",
		Nodes: []store.Node{mk("n_tr", "transit"), mk("n_ex", "exit")},
	}}
	if err := s.SetRoute("n_tr", "n_ex"); err != nil {
		t.Fatal(err)
	}
	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	proxies, _ := doc["proxies"].([]any)
	if len(proxies) != 2 {
		t.Fatalf("proxies len=%d", len(proxies))
	}
	p1, _ := proxies[1].(map[string]any)
	if p1["name"] != "src:exit" || p1["dialer-proxy"] != "src:transit" {
		t.Fatalf("hop1=%v", p1)
	}
	groups, _ := doc["proxy-groups"].([]any)
	g0, _ := groups[0].(map[string]any)
	px, _ := g0["proxies"].([]any)
	if len(px) != 1 || px[0] != "src:exit" {
		t.Fatalf("ROUTE members=%v", px)
	}
}

func TestCompileThreeHopDialerProxy(t *testing.T) {
	s := store.NewEmpty()
	mk := func(id, srv string) store.Node {
		return store.Node{
			ID: id, Name: id, Type: "ss",
			Config: map[string]any{
				"type": "ss", "server": srv, "port": 8388,
				"cipher": "aes-128-gcm", "password": "secret",
			},
		}
	}
	s.Sources = []store.Source{{
		ID: "src", Name: "src",
		Nodes: []store.Node{
			mk("h0", "203.0.113.10"),
			mk("h1", "203.0.113.11"),
			mk("h2", "203.0.113.12"),
		},
	}}
	if err := s.SetRouteHops([]string{"h0", "h1", "h2"}); err != nil {
		t.Fatal(err)
	}
	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	proxies, _ := doc["proxies"].([]any)
	if len(proxies) != 3 {
		t.Fatalf("proxies len=%d", len(proxies))
	}
	p2, _ := proxies[2].(map[string]any)
	if p2["name"] != "src:h2" || p2["dialer-proxy"] != "src:h1" {
		t.Fatalf("hop2=%v", p2)
	}
}

func TestCompileEmptyRouteReject(t *testing.T) {
	s := store.NewEmpty()
	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "MATCH,REJECT") {
		t.Fatalf("%s", out)
	}
	if strings.Contains(string(out), "DIRECT") {
		t.Fatal("DIRECT leaked")
	}
}

func TestCompileRejectsDirectMode(t *testing.T) {
	s := store.NewEmpty()
	s.Diagnostics.RuleMode = "direct"
	if _, err := Compile(s, Options{}); err == nil {
		t.Fatal("expected direct mode rejection")
	}
}

func TestCompileNoRouteKeepsMatchRejectInGlobalMode(t *testing.T) {
	s := store.NewEmpty()
	s.Diagnostics.RuleMode = store.RuleModeGlobal
	s.Diagnostics.DirectDomains = []string{"direct.test"}
	out, err := Compile(s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "MATCH,REJECT") {
		t.Fatalf("expected MATCH,REJECT:\n%s", text)
	}
	if strings.Contains(text, "MATCH,DIRECT") || strings.Contains(text, "mode: direct") {
		t.Fatalf("direct fallback leaked:\n%s", text)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["mode"] != "rule" {
		t.Fatalf("empty route must stay mode=rule, got %v", doc["mode"])
	}
	rules, _ := doc["rules"].([]any)
	if len(rules) == 0 || rules[len(rules)-1] != "MATCH,REJECT" {
		t.Fatalf("empty route rules=%v", rules)
	}
}

func TestCompileGlobalModeNeverDirect(t *testing.T) {
	s := store.NewEmpty()
	s.Diagnostics.RuleMode = store.RuleModeGlobal
	s.Diagnostics.DirectDomains = []string{"direct.test"}
	s.Sources = []store.Source{{
		ID: "src",
		Nodes: []store.Node{{
			ID: "n1", Name: "exit", Type: "ss",
			Config: map[string]any{
				"type": "ss", "server": "203.0.113.1", "port": 8388,
				"cipher": "aes-128-gcm", "password": "x",
			},
		}},
	}}
	if err := s.SelectNode("n1"); err != nil {
		t.Fatal(err)
	}
	out, err := Compile(s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if strings.Contains(text, "DIRECT") || strings.Contains(text, "mode: direct") {
		t.Fatalf("global mode leaked DIRECT:\n%s", text)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["mode"] != "global" {
		t.Fatalf("mode=%v", doc["mode"])
	}
	groups, _ := doc["proxy-groups"].([]any)
	foundGlobal := false
	for _, g := range groups {
		m, _ := g.(map[string]any)
		if m["name"] != "GLOBAL" {
			continue
		}
		foundGlobal = true
		proxies, _ := m["proxies"].([]any)
		if len(proxies) != 1 || proxies[0] != store.GroupName {
			t.Fatalf("GLOBAL proxies=%v", proxies)
		}
	}
	if !foundGlobal {
		t.Fatal("missing GLOBAL group")
	}
}

func TestCompileDNSListenNeverNonLoopback(t *testing.T) {
	for _, policy := range []string{store.DNSPolicyOff, store.DNSPolicySystem, store.DNSPolicyCloudflare, store.DNSPolicyGoogle} {
		s := store.NewEmpty()
		s.Diagnostics.DNSPolicy = policy
		out, err := Compile(s, Options{})
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := yaml.Unmarshal(out, &doc); err != nil {
			t.Fatal(err)
		}
		dns, _ := doc["dns"].(map[string]any)
		if err := assertDNSListenLoopback(dns); err != nil {
			t.Fatalf("policy %s: %v", policy, err)
		}
		if listen, ok := dns["listen"]; ok && listen != nil && listen != "" {
			t.Fatalf("policy %s opened dns.listen=%v", policy, listen)
		}
	}
	if err := assertDNSListenLoopback(map[string]any{"listen": "0.0.0.0:1053"}); err == nil {
		t.Fatal("expected non-loopback DNS listen rejection")
	}
	if err := assertDNSListenLoopback(map[string]any{"listen": ":1053"}); err == nil {
		t.Fatal("expected wildcard DNS listen rejection")
	}
	if err := assertDNSListenLoopback(map[string]any{"listen": "127.0.0.1:1053"}); err != nil {
		t.Fatal(err)
	}
}
