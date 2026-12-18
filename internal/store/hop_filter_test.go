package store

import "testing"

func testNodesStore() Store {
	return Store{
		Sources: []Source{{
			ID: "s1", Name: "sub-a",
			Nodes: []Node{
				{ID: "hk1", Name: "香港 01", Type: "ss", Config: map[string]any{"server": "203.0.113.1", "port": 1}},
				{ID: "us1", Name: "美国 slow", Type: "vmess", Config: map[string]any{"server": "203.0.113.2", "port": 2}},
				{ID: "us2", Name: "美国 fast", Type: "vmess", Config: map[string]any{"server": "203.0.113.3", "port": 3}},
			},
		}},
	}
}

func TestResolveHopsFilterRegion(t *testing.T) {
	s := testNodesStore()
	hops := []RouteHop{{Filter: &HopFilter{Region: "US", Types: []string{"vmess"}}}}
	delays := map[string]int{"us1": 400, "us2": 120}
	got, err := s.ResolveHops(hops, delays)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].NodeID != "us2" {
		t.Fatalf("want us2 picked, got %s", got[0].NodeID)
	}
}

func TestResolveHopsMaxDelay(t *testing.T) {
	s := testNodesStore()
	hops := []RouteHop{{Filter: &HopFilter{Region: "US", MaxDelayMS: 200}}}
	delays := map[string]int{"us1": 400, "us2": 150}
	got, err := s.ResolveHops(hops, delays)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].NodeID != "us2" {
		t.Fatalf("want us2, got %s", got[0].NodeID)
	}
}

func TestUpsertChainWithFilterActivate(t *testing.T) {
	s := testNodesStore()
	_, err := s.UpsertChainHops("mix", []RouteHop{
		{NodeID: "hk1"},
		{Filter: &HopFilter{Tags: []string{"fast"}, MaxDelayMS: 200}},
	})
	if err != nil {
		t.Fatal(err)
	}
	delays := map[string]int{"us2": 80}
	c, err := s.ActivateChain("mix", delays)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.RouteHops) != 2 || s.RouteHops[1].NodeID != "us2" {
		t.Fatalf("route=%+v", s.RouteHops)
	}
	if !s.RouteMatchesChain(c) {
		t.Fatal("route should match after activate")
	}
}