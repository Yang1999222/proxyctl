package store

import "testing"

func nodesABC() Store {
	return Store{
		Sources: []Source{{
			ID: "src",
			Nodes: []Node{
				{ID: "a", Name: "hop-a", Type: "ss", Config: map[string]any{"server": "203.0.113.1", "port": 1}},
				{ID: "b", Name: "hop-b", Type: "ss", Config: map[string]any{"server": "203.0.113.2", "port": 2}},
				{ID: "c", Name: "hop-c", Type: "ss", Config: map[string]any{"server": "203.0.113.3", "port": 3}},
			},
		}},
	}
}

func TestUpsertChainAndActivate(t *testing.T) {
	s := nodesABC()
	c, err := s.UpsertChain("住宅三跳", []string{"a", "b", "c"})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Hops) != 3 {
		t.Fatalf("hops=%+v", c.Hops)
	}
	if _, err := s.ActivateChain(c.ID, nil); err != nil {
		t.Fatal(err)
	}
	if s.ActiveChainID != c.ID || len(s.RouteHops) != 3 || s.Selected != "c" {
		t.Fatalf("active=%s hops=%+v sel=%s", s.ActiveChainID, s.RouteHops, s.Selected)
	}
}

func TestSetRouteHopsClearsActiveChain(t *testing.T) {
	s := nodesABC()
	_, _ = s.UpsertChain("x", []string{"a", "c"})
	_, _ = s.ActivateChain("x", nil)
	if err := s.SetRouteHops([]string{"c"}); err != nil {
		t.Fatal(err)
	}
	if s.ActiveChainID != "" {
		t.Fatalf("active=%q", s.ActiveChainID)
	}
}

func TestPruneChainsAfterNodeRemoval(t *testing.T) {
	s := nodesABC()
	_, _ = s.UpsertChain("keep", []string{"b", "c"})
	_, _ = s.UpsertChain("drop", []string{"a", "c"})
	s.PruneChainsAfterNodeRemoval(map[string]bool{"a": true})
	if len(s.Chains) != 1 || s.Chains[0].Name != "keep" {
		t.Fatalf("chains=%+v", s.Chains)
	}
}