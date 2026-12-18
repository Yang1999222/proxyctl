package exitgate

import (
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestEvaluateSupervisorTickUnknownTripsAtThree(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeAny}
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	st := TickState{}
	obs := Observation{OK: false, Unknown: true, Error: "timeout"}

	var res TickResult
	for i := 0; i < MaxConsecutiveUnknown; i++ {
		res = EvaluateSupervisorTick(policy, nil, false, st, obs, now)
		st = res.State
		if i < MaxConsecutiveUnknown-1 && res.Trip {
			t.Fatalf("trip too early at %d", i+1)
		}
	}
	if !res.Trip || res.Violation != "probe_unknown" {
		t.Fatalf("res=%+v", res)
	}
}

func TestEvaluateSupervisorTickDriftCountryImmediate(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeCountry}
	anchor := &store.ExitAnchor{CountryCode: "US", BoundAt: time.Now().UTC()}
	obs := Observation{OK: true, EgressIP: "203.0.113.10", Country: "JP", LatencyMS: 20}
	res := EvaluateSupervisorTick(policy, anchor, false, TickState{}, obs, time.Now().UTC())
	if !res.Trip || res.Violation != "country_drift" {
		t.Fatalf("res=%+v", res)
	}
}

func TestEvaluateSupervisorTickRegionNeedsTwoMismatches(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeRegion}
	anchor := &store.ExitAnchor{CountryCode: "US", Region: "California", BoundAt: time.Now().UTC()}
	obs := Observation{OK: true, EgressIP: "203.0.113.10", Country: "US", Region: "Texas", LatencyMS: 20}
	now := time.Now().UTC()

	r1 := EvaluateSupervisorTick(policy, anchor, false, TickState{}, obs, now)
	if r1.Trip {
		t.Fatal("first region mismatch must not trip")
	}
	if r1.State.RegionMismatchStreak != 1 {
		t.Fatalf("streak=%d", r1.State.RegionMismatchStreak)
	}
	r2 := EvaluateSupervisorTick(policy, anchor, false, r1.State, obs, now)
	if !r2.Trip || r2.Violation != "region_drift" {
		t.Fatalf("r2=%+v", r2)
	}
}

func TestEvaluateSupervisorTickCNVeto(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeAny}
	obs := Observation{OK: true, EgressIP: "1.0.1.1", Country: "US", LatencyMS: 10}
	res := EvaluateSupervisorTick(policy, nil, false, TickState{}, obs, time.Now().UTC())
	if !res.Trip || res.Violation != "mainland_cn" {
		t.Fatalf("expected mainland_cn, got %+v", res)
	}
}

func TestEvaluateSupervisorTickAlreadyLockedNeverTripsUnlockPath(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeCountry}
	anchor := &store.ExitAnchor{CountryCode: "US"}
	// Successful observation while locked must not clear / re-bind.
	obs := Observation{OK: true, EgressIP: "203.0.113.10", Country: "US", LatencyMS: 10}
	res := EvaluateSupervisorTick(policy, anchor, true, TickState{ConsecutiveUnknown: 2}, obs, time.Now().UTC())
	if !res.AlreadyLocked || res.Trip || res.BindAnchor != nil {
		t.Fatalf("locked tick must be inert: %+v", res)
	}
}

func TestEvaluateSupervisorTickBindsAnchorOnce(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeCountry}
	obs := Observation{OK: true, EgressIP: "203.0.113.10", Country: "de", LatencyMS: 10}
	res := EvaluateSupervisorTick(policy, nil, false, TickState{}, obs, time.Now().UTC())
	if res.Trip || res.BindAnchor == nil || res.BindAnchor.CountryCode != "DE" {
		t.Fatalf("res=%+v", res)
	}
	if res.BindAnchor.IP != "" {
		t.Fatal("country mode must not bind IP")
	}
}

func TestEvaluateSupervisorTickRegionEmptyCountryUnknownNotDrift(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeRegion}
	anchor := &store.ExitAnchor{CountryCode: "US", Region: "california", BoundAt: time.Now().UTC()}
	obs := Observation{OK: true, EgressIP: "203.0.113.10", Country: "", Region: "california", LatencyMS: 10}
	res := EvaluateSupervisorTick(policy, anchor, false, TickState{}, obs, time.Now().UTC())
	if res.Trip || res.Violation == "country_drift" {
		t.Fatalf("empty country must not country_drift: %+v", res)
	}
	if res.State.ConsecutiveUnknown != 1 {
		t.Fatalf("unknown streak=%d", res.State.ConsecutiveUnknown)
	}
}

func TestEvaluateSupervisorTickCityEmptyCountryUnknownNotDrift(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeCity}
	anchor := &store.ExitAnchor{CountryCode: "US", Region: "ca", City: "la", BoundAt: time.Now().UTC()}
	obs := Observation{OK: true, EgressIP: "203.0.113.10", Country: "", Region: "ca", City: "la", LatencyMS: 10}
	res := EvaluateSupervisorTick(policy, anchor, false, TickState{}, obs, time.Now().UTC())
	if res.Trip || res.Violation == "country_drift" {
		t.Fatalf("empty country must not country_drift: %+v", res)
	}
	if res.State.ConsecutiveUnknown != 1 {
		t.Fatalf("unknown streak=%d", res.State.ConsecutiveUnknown)
	}
}

func TestEvaluateSupervisorTickStaticIPUnmapEqual(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeStatic}
	anchor := &store.ExitAnchor{IP: "203.0.113.10", BoundAt: time.Now().UTC()}
	obs := Observation{OK: true, EgressIP: "::ffff:203.0.113.10", Country: "US", LatencyMS: 5}
	res := EvaluateSupervisorTick(policy, anchor, false, TickState{}, obs, time.Now().UTC())
	if res.Trip {
		t.Fatalf("Unmap equal IPs must not drift: %+v", res)
	}
}

func TestEvaluateAddsCNVeto(t *testing.T) {
	res := Evaluate(store.ExitPolicy{Enabled: true}, ProbeResult{
		OK: true, EgressIP: "1.0.1.1", Country: "CN", LatencyMS: 5,
	})
	if res.Allowed {
		t.Fatalf("CN IP must be denied: %+v", res)
	}
}
