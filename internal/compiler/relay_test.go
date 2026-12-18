package compiler

import (
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

func TestCompileRelayURLTestHop(t *testing.T) {
	s := store.NewEmpty()
	s.Port = 17890
	s.Sources = []store.Source{{
		ID: "src", Name: "src",
		Nodes: []store.Node{
			{ID: "t", Name: "transit", Type: "ss", Config: map[string]any{"server": "203.0.113.1", "port": 8388, "cipher": "aes-128-gcm", "password": "x"}},
			{ID: "e", Name: "exit", Type: "ss", Config: map[string]any{"server": "203.0.113.2", "port": 8389, "cipher": "aes-128-gcm", "password": "y"}},
		},
	}}
	s.RouteHops = []store.RouteHop{
		{Relay: &store.RelayGroup{Strategy: store.RelayURLTest, NodeIDs: []string{"t"}}},
		{NodeID: "e"},
	}
	s.Selected = "e"
	out, err := Compile(s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	txt := string(out)
	if !strings.Contains(txt, "pc_relay_0") || !strings.Contains(txt, "url-test") {
		t.Fatalf("%s", txt)
	}
	var doc map[string]any
	_ = yaml.Unmarshal(out, &doc)
	groups, _ := doc["proxy-groups"].([]any)
	if len(groups) < 2 {
		t.Fatalf("groups=%v", groups)
	}
}