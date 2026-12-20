package compiler

import (
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

func TestDNSBlockPolicies(t *testing.T) {
	off := DNSBlock(store.Diagnostics{DNSPolicy: store.DNSPolicyOff})
	if off["enable"] != false {
		t.Fatalf("off=%v", off)
	}
	cf := DNSBlock(store.Diagnostics{DNSPolicy: store.DNSPolicyCloudflare})
	if cf["enable"] != true {
		t.Fatal("cloudflare should enable dns")
	}
	ns, _ := cf["nameserver"].([]any)
	if len(ns) == 0 || !strings.Contains(ns[0].(string), "1.1.1.1") {
		t.Fatalf("nameserver=%v", ns)
	}
}

func TestCompileWithCloudflareDNS(t *testing.T) {
	s := store.NewEmpty()
	s.Diagnostics.DNSPolicy = store.DNSPolicyCloudflare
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
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	dns, _ := doc["dns"].(map[string]any)
	if dns["enable"] != true {
		t.Fatalf("dns=%v", dns)
	}
}

func TestDefaultCompiledDNSEnableFalse(t *testing.T) {
	cases := []store.Diagnostics{
		{},
		{DNSPolicy: store.DNSPolicyOff},
		{DNSPolicy: "unknown-policy"},
	}
	for _, d := range cases {
		s := store.NewEmpty()
		s.Diagnostics = d
		out, err := Compile(s, Options{Controller: "mihomo.sock"})
		if err != nil {
			t.Fatalf("policy %q: %v", d.DNSPolicy, err)
		}
		var doc map[string]any
		if err := yaml.Unmarshal(out, &doc); err != nil {
			t.Fatal(err)
		}
		dns, _ := doc["dns"].(map[string]any)
		if dns["enable"] != false {
			t.Fatalf("policy %q dns.enable=%v want false", d.DNSPolicy, dns["enable"])
		}
		if listen, ok := dns["listen"]; ok && listen != nil && listen != "" {
			t.Fatalf("policy %q opened dns.listen=%v", d.DNSPolicy, listen)
		}
	}

	s := storeWithExitNode(t)
	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	dns, _ := doc["dns"].(map[string]any)
	if dns["enable"] != false {
		t.Fatalf("live route default dns.enable=%v", dns["enable"])
	}
}

func TestCompiledDNSListenOffLoopbackRejected(t *testing.T) {
	rejected := []string{
		"0.0.0.0:1053",
		":1053",
		"[::]:1053",
		"::",
		"8.8.8.8:53",
		"10.0.0.1:53",
		"192.168.1.1:1053",
		"localhost:1053",
		"[2001:db8::1]:53",
	}
	for _, listen := range rejected {
		if err := assertDNSListenLoopback(map[string]any{"listen": listen}); err == nil {
			t.Fatalf("listen %q: expected off-loopback rejection", listen)
		}
	}
	allowed := []any{
		nil,
		"",
		"127.0.0.1:1053",
		"127.0.0.2:53",
		"[::1]:1053",
	}
	for _, listen := range allowed {
		dns := map[string]any{}
		if listen != nil {
			dns["listen"] = listen
		}
		if err := assertDNSListenLoopback(dns); err != nil {
			t.Fatalf("listen %v: %v", listen, err)
		}
	}
	if err := assertDNSListenLoopback(nil); err != nil {
		t.Fatal(err)
	}
}

func TestCompilePoliciesNeverOpenNonLoopbackDNSListen(t *testing.T) {
	for _, policy := range []string{"", store.DNSPolicyOff, store.DNSPolicySystem, store.DNSPolicyCloudflare, store.DNSPolicyGoogle} {
		s := storeWithExitNode(t)
		s.Diagnostics.DNSPolicy = policy
		out, err := Compile(s, Options{Controller: "mihomo.sock"})
		if err != nil {
			t.Fatalf("policy %q: %v", policy, err)
		}
		var doc map[string]any
		if err := yaml.Unmarshal(out, &doc); err != nil {
			t.Fatal(err)
		}
		dns, _ := doc["dns"].(map[string]any)
		if err := assertDNSListenLoopback(dns); err != nil {
			t.Fatalf("policy %q: %v", policy, err)
		}
		if listen, ok := dns["listen"]; ok && listen != nil && listen != "" {
			t.Fatalf("policy %q opened dns.listen=%v", policy, listen)
		}
	}
}

func storeWithExitNode(t *testing.T) store.Store {
	t.Helper()
	s := store.NewEmpty()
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
	return s
}
