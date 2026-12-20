package compiler

import (
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/store"
)

const (
	advancedDirectDomain = "keep.example"
	advancedSlotURI      = "socks5h://u:p@203.0.113.9:1080"
)

func advancedIntentStore(t *testing.T) store.Store {
	t.Helper()
	s := store.NewEmpty()
	s.Sources = []store.Source{{
		ID: "src",
		Nodes: []store.Node{{
			ID: "n1", Name: "e", Type: "ss",
			Config: map[string]any{
				"type": "ss", "server": "203.0.113.1", "port": 8388,
				"cipher": "aes-128-gcm", "password": "x",
			},
		}},
	}}
	if err := s.SelectNode("n1"); err != nil {
		t.Fatal(err)
	}
	s.Diagnostics.TunEnabled = true
	s.Diagnostics.TunStack = store.TunStackGVisor
	s.Diagnostics.DirectDomains = []string{advancedDirectDomain}
	s.Diagnostics.RouteDomains = []string{"route.example"}
	res := store.DefaultResidentialSlots()
	res.Slots[0].URI = advancedSlotURI
	s.Residential = res
	return s
}

func assertIntentPreserved(t *testing.T, s store.Store) {
	t.Helper()
	if !s.Diagnostics.TunEnabled || s.Diagnostics.TunStack != store.TunStackGVisor {
		t.Fatalf("tun intent changed: %+v", s.Diagnostics)
	}
	if len(s.Diagnostics.DirectDomains) != 1 || s.Diagnostics.DirectDomains[0] != advancedDirectDomain {
		t.Fatalf("direct intent changed: %v", s.Diagnostics.DirectDomains)
	}
	if len(s.Diagnostics.RouteDomains) != 1 || s.Diagnostics.RouteDomains[0] != "route.example" {
		t.Fatalf("route domain intent changed: %v", s.Diagnostics.RouteDomains)
	}
	if s.Residential.Slots[0].URI != advancedSlotURI {
		t.Fatalf("residential intent changed: %+v", s.Residential.Slots[0])
	}
}

func assertAdvancedOffYAML(t *testing.T, out []byte, wantMatch string) {
	t.Helper()
	text := string(out)
	for _, bad := range []string{"\ntun:", "DIRECT", "res:slot", store.GroupResidential, "MATCH,DIRECT"} {
		if strings.Contains(text, bad) {
			t.Fatalf("advanced-off YAML contains %q:\n%s", bad, text)
		}
	}
	if !strings.Contains(text, wantMatch) {
		t.Fatalf("advanced-off YAML missing %s:\n%s", wantMatch, text)
	}
}

func assertAdvancedOnYAML(t *testing.T, out []byte) {
	t.Helper()
	text := string(out)
	for _, want := range []string{
		"tun:",
		"DOMAIN-SUFFIX," + advancedDirectDomain + ",DIRECT",
		"res:slot1",
		store.GroupResidential,
		"MATCH,ROUTE",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("advanced-on YAML missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "MATCH,DIRECT") {
		t.Fatalf("advanced-on YAML has MATCH,DIRECT:\n%s", text)
	}
}

func TestCompileAdvancedOffOmitsSavedTunDirectResidential(t *testing.T) {
	s := advancedIntentStore(t)
	if s.AdvancedFeatures {
		t.Fatal("fixture must start with advanced off")
	}
	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatal(err)
	}
	assertIntentPreserved(t, s)
	assertAdvancedOffYAML(t, out, "MATCH,ROUTE")
}

func TestCompileAdvancedOnIncludesSavedTunDirectResidential(t *testing.T) {
	s := advancedIntentStore(t)
	s.AdvancedFeatures = true
	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatal(err)
	}
	assertIntentPreserved(t, s)
	assertAdvancedOnYAML(t, out)
}

func TestCompileAdvancedToggleRestoresSavedRuntime(t *testing.T) {
	s := advancedIntentStore(t)
	off, err := Compile(s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	assertAdvancedOffYAML(t, off, "MATCH,ROUTE")

	s.AdvancedFeatures = true
	on, err := Compile(s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	assertAdvancedOnYAML(t, on)

	s.AdvancedFeatures = false
	offAgain, err := Compile(s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	assertIntentPreserved(t, s)
	assertAdvancedOffYAML(t, offAgain, "MATCH,ROUTE")
}

func TestCompileAdvancedOffEmptyRouteMatchReject(t *testing.T) {
	s := store.NewEmpty()
	s.Diagnostics.TunEnabled = true
	s.Diagnostics.DirectDomains = []string{advancedDirectDomain}
	res := store.DefaultResidentialSlots()
	res.Slots[0].URI = advancedSlotURI
	s.Residential = res
	out, err := Compile(s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	assertAdvancedOffYAML(t, out, "MATCH,REJECT")
}

func TestCompileAdvancedOffIgnoresTunWithoutRoute(t *testing.T) {
	s := store.NewEmpty()
	s.Diagnostics.TunEnabled = true
	if _, err := Compile(s, Options{}); err != nil {
		t.Fatalf("advanced off must compile saved TUN without a route: %v", err)
	}
	s.AdvancedFeatures = true
	if _, err := Compile(s, Options{}); err == nil {
		t.Fatal("advanced on must still require a route for TUN")
	}
}

func TestBuildRulesAdvancedOffOmitsDirectWhitelist(t *testing.T) {
	rules, err := BuildRules(true, true, false, store.Diagnostics{
		DirectDomains: []string{advancedDirectDomain},
		RouteDomains:  []string{"route.example"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || rules[0] != "MATCH,ROUTE" {
		t.Fatalf("rules=%v", rules)
	}
}

func TestTunBlockRequiresAdvanced(t *testing.T) {
	d := store.Diagnostics{TunEnabled: true, TunStack: store.TunStackSystem}
	if TunBlock(false, d) != nil {
		t.Fatal("TunBlock emitted TUN while advanced is off")
	}
	if TunBlock(true, d) == nil {
		t.Fatal("TunBlock omitted TUN while advanced is on")
	}
}
