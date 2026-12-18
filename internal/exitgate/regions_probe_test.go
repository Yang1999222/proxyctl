package exitgate

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func newUkraineTargets(t *testing.T, region string) *geoTargets {
	t.Helper()
	g := newGeoTargets(t)
	g.traceBody = "ip=203.0.113.30\nloc=UA\n"
	g.cisBody = `{"ip":"203.0.113.30","country":"UA"}`
	g.ipinfoBody = `{"ip":"203.0.113.30","region":"` + region + `","city":"Example","country":"UA"}`
	return g
}

func (g *geoTargets) probeArea(t *testing.T, mode string, requireArea bool) ProbeResult {
	t.Helper()
	_, _, _, proxyPort := newMockAuthProxy(t, "areauser", "areasecret123")
	proxyURL := fmt.Sprintf("http://areauser:areasecret123@127.0.0.1:%d", proxyPort)
	return ProbeProxy(context.Background(), proxyURL, ProbeOptions{
		Endpoints:            g.endpoints(),
		Timeout:              5 * time.Second,
		AllowHTTPForTest:     true,
		AnchorMode:           mode,
		RequireSupportedArea: requireArea,
	})
}

func areaPolicy(mode string) store.ExitPolicy {
	p := supportedAreaPolicy(true)
	p.AnchorMode = mode
	return p
}

var nonGeoModes = []string{store.AnchorModeAny, store.AnchorModeCountry, store.AnchorModeStatic}

func TestProbeUkraineSupportedAreaFetchesRegionAndAllowsKyiv(t *testing.T) {
	for _, mode := range nonGeoModes {
		t.Run(mode, func(t *testing.T) {
			g := newUkraineTargets(t, "Kyiv City")
			res := g.probeArea(t, mode, true)
			if !res.OK || res.Region != "Kyiv City" {
				t.Fatalf("res=%+v", res)
			}
			if g.ipinfoHits.Load() != 1 {
				t.Fatalf("UA with supported-area must query ipinfo once, hits=%d", g.ipinfoHits.Load())
			}
			if gate := Evaluate(areaPolicy(mode), res); !gate.Allowed {
				t.Fatalf("UA Kyiv must pass: %+v", gate)
			}
		})
	}
}

func TestProbeUkraineOccupiedRegionDenied(t *testing.T) {
	for _, mode := range nonGeoModes {
		for _, region := range []string{"Crimea", "Sevastopol", "Donetsk Oblast", "Kherson", "Luhansk", "Zaporizhzhia Oblast"} {
			t.Run(mode+"/"+region, func(t *testing.T) {
				g := newUkraineTargets(t, region)
				res := g.probeArea(t, mode, true)
				if !res.OK || g.ipinfoHits.Load() != 1 {
					t.Fatalf("res=%+v ipinfo=%d", res, g.ipinfoHits.Load())
				}
				gate := Evaluate(areaPolicy(mode), res)
				if gate.Allowed || gate.Unknown || !strings.HasPrefix(gate.Reason, ReasonUnsupportedRegion+":") {
					t.Fatalf("occupied region must deny unsupported_region: %+v", gate)
				}
				if strings.Contains(gate.Reason, "203.0.113") {
					t.Fatalf("reason leaked IP: %q", gate.Reason)
				}
				obs := Observation{OK: true, EgressIP: res.EgressIP, Country: res.Country, Region: res.Region, City: res.City, LatencyMS: res.LatencyMS}
				tick := EvaluateSupervisorTick(areaPolicy(mode), nil, false, TickState{}, obs, time.Now().UTC())
				if !tick.Trip || tick.Violation != ReasonUnsupportedRegion || tick.BindAnchor != nil || tick.RecordHistory {
					t.Fatalf("tick=%+v", tick)
				}
			})
		}
	}
}

func TestProbeUkraineMissingRegionUnknown(t *testing.T) {
	for _, mode := range nonGeoModes {
		t.Run(mode, func(t *testing.T) {
			g := newUkraineTargets(t, "  ")
			res := g.probeArea(t, mode, true)
			if res.OK || !strings.Contains(res.Error, "region") {
				t.Fatalf("UA without region must be unknown: %+v", res)
			}
			gate := Evaluate(areaPolicy(mode), res)
			if gate.Allowed || !gate.Unknown {
				t.Fatalf("gate=%+v", gate)
			}
		})
	}
}

func TestEvaluateUkraineWithoutRegionIsUnknown(t *testing.T) {
	for _, mode := range append([]string{""}, nonGeoModes...) {
		gate := Evaluate(areaPolicy(mode), okProbe("203.0.113.30", "UA"))
		if gate.Allowed || !gate.Unknown || !strings.HasPrefix(gate.Reason, ReasonSupportedAreaUnknown+":") {
			t.Fatalf("mode %q: gate=%+v", mode, gate)
		}
		obs := Observation{OK: true, EgressIP: "203.0.113.30", Country: "UA", LatencyMS: 10}
		tick := EvaluateSupervisorTick(areaPolicy(mode), nil, false, TickState{}, obs, time.Now().UTC())
		if tick.Trip || tick.State.ConsecutiveUnknown != 1 || tick.RecordHistory || tick.BindAnchor != nil {
			t.Fatalf("mode %q: missing UA region must be unknown, not drift: %+v", mode, tick)
		}
	}
}

func TestProbeSupportedAreaNonUkraineNeverQueriesIPInfo(t *testing.T) {
	for _, mode := range []string{store.AnchorModeAny, store.AnchorModeCountry} {
		for _, cc := range []string{"US", "DE", "RU"} {
			t.Run(mode+"/"+cc, func(t *testing.T) {
				g := newGeoTargets(t)
				g.traceBody = "ip=203.0.113.30\nloc=" + cc + "\n"
				g.cisBody = `{"ip":"203.0.113.30","country":"` + cc + `"}`
				res := g.probeArea(t, mode, true)
				if !res.OK {
					t.Fatalf("res=%+v", res)
				}
				if g.ipinfoHits.Load() != 0 {
					t.Fatalf("non-UA exit must not query ipinfo, hits=%d", g.ipinfoHits.Load())
				}
			})
		}
	}
}

func TestProbeUkraineFlagOffNeverQueriesIPInfo(t *testing.T) {
	for _, mode := range nonGeoModes {
		t.Run(mode, func(t *testing.T) {
			g := newUkraineTargets(t, "Crimea")
			res := g.probeArea(t, mode, false)
			if !res.OK || res.Region != "" {
				t.Fatalf("res=%+v", res)
			}
			if g.ipinfoHits.Load() != 0 {
				t.Fatalf("flag off must not query ipinfo, hits=%d", g.ipinfoHits.Load())
			}
			off := supportedAreaPolicy(false)
			off.AnchorMode = mode
			if gate := Evaluate(off, res); !gate.Allowed {
				t.Fatalf("flag off must not check UA regions: %+v", gate)
			}
		})
	}
}

func TestProbeUkraineIPInfoCrossCheck(t *testing.T) {
	cases := []struct {
		name   string
		ipinfo string
		ok     bool
	}{
		{"same-family IP differs", `{"ip":"198.51.100.30","region":"Kyiv City","country":"UA"}`, false},
		{"country differs", `{"ip":"203.0.113.30","region":"Kyiv City","country":"PL"}`, false},
		{"other family same country", `{"ip":"2001:db8::30","region":"Kyiv City","country":"UA"}`, true},
		{"other family different country", `{"ip":"2001:db8::30","region":"Kyiv City","country":"PL"}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newUkraineTargets(t, "Kyiv City")
			g.ipinfoBody = tc.ipinfo
			res := g.probeArea(t, store.AnchorModeCountry, true)
			if res.OK != tc.ok {
				t.Fatalf("res=%+v", res)
			}
			if !tc.ok && !strings.Contains(res.Error, "disagree") {
				t.Fatalf("error=%q", res.Error)
			}
			if tc.ok && (res.EgressIP != "203.0.113.30" || res.Region != "Kyiv City") {
				t.Fatalf("res=%+v", res)
			}
		})
	}
}

func TestProbeUkraineSupportedAreaWithoutIPInfoEndpointFailsClosed(t *testing.T) {
	g := newUkraineTargets(t, "Kyiv City")
	_, _, _, proxyPort := newMockAuthProxy(t, "areauser", "areasecret123")
	res := ProbeProxy(context.Background(), fmt.Sprintf("http://areauser:areasecret123@127.0.0.1:%d", proxyPort), ProbeOptions{
		Endpoints:            g.endpoints()[:2],
		Timeout:              5 * time.Second,
		AllowHTTPForTest:     true,
		AnchorMode:           store.AnchorModeCountry,
		RequireSupportedArea: true,
	})
	if res.OK {
		t.Fatalf("UA supported-area without ipinfo endpoint must fail closed: %+v", res)
	}
}

func TestProbeProfileExitPassesRequireSupportedArea(t *testing.T) {
	for _, tc := range []struct {
		require    bool
		wantIPInfo int32
	}{{true, 1}, {false, 0}} {
		t.Run(fmt.Sprint(tc.require), func(t *testing.T) {
			g := newUkraineTargets(t, "Lviv Oblast")
			_, proxyHits, _, proxyPort := newMockAuthProxy(t, "u_area", "p_area_secret")
			req := tc.require
			p := store.BrowserProfile{
				ID:   "prof_0123456789ab",
				Port: proxyPort,
				Auth: store.Auth{Username: "u_area", Password: "p_area_secret"},
				ExitPolicy: store.ExitPolicy{
					Enabled: true, AnchorMode: store.AnchorModeCountry, TimeoutSec: 5, RequireSupportedArea: &req,
				},
			}
			gate := CheckProfile(context.Background(), p, ProbeOptions{Endpoints: g.endpoints(), AllowHTTPForTest: true})
			if !gate.Allowed {
				t.Fatalf("gate=%+v", gate)
			}
			if g.ipinfoHits.Load() != tc.wantIPInfo {
				t.Fatalf("ipinfo hits=%d want %d", g.ipinfoHits.Load(), tc.wantIPInfo)
			}
			if proxyHits.Load() != 2+tc.wantIPInfo {
				t.Fatalf("every probe must use the profile proxy, hits=%d", proxyHits.Load())
			}
		})
	}
}
