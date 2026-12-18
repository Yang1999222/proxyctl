package compiler

import (
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestSanitizeMihomoProxyLabelDirectSubstring(t *testing.T) {
	if got := sanitizeMihomoProxyLabel("US-DIRECT-Node"); got != "US-Direct-Node" {
		t.Fatalf("got %q", got)
	}
	if got := sanitizeMihomoProxyLabel("US-Direct"); got != "US-Direct" {
		t.Fatalf("got %q", got)
	}
	if got := NamespacedProxyName("src", "US-DIRECT"); got != "src:US-Direct" {
		t.Fatalf("got %q", got)
	}
}

func TestBuildProxyNameRegistryDirectRenameNoCollisionStable(t *testing.T) {
	s := store.NewEmpty()
	s.Sources = []store.Source{{
		ID:   "src",
		Name: "src",
		Nodes: []store.Node{
			{ID: "n1", Name: "US-DIRECT", Type: "ss", Config: map[string]any{"server": "203.0.113.1", "port": 1}},
			{ID: "n2", Name: "US-Direct", Type: "ss", Config: map[string]any{"server": "203.0.113.2", "port": 2}},
			{ID: "n3", Name: "US-DIRECT-Node", Type: "ss", Config: map[string]any{"server": "203.0.113.3", "port": 3}},
		},
	}}
	reg1, err := BuildProxyNameRegistry(s)
	if err != nil {
		t.Fatal(err)
	}
	reg2, err := BuildProxyNameRegistry(s)
	if err != nil {
		t.Fatal(err)
	}
	if reg1.byNodeID["n1"] != "src:US-Direct" {
		t.Fatalf("n1=%s", reg1.byNodeID["n1"])
	}
	if reg1.byNodeID["n2"] != "src:US-Direct#2" {
		t.Fatalf("n2=%s", reg1.byNodeID["n2"])
	}
	if reg1.byNodeID["n3"] != "src:US-Direct-Node" {
		t.Fatalf("n3=%s", reg1.byNodeID["n3"])
	}
	for id, name1 := range reg1.byNodeID {
		if name2, ok := reg2.byNodeID[id]; !ok || name1 != name2 {
			t.Fatalf("id %s unstable: %q vs %q", id, name1, name2)
		}
	}
}

func TestCompileRejectsProxyGroupMemberDirect(t *testing.T) {
	err := assertConfigNoDirectLeak(map[string]any{
		"proxy-groups": []map[string]any{{
			"name":    "bad",
			"type":    "select",
			"proxies": []string{"DIRECT"},
		}},
		"rules": []string{"MATCH,REJECT"},
	}, []string{"MATCH,REJECT"})
	if err == nil {
		t.Fatal("expected proxy-groups member DIRECT to be rejected")
	}
	if !strings.Contains(err.Error(), "DIRECT") {
		t.Fatalf("err=%v, want DIRECT guard message", err)
	}
}

func TestCompileRejectsLiteralDirectDialerProxy(t *testing.T) {
	s := store.NewEmpty()
	s.Port = 17890
	s.Sources = []store.Source{{
		ID:   "src",
		Name: "src",
		Nodes: []store.Node{
			{
				ID:   "exit",
				Name: "exit",
				Type: "ss",
				Config: map[string]any{
					"name":     "exit",
					"type":     "ss",
					"server":   "203.0.113.1",
					"port":     8388,
					"cipher":   "aes-128-gcm",
					"password": "secret",
				},
			},
			{
				ID:   "bad",
				Name: "bad",
				Type: "ss",
				Config: map[string]any{
					"name":         "bad",
					"type":         "ss",
					"server":       "203.0.113.2",
					"port":         8389,
					"cipher":       "aes-128-gcm",
					"password":     "secret",
					"dialer-proxy": "DIRECT",
				},
			},
		},
	}}
	if err := s.SetRouteHops([]string{"exit"}); err != nil {
		t.Fatal(err)
	}
	_, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err == nil {
		t.Fatal("expected compile failure for dialer-proxy DIRECT on non-route proxy")
	}
	if !strings.Contains(err.Error(), "DIRECT") {
		t.Fatalf("err=%v, want DIRECT guard message", err)
	}
}

func TestNamespacedProxyNameCollisions(t *testing.T) {
	s := store.NewEmpty()
	s.Sources = []store.Source{
		{
			ID: "s1", Name: "sub-a",
			Nodes: []store.Node{
				{ID: "a1", Name: "HK", Type: "ss", Config: map[string]any{"server": "203.0.113.1", "port": 1}},
				{ID: "a2", Name: "HK", Type: "ss", Config: map[string]any{"server": "203.0.113.2", "port": 2}},
			},
		},
		{
			ID: "s2", Name: "sub-b",
			Nodes: []store.Node{
				{ID: "b1", Name: "HK", Type: "ss", Config: map[string]any{"server": "203.0.113.3", "port": 3}},
			},
		},
	}
	reg, err := BuildProxyNameRegistry(s)
	if err != nil {
		t.Fatal(err)
	}
	if reg.byNodeID["a1"] != "sub-a:HK" {
		t.Fatalf("a1=%s", reg.byNodeID["a1"])
	}
	if reg.byNodeID["a2"] != "sub-a:HK#2" {
		t.Fatalf("a2=%s", reg.byNodeID["a2"])
	}
	if reg.byNodeID["b1"] != "sub-b:HK" {
		t.Fatalf("b1=%s", reg.byNodeID["b1"])
	}
}