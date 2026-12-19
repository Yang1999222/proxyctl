package store

import "testing"

func TestRenameSourceKeepsIDAndRejectsDuplicate(t *testing.T) {
	s := NewEmpty()
	s.Sources = []Source{
		{ID: "s1", Name: "alpha", Kind: SourceKindURL, URL: "https://example/a", Nodes: []Node{{ID: "n1"}}},
		{ID: "s2", Name: "beta", Kind: SourceKindFile, Nodes: []Node{{ID: "n2"}}},
	}
	if err := s.RenameSource("s1", "  gamma  "); err != nil {
		t.Fatal(err)
	}
	got, _, ok := s.FindSource("s1")
	if !ok || got.Name != "gamma" || got.ID != "s1" || len(got.Nodes) != 1 {
		t.Fatalf("renamed=%+v", got)
	}
	if err := s.RenameSource("s1", "beta"); err == nil {
		t.Fatal("expected duplicate name error")
	}
	if err := s.RenameSource("s1", ""); err == nil {
		t.Fatal("expected empty name error")
	}
}

func TestPruneMissingSourceNodesClearsRoute(t *testing.T) {
	s := NewEmpty()
	s.Sources = []Source{{
		ID: "s1", Name: "alpha",
		Nodes: []Node{{ID: "n2", Name: "keep", Type: "ss"}},
	}}
	s.Selected = "n1"
	s.RouteHops = []RouteHop{{NodeID: "n1"}}
	s.PruneMissingSourceNodes([]Node{{ID: "n1"}, {ID: "n2"}})
	if s.Selected != "" || len(s.RouteHops) != 0 {
		t.Fatalf("route should clear when selected node disappeared: selected=%q hops=%v", s.Selected, s.RouteHops)
	}
}
