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