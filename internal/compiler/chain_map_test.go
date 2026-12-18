package compiler

import (
	"testing"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestChainMapTwoHop(t *testing.T) {
	s := store.NewEmpty()
	s.Sources = []store.Source{{
		ID: "s1", Name: "sub",
		Nodes: []store.Node{
			{ID: "a", Name: "t", Type: "ss", Config: map[string]any{"server": "203.0.113.1", "port": 1}},
			{ID: "b", Name: "e", Type: "ss", Config: map[string]any{"server": "203.0.113.2", "port": 2}},
		},
	}}
	_ = s.SetRoute("a", "b")
	hops, egress, err := ChainMap(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(hops) != 2 || hops[0].Role != "entry" || hops[1].Role != "egress" {
		t.Fatalf("hops=%+v", hops)
	}
	if hops[0].MihomoName != "sub:t" || hops[1].MihomoName != "sub:e" {
		t.Fatalf("names=%v %v", hops[0].MihomoName, hops[1].MihomoName)
	}
	if egress != "sub:e" {
		t.Fatalf("egress=%s", egress)
	}
}

func TestLabelMihomoChain(t *testing.T) {
	s := store.NewEmpty()
	s.Sources = []store.Source{{
		ID: "s1", Name: "local",
		Nodes: []store.Node{
			{ID: "x", Name: "exit", Type: "socks5", Config: map[string]any{"server": "203.0.113.9", "port": 9}},
		},
	}}
	_ = s.SelectNode("x")
	labeled := LabelMihomoChain(s, []string{"ROUTE", "local:exit"})
	if len(labeled) != 2 || labeled[1]["node_id"] != "x" {
		t.Fatalf("%+v", labeled)
	}
}