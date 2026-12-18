package compiler

import (
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

// Production profile listeners set proxy to a dedicated group/REJECT; mihomo routes
// that inbound only through the listener proxy (global rules/DIRECT whitelist do not apply).
func TestCompileManagedProfileNoLoopbackDirectRules(t *testing.T) {
	s := testProfileStoreFixture(t)
	if err := s.SetRoute("tr_a", "ex_shared"); err != nil {
		t.Fatal(err)
	}
	ch, err := s.UpsertChain("chain-a", []string{"tr_a", "ex_shared"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateProfile(store.BrowserProfile{Name: "iso", ChainID: ch.ID, Port: 18111}); err != nil {
		t.Fatal(err)
	}
	s.Diagnostics.DirectDomains = []string{"localhost", "cn.example"}

	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatal(err)
	}
	txt := string(out)
	for _, bad := range []string{
		"IP-CIDR,127.0.0.0/8,DIRECT",
		"IP-CIDR6,::1/128,DIRECT",
		"DOMAIN,127.0.0.1,DIRECT",
		"DOMAIN-SUFFIX,127.0.0.1,DIRECT",
	} {
		if strings.Contains(txt, bad) {
			t.Fatalf("compiled config must not contain loopback DIRECT rule %q:\n%s", bad, txt)
		}
	}

	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	listeners, _ := doc["listeners"].([]any)
	if len(listeners) == 0 {
		t.Fatal("expected profile listeners")
	}
	for i, raw := range listeners {
		m, _ := raw.(map[string]any)
		proxy, _ := m["proxy"].(string)
		if strings.EqualFold(proxy, "DIRECT") {
			t.Fatalf("listeners[%d].proxy=%q", i, proxy)
		}
		if proxy == "" {
			t.Fatalf("listeners[%d] must pin outbound proxy (not rule-based routing)", i)
		}
	}
}

func TestNormalizeDirectDomainsRejectsLoopbackIPLiterals(t *testing.T) {
	for _, raw := range []string{"127.0.0.1", "::1", "127.0.0.1:8080"} {
		if _, err := store.NormalizeDirectDomains([]string{raw}); err == nil {
			t.Fatalf("NormalizeDirectDomains(%q) = nil, want error", raw)
		}
	}
	if _, err := store.NormalizeDirectDomains([]string{"localhost"}); err != nil {
		t.Fatalf("localhost domain whitelist allowed: %v", err)
	}
}