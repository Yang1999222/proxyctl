package store

import "testing"

func TestUnlockProbeEnabledDefaultFalse(t *testing.T) {
	d := Diagnostics{}
	if err := d.NormalizeDiagnostics(); err != nil {
		t.Fatal(err)
	}
	if d.UnlockProbeEnabled {
		t.Fatal("unlock_probe_enabled must default false")
	}
}

func TestNormalizeUnlockProbeTargetsRejectsHTTPAndCreds(t *testing.T) {
	if _, err := NormalizeUnlockProbeTargets([]UnlockProbeTarget{{Key: "netflix", URL: "http://example.test/"}}); err == nil {
		t.Fatal("http must be rejected")
	}
	if _, err := NormalizeUnlockProbeTargets([]UnlockProbeTarget{{Key: "netflix", URL: "https://u:p@example.test/"}}); err == nil {
		t.Fatal("url credentials must be rejected")
	}
}

func TestMergeProbeUnlockKeepsManualByDefault(t *testing.T) {
	existing := map[string]UnlockEntry{
		"netflix": {Status: "unlocked", Region: "JP", Source: "manual"},
		"youtube": {Status: "blocked", Source: "probe"},
	}
	probed := map[string]UnlockEntry{
		"netflix": {Status: "blocked", Source: "probe"},
		"youtube": {Status: "unlocked", Region: "US", Source: "probe"},
	}
	got, changed := MergeProbeUnlock(existing, probed, false)
	if !changed {
		t.Fatal("expected youtube update")
	}
	if got["netflix"].Status != "unlocked" || got["netflix"].Source != "manual" {
		t.Fatalf("manual overwritten: %+v", got["netflix"])
	}
	if got["youtube"].Status != "unlocked" || got["youtube"].Source != "probe" {
		t.Fatalf("probe not updated: %+v", got["youtube"])
	}
}

func TestMergeProbeUnlockOverwriteManual(t *testing.T) {
	existing := map[string]UnlockEntry{"netflix": {Status: "unlocked", Source: "manual"}}
	probed := map[string]UnlockEntry{"netflix": {Status: "blocked", Source: "probe"}}
	got, changed := MergeProbeUnlock(existing, probed, true)
	if !changed || got["netflix"].Status != "blocked" || got["netflix"].Source != "probe" {
		t.Fatalf("got=%+v changed=%v", got, changed)
	}
}

func TestMergeNodeUnlockPersistsProbeSource(t *testing.T) {
	s := &Store{Sources: []Source{{ID: "s1", Nodes: []Node{{
		ID: "n1",
		Meta: &NodeMeta{Unlock: map[string]UnlockEntry{
			"netflix": {Status: "unlocked", Source: "manual"},
		}},
	}}}}}
	changed, err := s.MergeNodeUnlock("n1", map[string]UnlockEntry{
		"netflix": {Status: "blocked"},
		"youtube": {Status: "unlocked", Region: "US"},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected youtube persist")
	}
	u := s.Sources[0].Nodes[0].Meta.Unlock
	if u["netflix"].Source != "manual" || u["netflix"].Status != "unlocked" {
		t.Fatalf("manual lost: %+v", u["netflix"])
	}
	if u["youtube"].Source != "probe" || u["youtube"].Status != "unlocked" {
		t.Fatalf("probe missing: %+v", u["youtube"])
	}
}
