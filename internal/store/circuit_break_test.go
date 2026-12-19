package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCircuitBreakSidecarPersistAndHydrate(t *testing.T) {
	state := t.TempDir()
	id := "prof_0123456789ab"
	st := CircuitBreakState{
		Active:      true,
		TriggeredAt: time.Date(2026, 12, 18, 3, 0, 0, 0, time.UTC),
		Violation:   "country_drift",
		Reason:      "observed US->JP",
		ObservedExit: &ExitAnchor{
			IP:          "203.0.113.9",
			CountryCode: "jp",
		},
	}
	if err := SaveCircuitBreak(state, id, st); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !CircuitBreakFileExists(state, id) {
		t.Fatal("expected sidecar file")
	}

	loaded, err := LoadCircuitBreak(state, id)
	if err != nil || loaded == nil || !loaded.Active || loaded.Violation != "country_drift" {
		t.Fatalf("Load=%+v err=%v", loaded, err)
	}
	if loaded.ObservedExit == nil || loaded.ObservedExit.CountryCode != "JP" {
		t.Fatalf("ObservedExit=%+v", loaded.ObservedExit)
	}

	s := NewEmpty()
	s.Profiles = []BrowserProfile{{
		ID:   id,
		Name: "P",
		Port: 19001,
		Auth: Auth{Username: "u", Password: "p"},
	}}
	if err := HydrateCircuitBreaks(state, &s); err != nil {
		t.Fatal(err)
	}
	if !s.Profiles[0].IsCircuitBroken() {
		t.Fatal("expected hydrated active break")
	}

	// Restart simulation: clear memory, re-hydrate from disk.
	s.Profiles[0].CircuitBreak = nil
	if err := HydrateCircuitBreaks(state, &s); err != nil {
		t.Fatal(err)
	}
	if !s.Profiles[0].IsCircuitBroken() {
		t.Fatal("break must survive restart via sidecar")
	}
}

func TestUpdateProfileDoesNotClearCircuitBreak(t *testing.T) {
	s := NewEmpty()
	p, err := s.CreateProfile(BrowserProfile{Name: "CB", Port: 19101})
	if err != nil {
		t.Fatal(err)
	}
	_, idx, ok := s.FindProfile(p.ID)
	if !ok {
		t.Fatal("missing")
	}
	s.Profiles[idx].CircuitBreak = &CircuitBreakState{
		Active:    true,
		Violation: "probe_unknown",
		Reason:    "3x unknown",
	}

	updated, err := s.UpdateProfile(p.ID, BrowserProfile{
		Name:       "CB-renamed",
		ExitPolicy: ExitPolicy{Enabled: true, AnchorMode: AnchorModeCountry},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !updated.IsCircuitBroken() || updated.CircuitBreak.Violation != "probe_unknown" {
		t.Fatalf("UpdateProfile cleared circuit break: %+v", updated.CircuitBreak)
	}
	if !s.Profiles[idx].IsCircuitBroken() {
		t.Fatal("in-store profile lost circuit break")
	}

	// sources.json must not embed circuit_break
	dir := t.TempDir()
	path := filepath.Join(dir, "sources.json")
	lock := filepath.Join(dir, "store.lock")
	if err := s.Save(path, lock, 0); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if jsonContainsKey(raw, "circuit_break") {
		t.Fatalf("sources.json must not contain circuit_break: %s", raw)
	}
}

func TestClearCircuitBreakRemovesSidecar(t *testing.T) {
	state := t.TempDir()
	id := "prof_abcdef012345"
	if err := SaveCircuitBreak(state, id, CircuitBreakState{Active: true, Violation: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := ClearCircuitBreak(state, id); err != nil {
		t.Fatal(err)
	}
	got, err := LoadCircuitBreak(state, id)
	if err != nil || got != nil {
		t.Fatalf("got=%v err=%v", got, err)
	}
}

func TestRedactProfileProjectsActiveCircuitBreak(t *testing.T) {
	s := NewEmpty()
	p := BrowserProfile{
		ID:   "prof_0123456789ab",
		Name: "X",
		Port: 19201,
		Auth: Auth{Username: "u", Password: "secret-pass"},
		CircuitBreak: &CircuitBreakState{
			Active:    true,
			Violation: "mainland_cn",
		},
	}
	pub := RedactProfile(p, s)
	if pub.CircuitBreak == nil || !pub.CircuitBreak.Active {
		t.Fatal("expected circuit_break in public view")
	}
	b, _ := json.Marshal(pub)
	if !jsonContainsKey(b, "circuit_break") {
		t.Fatalf("missing circuit_break in JSON: %s", b)
	}
	if jsonContainsKey(b, "secret-pass") {
		t.Fatal("password leaked")
	}
	if strings.Contains(string(b), `"username"`) {
		t.Fatal("username field leaked")
	}
}

func jsonContainsKey(raw []byte, key string) bool {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return false
	}
	return walkHasKey(v, key)
}

func walkHasKey(v any, key string) bool {
	switch t := v.(type) {
	case map[string]any:
		if _, ok := t[key]; ok {
			return true
		}
		for _, child := range t {
			if walkHasKey(child, key) {
				return true
			}
		}
	case []any:
		for _, child := range t {
			if walkHasKey(child, key) {
				return true
			}
		}
	}
	return false
}
