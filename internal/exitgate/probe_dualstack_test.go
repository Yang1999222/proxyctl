package exitgate

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func cnIPv6Fixture(t *testing.T) string {
	t.Helper()
	loadCNTables()
	if cnLoadErr != nil || len(cnIPv6) == 0 {
		t.Fatalf("CN IPv6 tables unavailable: %v", cnLoadErr)
	}
	return cnIPv6[0].Addr().String()
}

func TestProbeProxyDualStackSameCountryOK(t *testing.T) {
	cases := []struct {
		name          string
		mode          string
		trace, cis    string
		ipinfo        string
		wantPrimary   string
		wantSecondary string
		wantIPInfo    int32
	}{
		{
			name:          "v6 primary v4 cross-check",
			mode:          store.AnchorModeAny,
			trace:         "ip=2001:db8::20\nloc=US\n",
			cis:           `{"ip":"203.0.113.20","country":"US"}`,
			wantPrimary:   "2001:db8::20",
			wantSecondary: "203.0.113.20",
		},
		{
			name:          "v4 primary v6 cross-check",
			mode:          store.AnchorModeCountry,
			trace:         "ip=203.0.113.20\nloc=US\n",
			cis:           `{"ip":"2001:db8::20","country":"us"}`,
			wantPrimary:   "203.0.113.20",
			wantSecondary: "2001:db8::20",
		},
		{
			name:          "v6 primary, ipinfo v4 matches country.is v4",
			mode:          store.AnchorModeCity,
			trace:         "ip=2001:db8::20\nloc=US\n",
			cis:           `{"ip":"203.0.113.20","country":"US"}`,
			ipinfo:        `{"ip":"203.0.113.20","city":"Los Angeles","region":"California","country":"US"}`,
			wantPrimary:   "2001:db8::20",
			wantSecondary: "203.0.113.20",
			wantIPInfo:    1,
		},
		{
			name:          "v4 sources agree, ipinfo reports v6",
			mode:          store.AnchorModeRegion,
			trace:         "ip=203.0.113.20\nloc=US\n",
			cis:           `{"ip":"203.0.113.20","country":"US"}`,
			ipinfo:        `{"ip":"2001:db8::20","region":"California","country":"US"}`,
			wantPrimary:   "203.0.113.20",
			wantSecondary: "2001:db8::20",
			wantIPInfo:    1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGeoTargets(t)
			g.traceBody, g.cisBody = tc.trace, tc.cis
			if tc.ipinfo != "" {
				g.ipinfoBody = tc.ipinfo
			}
			res, _ := g.probe(t, tc.mode)
			if !res.OK {
				t.Fatalf("dual-stack exit with agreeing country must be OK: %+v", res)
			}
			if res.EgressIP != tc.wantPrimary || res.Country != "US" {
				t.Fatalf("primary source IP must be EgressIP: %+v", res)
			}
			if len(res.SecondaryIPs) != 1 || res.SecondaryIPs[0] != tc.wantSecondary {
				t.Fatalf("secondary=%v want %s", res.SecondaryIPs, tc.wantSecondary)
			}
			if g.ipinfoHits.Load() != tc.wantIPInfo {
				t.Fatalf("ipinfo hits=%d want %d", g.ipinfoHits.Load(), tc.wantIPInfo)
			}
			if gate := Evaluate(store.ExitPolicy{Enabled: true, AnchorMode: tc.mode}, res); !gate.Allowed {
				t.Fatalf("gate=%+v", gate)
			}
		})
	}
}

func TestProbeProxySameFamilySourcesHaveNoSecondary(t *testing.T) {
	g := newGeoTargets(t)
	res, _ := g.probe(t, store.AnchorModeCity)
	if !res.OK || len(res.SecondaryIPs) != 0 {
		t.Fatalf("res=%+v", res)
	}
}

func TestProbeResultSecondaryIPsNotSerialized(t *testing.T) {
	b, err := json.Marshal(GateResult{Probe: ProbeResult{OK: true, EgressIP: "2001:db8::20", SecondaryIPs: []string{"203.0.113.20"}}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "203.0.113.20") {
		t.Fatalf("secondary IP must not be serialized: %s", b)
	}
}

func TestProbeProxyDualStackCNVetoOnSecondary(t *testing.T) {
	cn6 := cnIPv6Fixture(t)
	g := newGeoTargets(t)
	g.cisBody = `{"ip":"` + cn6 + `","country":"US"}`
	res, _ := g.probe(t, store.AnchorModeAny)
	if !res.OK || res.EgressIP != "203.0.113.20" {
		t.Fatalf("res=%+v", res)
	}
	gate := Evaluate(store.ExitPolicy{Enabled: true}, res)
	if gate.Allowed || !strings.HasPrefix(gate.Reason, "mainland_cn") {
		t.Fatalf("CN v6 on cross-check source must veto even with clean v4 primary: %+v", gate)
	}
}

func TestEvaluateCNVetoAppliesToEveryReportedIP(t *testing.T) {
	cn6 := cnIPv6Fixture(t)
	cases := []struct {
		name      string
		primary   string
		secondary []string
	}{
		{"clean v4 primary, CN v6 secondary", "203.0.113.20", []string{cn6}},
		{"clean v6 primary, CN v4 secondary", "2001:db8::20", []string{"1.0.1.1"}},
		{"CN v6 primary, clean v4 secondary", cn6, []string{"203.0.113.20"}},
		{"CN v4 primary, clean v6 secondary", "1.0.1.1", []string{"2001:db8::20"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			probe := ProbeResult{OK: true, EgressIP: tc.primary, SecondaryIPs: tc.secondary, Country: "US", LatencyMS: 5}
			gate := Evaluate(store.ExitPolicy{Enabled: true}, probe)
			if gate.Allowed || !strings.HasPrefix(gate.Reason, "mainland_cn") {
				t.Fatalf("gate=%+v", gate)
			}
			obs := Observation{OK: true, EgressIP: tc.primary, SecondaryIPs: tc.secondary, Country: "US", LatencyMS: 5}
			tick := EvaluateSupervisorTick(store.ExitPolicy{Enabled: true}, nil, false, TickState{}, obs, time.Now().UTC())
			if !tick.Trip || tick.Violation != "mainland_cn" {
				t.Fatalf("tick=%+v", tick)
			}
		})
	}
	clean := Evaluate(store.ExitPolicy{Enabled: true}, ProbeResult{OK: true, EgressIP: "2001:db8::20", SecondaryIPs: []string{"203.0.113.20"}, Country: "US"})
	if !clean.Allowed {
		t.Fatalf("clean dual-stack must pass: %+v", clean)
	}
}

func TestEvaluateInvalidSecondaryIPDenied(t *testing.T) {
	gate := Evaluate(store.ExitPolicy{Enabled: true}, ProbeResult{OK: true, EgressIP: "203.0.113.20", SecondaryIPs: []string{"bogus"}, Country: "US"})
	if gate.Allowed {
		t.Fatalf("gate=%+v", gate)
	}
	obs := Observation{OK: true, EgressIP: "203.0.113.20", SecondaryIPs: []string{"bogus"}, Country: "US"}
	tick := EvaluateSupervisorTick(store.ExitPolicy{Enabled: true}, nil, false, TickState{}, obs, time.Now().UTC())
	if tick.Trip || tick.State.ConsecutiveUnknown != 1 || tick.RecordHistory {
		t.Fatalf("invalid secondary must be unknown: %+v", tick)
	}
}

func TestEvaluateBoundIPv4DualStack(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, BoundIPv4: "203.0.113.20"}
	cases := []struct {
		name      string
		primary   string
		secondary []string
		allowed   bool
		reason    string
	}{
		{"v6 only", "2001:db8::20", nil, false, ReasonNoIPv4ForBound},
		{"v6 primary, matching v4 secondary", "2001:db8::20", []string{"203.0.113.20"}, true, ""},
		{"v6 primary, other v4 secondary", "2001:db8::20", []string{"203.0.113.21"}, false, "does not match bound IPv4"},
		{"matching v4 primary, v6 secondary", "203.0.113.20", []string{"2001:db8::20"}, true, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gate := Evaluate(policy, ProbeResult{OK: true, EgressIP: tc.primary, SecondaryIPs: tc.secondary, Country: "US"})
			if gate.Allowed != tc.allowed || !strings.Contains(gate.Reason, tc.reason) {
				t.Fatalf("gate=%+v", gate)
			}
		})
	}
}

func TestEvaluateSupervisorTickBoundIPv4WithOnlyIPv6IsUnknown(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, BoundIPv4: "203.0.113.20"}
	obs := Observation{OK: true, EgressIP: "2001:db8::20", Country: "US", LatencyMS: 5}
	st := TickState{}
	var res TickResult
	for i := 0; i < MaxConsecutiveUnknown; i++ {
		res = EvaluateSupervisorTick(policy, nil, false, st, obs, time.Now().UTC())
		if i < MaxConsecutiveUnknown-1 && (res.Trip || res.RecordHistory) {
			t.Fatalf("v6-only with bound_ipv4 must be unknown, not a trip: %+v", res)
		}
		st = res.State
	}
	if !res.Trip || res.Violation != "probe_unknown" {
		t.Fatalf("res=%+v", res)
	}
}

func TestEvaluateSupervisorTickStaticAnchorStaysStrictOnDualStack(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeStatic}
	now := time.Now().UTC()

	v4Anchor := &store.ExitAnchor{IP: "203.0.113.20", CountryCode: "US"}
	obs := Observation{OK: true, EgressIP: "2001:db8::20", SecondaryIPs: []string{"203.0.113.20"}, Country: "US", LatencyMS: 5}
	res := EvaluateSupervisorTick(policy, v4Anchor, false, TickState{}, obs, now)
	if !res.Trip || res.Violation != "ip_drift" {
		t.Fatalf("static anchor must match the primary egress IP exactly: %+v", res)
	}

	v6Anchor := &store.ExitAnchor{IP: "2001:db8::20", CountryCode: "US"}
	res = EvaluateSupervisorTick(policy, v6Anchor, false, TickState{}, obs, now)
	if res.Trip {
		t.Fatalf("primary matches static anchor: %+v", res)
	}

	bind := EvaluateSupervisorTick(policy, nil, false, TickState{}, obs, now)
	if bind.BindAnchor == nil || bind.BindAnchor.IP != "2001:db8::20" {
		t.Fatalf("static anchor must bind the primary egress IP: %+v", bind)
	}
}

func TestProbeProxyStaticModeDualStackUsesPrimaryIP(t *testing.T) {
	g := newGeoTargets(t)
	g.traceBody = "ip=2001:db8::20\nloc=US\n"
	res, _ := g.probe(t, store.AnchorModeStatic)
	if !res.OK || res.EgressIP != "2001:db8::20" {
		t.Fatalf("res=%+v", res)
	}
	obs := Observation{OK: true, EgressIP: res.EgressIP, SecondaryIPs: res.SecondaryIPs, Country: res.Country, LatencyMS: res.LatencyMS}
	tick := EvaluateSupervisorTick(store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeStatic},
		&store.ExitAnchor{IP: "203.0.113.20", CountryCode: "US"}, false, TickState{}, obs, time.Now().UTC())
	if !tick.Trip || tick.Violation != "ip_drift" {
		t.Fatalf("v4 static anchor vs v6 primary must drift: %+v", tick)
	}
}
