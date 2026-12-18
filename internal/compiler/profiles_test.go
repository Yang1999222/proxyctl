package compiler

import (
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

func testProfileStoreFixture(t *testing.T) store.Store {
	t.Helper()
	s := store.NewEmpty()
	s.Port = 17890
	mk := func(id, name, server string, port int) store.Node {
		return store.Node{
			ID:   id,
			Name: name,
			Type: "ss",
			Config: map[string]any{
				"name":     name,
				"type":     "ss",
				"server":   server,
				"port":     port,
				"cipher":   "aes-128-gcm",
				"password": "secret",
			},
		}
	}
	s.Sources = []store.Source{{
		ID:   "src",
		Name: "src",
		Nodes: []store.Node{
			mk("tr_a", "transit-a", "203.0.113.10", 8388),
			mk("tr_b", "transit-b", "203.0.113.11", 8389),
			mk("ex_shared", "shared-exit", "203.0.113.20", 8390),
			mk("n_dir", "US-DIRECT-Node", "203.0.113.21", 8391),
		},
	}}
	return s
}

func TestCompileConcurrentProfilesSharedExitDisjointDialerProxy(t *testing.T) {
	s := testProfileStoreFixture(t)
	chA, err := s.UpsertChain("chain-a", []string{"tr_a", "ex_shared"})
	if err != nil {
		t.Fatal(err)
	}
	chB, err := s.UpsertChain("chain-b", []string{"tr_b", "ex_shared"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetRoute("tr_a", "ex_shared"); err != nil {
		t.Fatal(err)
	}

	pA, err := s.CreateProfile(store.BrowserProfile{Name: "Profile A", ChainID: chA.ID, Port: 18101})
	if err != nil {
		t.Fatal(err)
	}
	pB, err := s.CreateProfile(store.BrowserProfile{Name: "Profile B", ChainID: chB.ID, Port: 18102})
	if err != nil {
		t.Fatal(err)
	}

	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	if strings.Contains(string(out), "DIRECT") {
		t.Fatalf("DIRECT leaked in compiled YAML:\n%s", out)
	}

	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}

	// Verify listeners
	listeners, ok := doc["listeners"].([]any)
	if !ok || len(listeners) != 2 {
		t.Fatalf("listeners=%v", doc["listeners"])
	}
	byListener := map[string]map[string]any{}
	for _, raw := range listeners {
		m, _ := raw.(map[string]any)
		name, _ := m["name"].(string)
		byListener[name] = m
	}
	lA := byListener[store.ProfileListenerName(pA.ID)]
	lB := byListener[store.ProfileListenerName(pB.ID)]
	if lA == nil || lB == nil {
		t.Fatalf("missing profile listeners: %+v", byListener)
	}
	if lA["listen"] != "127.0.0.1" || lA["port"] != 18101 || lA["proxy"] != store.ProfileGroupName(pA.ID) {
		t.Fatalf("unexpected listener A: %+v", lA)
	}
	if lB["listen"] != "127.0.0.1" || lB["port"] != 18102 || lB["proxy"] != store.ProfileGroupName(pB.ID) {
		t.Fatalf("unexpected listener B: %+v", lB)
	}

	// Verify disjoint cloned proxies & dialer-proxy for shared exit node
	proxies, _ := doc["proxies"].([]any)
	byProxy := map[string]map[string]any{}
	for _, raw := range proxies {
		m, _ := raw.(map[string]any)
		name, _ := m["name"].(string)
		byProxy[name] = m
	}
	aH0 := "p:" + pA.ID + ":h0:transit-a"
	aH1 := "p:" + pA.ID + ":h1:shared-exit"
	bH0 := "p:" + pB.ID + ":h0:transit-b"
	bH1 := "p:" + pB.ID + ":h1:shared-exit"
	if byProxy[aH0] == nil || byProxy[aH1] == nil || byProxy[bH0] == nil || byProxy[bH1] == nil {
		t.Fatalf("missing expected profile proxy clones in %v", byProxy)
	}
	if _, hasDP := byProxy[aH0]["dialer-proxy"]; hasDP {
		t.Fatalf("hop 0 of profile A must not have dialer-proxy: %+v", byProxy[aH0])
	}
	if byProxy[aH1]["dialer-proxy"] != aH0 {
		t.Fatalf("profile A exit dialer-proxy=%v, want %q", byProxy[aH1]["dialer-proxy"], aH0)
	}
	if byProxy[bH1]["dialer-proxy"] != bH0 {
		t.Fatalf("profile B exit dialer-proxy=%v, want %q", byProxy[bH1]["dialer-proxy"], bH0)
	}
	// Global exit proxy must remain intact and independent
	if byProxy["src:shared-exit"] == nil || byProxy["src:shared-exit"]["dialer-proxy"] != "src:transit-a" {
		t.Fatalf("global shared-exit altered: %+v", byProxy["src:shared-exit"])
	}
}

func TestCompileBrokenProfileChainFailClosedToReject(t *testing.T) {
	s := testProfileStoreFixture(t)
	chGood, err := s.UpsertChain("good", []string{"ex_shared"})
	if err != nil {
		t.Fatal(err)
	}
	chBroken, err := s.UpsertChain("broken", []string{"tr_a", "ex_shared"})
	if err != nil {
		t.Fatal(err)
	}

	pGood, err := s.CreateProfile(store.BrowserProfile{Name: "Good", ChainID: chGood.ID, Port: 18201})
	if err != nil {
		t.Fatal(err)
	}
	pBroken, err := s.CreateProfile(store.BrowserProfile{Name: "Broken", ChainID: chBroken.ID, Port: 18202})
	if err != nil {
		t.Fatal(err)
	}
	pUnbound, err := s.CreateProfile(store.BrowserProfile{Name: "Unbound", ChainID: "", Port: 18203})
	if err != nil {
		t.Fatal(err)
	}

	// Simulate chain deleted after profile creation
	if err := s.DeleteChain(chBroken.ID); err != nil {
		t.Fatal(err)
	}

	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatalf("Compile should not fail on broken profile chain: %v", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	listeners, _ := doc["listeners"].([]any)
	if len(listeners) != 3 {
		t.Fatalf("listeners len=%d, want 3", len(listeners))
	}
	byName := map[string]map[string]any{}
	for _, raw := range listeners {
		m, _ := raw.(map[string]any)
		byName[m["name"].(string)] = m
	}
	if byName[store.ProfileListenerName(pGood.ID)]["proxy"] != store.ProfileGroupName(pGood.ID) {
		t.Fatalf("good profile proxy=%v", byName[store.ProfileListenerName(pGood.ID)]["proxy"])
	}
	if byName[store.ProfileListenerName(pBroken.ID)]["proxy"] != "REJECT" {
		t.Fatalf("broken profile proxy=%v, want REJECT", byName[store.ProfileListenerName(pBroken.ID)]["proxy"])
	}
	if byName[store.ProfileListenerName(pUnbound.ID)]["proxy"] != "REJECT" {
		t.Fatalf("unbound profile proxy=%v, want REJECT", byName[store.ProfileListenerName(pUnbound.ID)]["proxy"])
	}
}

func TestCompileEmptyGlobalRouteWithActiveProfile(t *testing.T) {
	s := testProfileStoreFixture(t)
	ch, err := s.UpsertChain("direct-named-node", []string{"n_dir"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.CreateProfile(store.BrowserProfile{Name: "Solo", ChainID: ch.ID, Port: 18301})
	if err != nil {
		t.Fatal(err)
	}

	// Global route intentionally empty
	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	if !strings.Contains(string(out), "MATCH,REJECT") {
		t.Fatalf("expected MATCH,REJECT for empty global route:\n%s", out)
	}
	if strings.Contains(string(out), "DIRECT") {
		t.Fatalf("node name containing DIRECT should have been sanitized:\n%s", out)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	listeners, _ := doc["listeners"].([]any)
	if len(listeners) != 1 {
		t.Fatalf("listeners=%v", listeners)
	}
	l0, _ := listeners[0].(map[string]any)
	if l0["proxy"] != store.ProfileGroupName(p.ID) {
		t.Fatalf("listener proxy=%v", l0["proxy"])
	}
	// Verify node name fell back to node ID "n_dir"
	proxies, _ := doc["proxies"].([]any)
	if len(proxies) != 1 {
		t.Fatalf("proxies=%v", proxies)
	}
	px0, _ := proxies[0].(map[string]any)
	wantName := "p:" + p.ID + ":h0:n_dir"
	if px0["name"] != wantName {
		t.Fatalf("sanitized proxy name=%v, want %q", px0["name"], wantName)
	}
}

func TestCompileProfileWithRelayHop(t *testing.T) {
	s := testProfileStoreFixture(t)
	ch, err := s.UpsertChainHops("relay-chain", []store.RouteHop{
		{Relay: &store.RelayGroup{Strategy: store.RelayURLTest, NodeIDs: []string{"tr_a", "tr_b"}}},
		{NodeID: "ex_shared"},
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.CreateProfile(store.BrowserProfile{Name: "RelayProf", ChainID: ch.ID, Port: 18401})
	if err != nil {
		t.Fatal(err)
	}

	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	txt := string(out)
	wantRelayGroup := "PROF_" + p.ID + "_R0"
	if !strings.Contains(txt, wantRelayGroup) || !strings.Contains(txt, "url-test") {
		t.Fatalf("missing profile relay group %s:\n%s", wantRelayGroup, txt)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	proxies, _ := doc["proxies"].([]any)
	foundExit := false
	for _, raw := range proxies {
		m, _ := raw.(map[string]any)
		if m["name"] == "p:"+p.ID+":h1:shared-exit" {
			foundExit = true
			if m["dialer-proxy"] != wantRelayGroup {
				t.Fatalf("exit dialer-proxy=%v, want %s", m["dialer-proxy"], wantRelayGroup)
			}
		}
	}
	if !foundExit {
		t.Fatalf("profile exit proxy not found in %v", proxies)
	}
}

func TestAssertConfigNoDirectLeakRejectsUnsafeListeners(t *testing.T) {
	baseRules := []string{"MATCH,REJECT"}
	validListener := func() map[string]any {
		return map[string]any{
			"name":   "prof_prof_0123456789ab",
			"type":   "mixed",
			"port":   18500,
			"listen": "127.0.0.1",
			"users": []map[string]string{
				{"username": "u", "password": "secret"},
			},
			"proxy": "PROF_prof_0123456789ab",
		}
	}

	// Sanity check: valid listener passes in both []map[string]any and []any forms
	if err := assertConfigNoDirectLeak(map[string]any{
		"listeners": []map[string]any{validListener()},
		"rules":     baseRules,
	}, baseRules); err != nil {
		t.Fatalf("valid []map[string]any listener rejected: %v", err)
	}
	if err := assertConfigNoDirectLeak(map[string]any{
		"listeners": []any{map[string]any{
			"name":   "prof_prof_0123456789ab",
			"type":   "mixed",
			"port":   18500,
			"listen": "127.0.0.1",
			"users":  []any{map[string]any{"username": "u", "password": "secret"}},
			"proxy":  "REJECT",
		}},
		"rules": baseRules,
	}, baseRules); err != nil {
		t.Fatalf("valid []any listener rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(m map[string]any)
	}{
		{"proxy DIRECT", func(m map[string]any) { m["proxy"] = "DIRECT" }},
		{"proxy lowercase direct", func(m map[string]any) { m["proxy"] = "direct" }},
		{"proxy empty", func(m map[string]any) { m["proxy"] = "" }},
		{"listen 0.0.0.0", func(m map[string]any) { m["listen"] = "0.0.0.0" }},
		{"listen empty", func(m map[string]any) { m["listen"] = "" }},
		{"users missing", func(m map[string]any) { delete(m, "users") }},
		{"users empty slice", func(m map[string]any) { m["users"] = []map[string]string{} }},
		{"users empty password", func(m map[string]any) {
			m["users"] = []map[string]string{{"username": "u", "password": ""}}
		}},
		{"users empty username", func(m map[string]any) {
			m["users"] = []any{map[string]any{"username": "", "password": "p"}}
		}},
		{"port too low", func(m map[string]any) { m["port"] = 80 }},
		{"port too high", func(m map[string]any) { m["port"] = 70000 }},
	}

	for _, tc := range cases {
		// Test as []map[string]any
		l1 := validListener()
		tc.mutate(l1)
		if err := assertConfigNoDirectLeak(map[string]any{
			"listeners": []map[string]any{l1},
			"rules":     baseRules,
		}, baseRules); err == nil {
			t.Errorf("case %q ([]map[string]any): expected error, got nil", tc.name)
		}

		// Test as []any
		l2 := validListener()
		tc.mutate(l2)
		if err := assertConfigNoDirectLeak(map[string]any{
			"listeners": []any{l2},
			"rules":     baseRules,
		}, baseRules); err == nil {
			t.Errorf("case %q ([]any): expected error, got nil", tc.name)
		}
	}
}

func TestCompileCircuitBrokenProfileForcesReject(t *testing.T) {
	s := testProfileStoreFixture(t)
	chOK, err := s.UpsertChain("ok-chain", []string{"tr_a", "ex_shared"})
	if err != nil {
		t.Fatal(err)
	}
	chBroken, err := s.UpsertChain("also-ok-chain", []string{"tr_b", "ex_shared"})
	if err != nil {
		t.Fatal(err)
	}
	pOK, err := s.CreateProfile(store.BrowserProfile{Name: "Healthy", ChainID: chOK.ID, Port: 18401})
	if err != nil {
		t.Fatal(err)
	}
	pCB, err := s.CreateProfile(store.BrowserProfile{Name: "Tripped", ChainID: chBroken.ID, Port: 18402})
	if err != nil {
		t.Fatal(err)
	}
	_, idx, ok := s.FindProfile(pCB.ID)
	if !ok {
		t.Fatal("missing tripped profile")
	}
	s.Profiles[idx].CircuitBreak = &store.CircuitBreakState{
		Active:    true,
		Violation: "country_drift",
		Reason:    "test",
	}

	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	byName := map[string]map[string]any{}
	for _, raw := range doc["listeners"].([]any) {
		m := raw.(map[string]any)
		byName[m["name"].(string)] = m
	}
	if byName[store.ProfileListenerName(pOK.ID)]["proxy"] != store.ProfileGroupName(pOK.ID) {
		t.Fatalf("healthy listener proxy=%v", byName[store.ProfileListenerName(pOK.ID)]["proxy"])
	}
	if byName[store.ProfileListenerName(pCB.ID)]["proxy"] != "REJECT" {
		t.Fatalf("circuit-broken listener proxy=%v, want REJECT", byName[store.ProfileListenerName(pCB.ID)]["proxy"])
	}
	// Broken profile must not clone hop proxies into the document.
	if strings.Contains(string(out), "p:"+pCB.ID+":") {
		t.Fatalf("circuit-broken profile still emitted hop proxies:\n%s", out)
	}
}
