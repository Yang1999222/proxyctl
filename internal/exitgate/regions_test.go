package exitgate

import (
	"strings"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func supportedAreaPolicy(require bool) store.ExitPolicy {
	return store.ExitPolicy{Enabled: true, RequireSupportedArea: &require}
}

func okProbe(ip, cc string) ProbeResult {
	return ProbeResult{OK: true, EgressIP: ip, Country: cc, LatencyMS: 10, CheckedAt: time.Now().UTC()}
}

const officialSupportedRegionCount = 185

func TestClaudeSupportedRegionsTableIsWellFormed(t *testing.T) {
	if len(ClaudeSupportedRegions) != officialSupportedRegionCount {
		t.Fatalf("supported-area table has %d codes, official page lists %d", len(ClaudeSupportedRegions), officialSupportedRegionCount)
	}
	for _, table := range []map[string]struct{}{ClaudeSupportedRegions, ClaudeSupportedTerritories} {
		for cc := range table {
			if !isISO2Country(cc) {
				t.Fatalf("invalid table entry %q", cc)
			}
		}
	}
	for cc := range ClaudeSupportedTerritories {
		if _, dup := ClaudeSupportedRegions[cc]; dup {
			t.Fatalf("%s is in both the country and territory tables", cc)
		}
	}
	for _, cc := range []string{"US", "GB", "UA", "TW", "PS", "VA", "CD", "CG", "SS", "NI"} {
		if !IsSupportedRegion(cc) {
			t.Fatalf("%s is listed on the official page", cc)
		}
	}
	for _, cc := range []string{"CN", "HK", "MO", "RU", "BY", "IR", "KP", "SY", "CU", "VE", "AF", "MM", "YE", "XK", "CK", "NU", "EH", "AQ"} {
		if IsSupportedRegion(cc) {
			t.Fatalf("%s must not be supported", cc)
		}
	}
}

func TestClaudeSupportedTerritories(t *testing.T) {
	for _, cc := range []string{"PR", "GU", "VI", "RE", "GI", "JE", "CW", "GL", "AX", "pr", " gu "} {
		if !IsSupportedRegion(cc) {
			t.Fatalf("territory %q should be supported", cc)
		}
	}
	for _, cc := range []string{"HK", "MO", "CN", "CK", "NU"} {
		if _, ok := ClaudeSupportedTerritories[cc]; ok {
			t.Fatalf("%s must not be in the territory table", cc)
		}
	}
}

func TestIsUnsupportedSubdivisionUkraine(t *testing.T) {
	for _, region := range []string{
		"Crimea", "Autonomous Republic of Crimea", "Republic of Crimea", "Sevastopol", "Sevastopol City",
		"Donetsk Oblast", "Donetsk", "Donets'k Oblast", "Donetsk People's Republic",
		"Kherson Oblast", "Luhansk Oblast", "Lugansk", "Luhansk People's Republic",
		"Zaporizhzhia Oblast", "Zaporizhia", "zaporizhzhya oblast", "Zaporozhye", "  CRIMEA ",
	} {
		if !IsUnsupportedSubdivision("UA", region) {
			t.Fatalf("UA region %q must be excluded", region)
		}
		if !IsUnsupportedSubdivision(" ua ", region) {
			t.Fatalf("lower-case UA with region %q must be excluded", region)
		}
	}
	for _, tc := range []struct{ cc, region string }{
		{"UA", "Kyiv City"}, {"UA", "Lviv Oblast"}, {"UA", "Odesa Oblast"}, {"UA", ""},
		{"US", "Crimea"}, {"RU", "Donetsk"}, {"", "Crimea"},
	} {
		if IsUnsupportedSubdivision(tc.cc, tc.region) {
			t.Fatalf("%q/%q must not be flagged", tc.cc, tc.region)
		}
	}
}

func TestEvaluateSupervisorTickUkraineExcludedRegionTrips(t *testing.T) {
	policy := supportedAreaPolicy(true)
	policy.AnchorMode = store.AnchorModeRegion
	obs := Observation{OK: true, EgressIP: "203.0.113.10", Country: "UA", Region: "Autonomous Republic of Crimea", LatencyMS: 10}
	res := EvaluateSupervisorTick(policy, nil, false, TickState{}, obs, time.Now().UTC())
	if !res.Trip || res.Violation != ReasonUnsupportedRegion || res.BindAnchor != nil || res.RecordHistory {
		t.Fatalf("excluded UA region must trip unsupported_region: %+v", res)
	}
	if strings.Contains(res.Reason, "203.0.113") {
		t.Fatalf("reason leaked IP: %q", res.Reason)
	}

	obs.Region = "Lviv Oblast"
	if res := EvaluateSupervisorTick(policy, nil, false, TickState{}, obs, time.Now().UTC()); res.Trip {
		t.Fatalf("supported UA region must pass: %+v", res)
	}

	off := supportedAreaPolicy(false)
	off.AnchorMode = store.AnchorModeRegion
	obs.Region = "Crimea"
	if res := EvaluateSupervisorTick(off, nil, false, TickState{}, obs, time.Now().UTC()); res.Trip {
		t.Fatalf("flag off must not check subdivisions: %+v", res)
	}
}

func TestIsSupportedRegionNormalizes(t *testing.T) {
	for _, in := range []string{"US", "us", " jp ", "\tGb\n"} {
		if !IsSupportedRegion(in) {
			t.Fatalf("%q should normalize to a supported code", in)
		}
	}
	for _, in := range []string{"", " ", "U", "USA", "u1", "cn"} {
		if IsSupportedRegion(in) {
			t.Fatalf("%q must not be supported", in)
		}
	}
}

func TestEvaluateSupportedAreaAllowsSupportedCountry(t *testing.T) {
	res := Evaluate(supportedAreaPolicy(true), okProbe("203.0.113.10", "US"))
	if !res.Allowed || !res.Enforced || res.Unknown {
		t.Fatalf("supported country must pass: %+v", res)
	}
}

func TestEvaluateSupportedAreaDeniesUnsupportedCountry(t *testing.T) {
	res := Evaluate(supportedAreaPolicy(true), okProbe("203.0.113.10", "RU"))
	if res.Allowed || res.Unknown {
		t.Fatalf("unsupported country must deny (non-unknown): %+v", res)
	}
	if !strings.HasPrefix(res.Reason, ReasonUnsupportedRegion+":") {
		t.Fatalf("reason=%q", res.Reason)
	}
	if strings.Contains(res.Reason, "203.0.113") {
		t.Fatalf("reason must not contain egress IP: %q", res.Reason)
	}
}

func TestEvaluateSupportedAreaNormalizesProbeCountry(t *testing.T) {
	if res := Evaluate(supportedAreaPolicy(true), okProbe("203.0.113.10", " jp ")); !res.Allowed {
		t.Fatalf("lower-case/whitespace supported country must pass: %+v", res)
	}
	res := Evaluate(supportedAreaPolicy(true), okProbe("203.0.113.10", " ru\n"))
	if res.Allowed || !strings.Contains(res.Reason, "RU") {
		t.Fatalf("lower-case unsupported country must deny with normalized code: %+v", res)
	}
}

func TestEvaluateSupportedAreaNotCheckedWhenFlagOff(t *testing.T) {
	for _, p := range []store.ExitPolicy{supportedAreaPolicy(false), {Enabled: true}} {
		if res := Evaluate(p, okProbe("203.0.113.10", "RU")); !res.Allowed {
			t.Fatalf("flag off must not check supported area: %+v", res)
		}
		if res := Evaluate(p, okProbe("203.0.113.10", "")); !res.Allowed {
			t.Fatalf("flag off must not require a country: %+v", res)
		}
	}
}

func TestEvaluateSupportedAreaUnknownCountryFailsClosed(t *testing.T) {
	for _, cc := range []string{"", "  ", "XYZ", "1A"} {
		res := Evaluate(supportedAreaPolicy(true), okProbe("203.0.113.10", cc))
		if res.Allowed || !res.Unknown || !res.Enforced {
			t.Fatalf("unknown country %q with flag must deny as unknown: %+v", cc, res)
		}
		if !strings.HasPrefix(res.Reason, ReasonSupportedAreaUnknown+":") {
			t.Fatalf("reason=%q", res.Reason)
		}
	}
}

func TestEvaluateSupportedAreaCNCIDRVetoFirst(t *testing.T) {
	res := Evaluate(supportedAreaPolicy(true), okProbe("1.0.1.1", "US"))
	if res.Allowed || !strings.HasPrefix(res.Reason, "mainland_cn") {
		t.Fatalf("CN CIDR veto must win over a supported probe country: %+v", res)
	}
	res = Evaluate(supportedAreaPolicy(true), okProbe("1.0.1.1", ""))
	if res.Allowed || res.Unknown || !strings.HasPrefix(res.Reason, "mainland_cn") {
		t.Fatalf("CN CIDR veto must win over unknown country: %+v", res)
	}
}

func TestEvaluateSupportedAreaProbeCountryCNDenied(t *testing.T) {
	res := Evaluate(supportedAreaPolicy(true), okProbe("203.0.113.10", "CN"))
	if res.Allowed || !strings.HasPrefix(res.Reason, ReasonUnsupportedRegion) {
		t.Fatalf("probe country CN must be unsupported: %+v", res)
	}
}

func TestEvaluateSupportedAreaDisabledPolicyNotEnforced(t *testing.T) {
	p := supportedAreaPolicy(true)
	p.Enabled = false
	if res := Evaluate(p, okProbe("203.0.113.10", "RU")); !res.Allowed || res.Enforced {
		t.Fatalf("disabled policy must not enforce: %+v", res)
	}
}

func TestEvaluateSupervisorTickUnsupportedRegionTripsImmediately(t *testing.T) {
	policy := supportedAreaPolicy(true)
	obs := Observation{OK: true, EgressIP: "203.0.113.10", Country: "ru", LatencyMS: 10}
	res := EvaluateSupervisorTick(policy, nil, false, TickState{ConsecutiveUnknown: 2}, obs, time.Now().UTC())
	if !res.Trip || res.Violation != ReasonUnsupportedRegion {
		t.Fatalf("expected unsupported_region trip, got %+v", res)
	}
	if res.State.ConsecutiveUnknown != 0 {
		t.Fatalf("definitive verdict must reset unknown streak: %+v", res.State)
	}
	if res.RecordHistory || res.BindAnchor != nil {
		t.Fatalf("denied tick must not record history or bind anchor: %+v", res)
	}
}

func TestEvaluateSupervisorTickSupportedAreaUnknownCountsAsUnknown(t *testing.T) {
	policy := supportedAreaPolicy(true)
	obs := Observation{OK: true, EgressIP: "203.0.113.10", Country: "", LatencyMS: 10}
	now := time.Now().UTC()
	st := TickState{}
	var res TickResult
	for i := 0; i < MaxConsecutiveUnknown; i++ {
		res = EvaluateSupervisorTick(policy, nil, false, st, obs, now)
		st = res.State
		if i < MaxConsecutiveUnknown-1 && res.Trip {
			t.Fatalf("unknown country must not trip before threshold (tick %d): %+v", i+1, res)
		}
		if res.RecordHistory || res.BindAnchor != nil {
			t.Fatalf("unknown tick must not record history or bind anchor: %+v", res)
		}
	}
	if !res.Trip || res.Violation != "probe_unknown" {
		t.Fatalf("expected probe_unknown trip at threshold, got %+v", res)
	}
}

func TestEvaluateSupervisorTickSupportedAreaPasses(t *testing.T) {
	policy := supportedAreaPolicy(true)
	obs := Observation{OK: true, EgressIP: "203.0.113.10", Country: "US", LatencyMS: 10}
	res := EvaluateSupervisorTick(policy, nil, false, TickState{ConsecutiveUnknown: 1}, obs, time.Now().UTC())
	if res.Trip || res.State.ConsecutiveUnknown != 0 || !res.RecordHistory {
		t.Fatalf("supported country tick must pass: %+v", res)
	}
}
