package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Legacy P7 profile JSON must load with P8 ExitPolicy defaults without rewriting the file.
func TestLoadMigratesLegacyExitPolicyDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sources.json")

	legacy := `{
  "version": 1,
  "revision": 3,
  "port": 17890,
  "auth": {"username": "pc_test", "password": "secret-password-value"},
  "route_hops": [],
  "sources": [],
  "profiles": [
    {
      "id": "prof_0123456789ab",
      "name": "Legacy",
      "chain_id": "",
      "browser": "auto",
      "port": 19001,
      "auth": {"username": "u1", "password": "p1-secret"},
      "exit_policy": {
        "enabled": true,
        "allowed_countries": ["us"],
        "timeout_sec": 10
      },
      "fingerprint": {},
      "created_at": "2026-01-01T00:00:00Z",
      "updated_at": "2026-01-01T00:00:00Z"
    }
  ]
}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}

	s, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(s.Profiles) != 1 {
		t.Fatalf("profiles=%d", len(s.Profiles))
	}
	ep := s.Profiles[0].ExitPolicy
	if ep.AnchorMode != AnchorModeAny {
		t.Fatalf("migrated AnchorMode=%q", ep.AnchorMode)
	}
	if ep.MonitorIntervalSec != 0 {
		t.Fatalf("MonitorIntervalSec=%d, want 0 (use default)", ep.MonitorIntervalSec)
	}
	if EffectiveMonitorIntervalSec(ep) != DefaultMonitorIntervalSec {
		t.Fatalf("effective monitor=%d", EffectiveMonitorIntervalSec(ep))
	}
	if ep.CloseBrowserOnBreak {
		t.Fatal("CloseBrowserOnBreak should default false")
	}
	if ep.StrictIPCollision {
		t.Fatal("StrictIPCollision should default false")
	}
	if ep.Anchor != nil {
		t.Fatalf("Anchor should be nil, got %+v", ep.Anchor)
	}
	if RequireSupportedAreaEnabled(ep) {
		t.Fatal("RequireSupportedArea should be unset/false")
	}
	if len(ep.AllowedCountries) != 1 || ep.AllowedCountries[0] != "US" {
		t.Fatalf("AllowedCountries=%v", ep.AllowedCountries)
	}
}

func TestLoadRejectsCorruptAnchorMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sources.json")
	bad := `{
  "version": 1,
  "revision": 1,
  "port": 17890,
  "auth": {"username": "pc_test", "password": "secret-password-value"},
  "profiles": [{
    "id": "prof_0123456789ab",
    "name": "Bad",
    "port": 19001,
    "auth": {"username": "u1", "password": "p1"},
    "exit_policy": {"enabled": true, "anchor_mode": "galaxy"},
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }]
}`
	if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected Load to fail on invalid anchor_mode")
	}
}

func TestExitPolicyAnchorRoundTrip(t *testing.T) {
	s := NewEmpty()
	req := true
	bound := time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC)
	p, err := s.CreateProfile(BrowserProfile{
		Name: "Anchored",
		ExitPolicy: ExitPolicy{
			Enabled:              true,
			AnchorMode:           AnchorModeStatic,
			RequireSupportedArea: &req,
			MonitorIntervalSec:   120,
			CloseBrowserOnBreak:  false,
			StrictIPCollision:    true,
			Anchor: &ExitAnchor{
				IP:          "203.0.113.50",
				CountryCode: "us",
				Region:      " New Jersey ",
				City:        "Newark",
				BoundAt:     bound,
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateProfile: %v", err)
	}
	if p.ExitPolicy.AnchorMode != AnchorModeStatic {
		t.Fatalf("mode=%q", p.ExitPolicy.AnchorMode)
	}
	if p.ExitPolicy.Anchor == nil || p.ExitPolicy.Anchor.CountryCode != "US" || p.ExitPolicy.Anchor.IP != "203.0.113.50" {
		t.Fatalf("anchor=%+v", p.ExitPolicy.Anchor)
	}
	if !RequireSupportedAreaEnabled(p.ExitPolicy) {
		t.Fatal("RequireSupportedArea should be true")
	}
	if EffectiveMonitorIntervalSec(p.ExitPolicy) != 120 {
		t.Fatalf("monitor=%d", EffectiveMonitorIntervalSec(p.ExitPolicy))
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "sources.json")
	lock := filepath.Join(dir, "store.lock")
	if err := s.Save(path, lock, 0); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got, _, ok := loaded.FindProfile(p.ID)
	if !ok {
		t.Fatal("profile missing after reload")
	}
	raw, _ := json.Marshal(got.ExitPolicy)
	if got.ExitPolicy.AnchorMode != AnchorModeStatic || got.ExitPolicy.Anchor == nil ||
		got.ExitPolicy.Anchor.CountryCode != "US" || !got.ExitPolicy.StrictIPCollision {
		t.Fatalf("round-trip exit_policy=%s", raw)
	}
}

func TestRedactProfileIncludesAnchorMode(t *testing.T) {
	s := NewEmpty()
	p, err := s.CreateProfile(BrowserProfile{
		Name:       "R",
		ExitPolicy: ExitPolicy{Enabled: true, AnchorMode: AnchorModeRegion},
	})
	if err != nil {
		t.Fatal(err)
	}
	pub := RedactProfile(p, s)
	if pub.ExitPolicy.AnchorMode != AnchorModeRegion {
		t.Fatalf("public AnchorMode=%q", pub.ExitPolicy.AnchorMode)
	}
	b, err := json.Marshal(pub)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(b) {
		t.Fatal("invalid json")
	}
}
