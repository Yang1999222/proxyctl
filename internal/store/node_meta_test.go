package store

import "testing"

func TestNormalizeUnlockMap(t *testing.T) {
	got, err := NormalizeUnlockMap(map[string]UnlockEntry{
		" Netflix ": {Status: "Unlocked", Region: " US "},
	})
	if err != nil {
		t.Fatal(err)
	}
	e := got["netflix"]
	if e.Status != "unlocked" || e.Region != "US" || e.Source != "manual" || e.CheckedAt == "" {
		t.Fatalf("got=%+v", e)
	}
}

func TestNormalizeUnlockMapRejectsBadStatus(t *testing.T) {
	if _, err := NormalizeUnlockMap(map[string]UnlockEntry{
		"x": {Status: "yes"},
	}); err == nil {
		t.Fatal("expected error")
	}
}

func TestSetNodeUnlock(t *testing.T) {
	s := &Store{Sources: []Source{{ID: "s1", Nodes: []Node{{ID: "n1", Name: "a", Type: "ss"}}}}}
	if err := s.SetNodeUnlock("n1", map[string]UnlockEntry{"netflix": {Status: "unlocked"}}); err != nil {
		t.Fatal(err)
	}
	if s.Sources[0].Nodes[0].Meta == nil || s.Sources[0].Nodes[0].Meta.Unlock["netflix"].Status != "unlocked" {
		t.Fatalf("meta=%+v", s.Sources[0].Nodes[0].Meta)
	}
	if err := s.SetNodeUnlock("n1", nil); err != nil {
		t.Fatal(err)
	}
	if s.Sources[0].Nodes[0].Meta != nil {
		t.Fatalf("expected cleared meta")
	}
}

func TestMergeNodeMetaFromPrevious(t *testing.T) {
	prev := []Node{{ID: "n1", Meta: &NodeMeta{Unlock: map[string]UnlockEntry{"netflix": {Status: "blocked", Source: "manual"}}}}}
	next := []Node{{ID: "n1", Name: "x", Type: "ss"}, {ID: "n2", Name: "y", Type: "ss"}}
	merged := MergeNodeMetaFromPrevious(prev, next)
	if merged[0].Meta == nil || merged[0].Meta.Unlock["netflix"].Status != "blocked" {
		t.Fatalf("merged0=%+v", merged[0].Meta)
	}
	if merged[1].Meta != nil {
		t.Fatal("n2 should have no meta")
	}
}