package store

import "testing"

func TestRelayMemberIDsFromSource(t *testing.T) {
	s := NewEmpty()
	s.Sources = []Source{{
		ID: "src", Name: "airport",
		Nodes: []Node{
			{ID: "a", Name: "a", Type: "ss", Config: map[string]any{"server": "203.0.113.1", "port": 1}},
			{ID: "b", Name: "b", Type: "ss", Config: map[string]any{"server": "203.0.113.2", "port": 2}},
		},
	}}
	ids, err := s.RelayMemberIDs(RelayGroup{Strategy: RelayURLTest, SourceID: "src"})
	if err != nil || len(ids) != 2 {
		t.Fatalf("ids=%v err=%v", ids, err)
	}
}

func TestSetRouteFromHopsRelay(t *testing.T) {
	s := NewEmpty()
	s.Sources = []Source{{
		ID: "src", Name: "airport",
		Nodes: []Node{
			{ID: "t", Name: "t", Type: "ss", Config: map[string]any{"server": "203.0.113.1", "port": 1}},
			{ID: "e", Name: "e", Type: "ss", Config: map[string]any{"server": "203.0.113.2", "port": 2}},
		},
	}}
	err := s.SetRouteFromHops([]RouteHop{
		{Relay: &RelayGroup{Strategy: RelayURLTest, NodeIDs: []string{"t"}}},
		{NodeID: "e"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.NormalizeRoute(); err != nil {
		t.Fatal(err)
	}
}