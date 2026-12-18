package exitgate

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

type geoTargets struct {
	srv        *httptest.Server
	traceBody  string
	cisBody    string
	ipinfoBody string
	traceHits  atomic.Int32
	cisHits    atomic.Int32
	ipinfoHits atomic.Int32
	mu         sync.Mutex
	userAgents []string
}

func newGeoTargets(t *testing.T) *geoTargets {
	t.Helper()
	g := &geoTargets{
		traceBody:  "fl=1f1\nh=www.cloudflare.com\nip=203.0.113.20\nts=1\nvisit_scheme=https\nloc=US\ntls=TLSv1.3\n",
		cisBody:    `{"ip":"203.0.113.20","country":"US"}`,
		ipinfoBody: `{"ip":"203.0.113.20","city":"  Los Angeles ","region":" California ","country":"US","org":"AS64500 Example"}`,
	}
	g.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.userAgents = append(g.userAgents, r.Header.Get("User-Agent"))
		g.mu.Unlock()
		switch r.URL.Path {
		case "/trace":
			g.traceHits.Add(1)
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(g.traceBody))
		case "/cis":
			g.cisHits.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(g.cisBody))
		case "/ipinfo":
			g.ipinfoHits.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(g.ipinfoBody))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(g.srv.Close)
	return g
}

func (g *geoTargets) endpoints() []ProbeEndpoint {
	return []ProbeEndpoint{
		{URL: g.srv.URL + "/trace", Kind: KindCloudflareTrace},
		{URL: g.srv.URL + "/cis", Kind: KindCountryIs},
		{URL: g.srv.URL + "/ipinfo", Kind: KindIPInfo},
	}
}

func (g *geoTargets) probe(t *testing.T, mode string) (ProbeResult, *atomic.Int32) {
	t.Helper()
	_, proxyHits, _, proxyPort := newMockAuthProxy(t, "geouser", "geosecret123")
	proxyURL := fmt.Sprintf("http://geouser:geosecret123@127.0.0.1:%d", proxyPort)
	res := ProbeProxy(context.Background(), proxyURL, ProbeOptions{
		Endpoints:        g.endpoints(),
		Timeout:          5 * time.Second,
		AllowHTTPForTest: true,
		AnchorMode:       mode,
	})
	return res, proxyHits
}

func TestDefaultProbeEndpointsMatchDesign(t *testing.T) {
	if len(DefaultProbeEndpoints) != 3 {
		t.Fatalf("endpoints=%+v", DefaultProbeEndpoints)
	}
	want := []ProbeEndpoint{
		{URL: "https://www.cloudflare.com/cdn-cgi/trace", Kind: KindCloudflareTrace},
		{URL: "https://api.country.is/", Kind: KindCountryIs},
		{URL: "https://ipinfo.io/json", Kind: KindIPInfo},
	}
	for i := range want {
		if DefaultProbeEndpoints[i] != want[i] {
			t.Fatalf("endpoint[%d]=%+v want %+v", i, DefaultProbeEndpoints[i], want[i])
		}
	}
	for _, ep := range DefaultProbeEndpoints {
		if strings.Contains(ep.URL, "ifconfig.co") {
			t.Fatal("ifconfig.co must not be a default endpoint")
		}
	}
}

func TestProbeProxyNeverQueriesIPInfoOutsideRegionCity(t *testing.T) {
	for _, mode := range []string{"", store.AnchorModeAny, store.AnchorModeCountry, store.AnchorModeStatic} {
		t.Run("mode="+mode, func(t *testing.T) {
			g := newGeoTargets(t)
			res, proxyHits := g.probe(t, mode)
			if !res.OK {
				t.Fatalf("probe failed: %+v", res)
			}
			if g.ipinfoHits.Load() != 0 {
				t.Fatalf("ipinfo must not be queried in mode %q", mode)
			}
			if g.traceHits.Load() != 1 || g.cisHits.Load() != 1 || proxyHits.Load() != 2 {
				t.Fatalf("trace=%d cis=%d proxy=%d", g.traceHits.Load(), g.cisHits.Load(), proxyHits.Load())
			}
			if res.Region != "" || res.City != "" {
				t.Fatalf("region/city must stay empty without ipinfo: %+v", res)
			}
			if res.EgressIP != "203.0.113.20" || res.Country != "US" {
				t.Fatalf("res=%+v", res)
			}
		})
	}
}

func TestProbeProxyQueriesIPInfoForRegionCity(t *testing.T) {
	for _, mode := range []string{store.AnchorModeRegion, store.AnchorModeCity, " CITY "} {
		t.Run("mode="+mode, func(t *testing.T) {
			g := newGeoTargets(t)
			res, proxyHits := g.probe(t, mode)
			if !res.OK {
				t.Fatalf("probe failed: %+v", res)
			}
			if g.ipinfoHits.Load() != 1 || proxyHits.Load() != 3 {
				t.Fatalf("ipinfo=%d proxy=%d", g.ipinfoHits.Load(), proxyHits.Load())
			}
			if res.Region != "California" || res.City != "Los Angeles" {
				t.Fatalf("region/city not populated (trimmed): %+v", res)
			}
		})
	}
}

func TestProbeProxyGeoMissingFieldsUnknown(t *testing.T) {
	t.Run("city mode missing city", func(t *testing.T) {
		g := newGeoTargets(t)
		g.ipinfoBody = `{"ip":"203.0.113.20","region":"California","country":"US"}`
		res, _ := g.probe(t, store.AnchorModeCity)
		if res.OK || !strings.Contains(res.Error, "city") {
			t.Fatalf("missing city must be unknown: %+v", res)
		}
	})
	t.Run("region mode missing region", func(t *testing.T) {
		g := newGeoTargets(t)
		g.ipinfoBody = `{"ip":"203.0.113.20","city":"Los Angeles","region":"  ","country":"US"}`
		res, _ := g.probe(t, store.AnchorModeRegion)
		if res.OK || !strings.Contains(res.Error, "region") {
			t.Fatalf("missing region must be unknown: %+v", res)
		}
	})
	t.Run("region mode tolerates missing city", func(t *testing.T) {
		g := newGeoTargets(t)
		g.ipinfoBody = `{"ip":"203.0.113.20","region":"California","country":"US"}`
		res, _ := g.probe(t, store.AnchorModeRegion)
		if !res.OK || res.Region != "California" || res.City != "" {
			t.Fatalf("res=%+v", res)
		}
	})
}

func TestProbeProxyCrossCheckMismatchUnknown(t *testing.T) {
	cases := []struct {
		name       string
		mode       string
		mutate     func(g *geoTargets)
		wantIPInfo int32
	}{
		{
			name: "ipinfo ip differs from primary",
			mode: store.AnchorModeCity,
			mutate: func(g *geoTargets) {
				g.ipinfoBody = `{"ip":"198.51.100.9","city":"Los Angeles","region":"California","country":"US"}`
			},
			wantIPInfo: 1,
		},
		{
			name: "ipinfo country differs from primary",
			mode: store.AnchorModeRegion,
			mutate: func(g *geoTargets) {
				g.ipinfoBody = `{"ip":"203.0.113.20","city":"Toronto","region":"Ontario","country":"CA"}`
			},
			wantIPInfo: 1,
		},
		{
			name:   "country.is country differs from trace",
			mode:   store.AnchorModeRegion,
			mutate: func(g *geoTargets) { g.cisBody = `{"ip":"203.0.113.20","country":"JP"}` },
		},
		{
			name:   "country.is ip differs from trace",
			mode:   store.AnchorModeCountry,
			mutate: func(g *geoTargets) { g.cisBody = `{"ip":"198.51.100.9","country":"US"}` },
		},
		{
			name:   "trace loc missing while country.is has one",
			mode:   store.AnchorModeAny,
			mutate: func(g *geoTargets) { g.traceBody = "ip=203.0.113.20\nloc=T1\n" },
		},
		{
			name: "ipv6 primary vs different ipv6 cross-check",
			mode: store.AnchorModeAny,
			mutate: func(g *geoTargets) {
				g.traceBody = "ip=2001:db8::20\nloc=US\n"
				g.cisBody = `{"ip":"2001:db8::21","country":"US"}`
			},
		},
		{
			name: "ipv6 primary vs ipv4 cross-check different country",
			mode: store.AnchorModeAny,
			mutate: func(g *geoTargets) {
				g.traceBody = "ip=2001:db8::20\nloc=US\n"
				g.cisBody = `{"ip":"203.0.113.20","country":"CA"}`
			},
		},
		{
			name: "mixed family without any country",
			mode: store.AnchorModeAny,
			mutate: func(g *geoTargets) {
				g.traceBody = "ip=2001:db8::20\nloc=T1\n"
				g.cisBody = `{"ip":"203.0.113.20"}`
			},
		},
		{
			name: "ipinfo same-family ip differs while family-mixed sources agree",
			mode: store.AnchorModeCity,
			mutate: func(g *geoTargets) {
				g.traceBody = "ip=2001:db8::20\nloc=US\n"
				g.ipinfoBody = `{"ip":"198.51.100.9","city":"Los Angeles","region":"California","country":"US"}`
			},
			wantIPInfo: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGeoTargets(t)
			tc.mutate(g)
			res, _ := g.probe(t, tc.mode)
			if res.OK {
				t.Fatalf("source disagreement must be unknown: %+v", res)
			}
			if !strings.Contains(res.Error, "disagree") {
				t.Fatalf("error=%q", res.Error)
			}
			if strings.Contains(res.Error, "203.0.113") || strings.Contains(res.Error, "198.51.100") || strings.Contains(res.Error, "2001:db8") {
				t.Fatalf("error must not include egress IPs: %q", res.Error)
			}
			if g.ipinfoHits.Load() != tc.wantIPInfo {
				t.Fatalf("ipinfo hits=%d want %d", g.ipinfoHits.Load(), tc.wantIPInfo)
			}
			gate := Evaluate(store.ExitPolicy{Enabled: true, AnchorMode: tc.mode}, res)
			if gate.Allowed {
				t.Fatalf("launch gate must deny unknown probe: %+v", gate)
			}
		})
	}
}

func TestProbeProxyPrimaryFailureDoesNotQueryOthers(t *testing.T) {
	g := newGeoTargets(t)
	g.traceBody = "not a trace"
	res, _ := g.probe(t, store.AnchorModeCity)
	if res.OK {
		t.Fatalf("unparsable primary must fail closed: %+v", res)
	}
	if g.cisHits.Load() != 0 || g.ipinfoHits.Load() != 0 {
		t.Fatalf("no fallback after primary failure: cis=%d ipinfo=%d", g.cisHits.Load(), g.ipinfoHits.Load())
	}
}

func TestProbeProxyRegionCityWithoutIPInfoEndpointFailsClosed(t *testing.T) {
	g := newGeoTargets(t)
	_, proxyHits, _, proxyPort := newMockAuthProxy(t, "geouser", "geosecret123")
	proxyURL := fmt.Sprintf("http://geouser:geosecret123@127.0.0.1:%d", proxyPort)
	res := ProbeProxy(context.Background(), proxyURL, ProbeOptions{
		Endpoints:        g.endpoints()[:2],
		Timeout:          5 * time.Second,
		AllowHTTPForTest: true,
		AnchorMode:       store.AnchorModeCity,
	})
	if res.OK {
		t.Fatalf("city mode without ipinfo endpoint must fail closed: %+v", res)
	}
	if proxyHits.Load() != 0 {
		t.Fatalf("no request expected, proxy hits=%d", proxyHits.Load())
	}
}

func TestProbeProxyUsesFixedNeutralUserAgent(t *testing.T) {
	g := newGeoTargets(t)
	res, _ := g.probe(t, store.AnchorModeCity)
	if !res.OK {
		t.Fatalf("probe failed: %+v", res)
	}
	want := ProbeUserAgent()
	if !strings.HasPrefix(want, "proxyctl-exit-probe/") {
		t.Fatalf("UA=%q", want)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.userAgents) != 3 {
		t.Fatalf("requests=%d", len(g.userAgents))
	}
	for _, ua := range g.userAgents {
		if ua != want || strings.Contains(ua, "Go-http-client") {
			t.Fatalf("UA=%q want %q", ua, want)
		}
	}
}

func TestProbeProxyIgnoresHTTPSProxyEnv(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	dead := fmt.Sprintf("http://127.0.0.1:%d", ln.Addr().(*net.TCPAddr).Port)
	_ = ln.Close()
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(k, dead)
	}
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")

	g := newGeoTargets(t)
	res, proxyHits := g.probe(t, store.AnchorModeCity)
	if !res.OK {
		t.Fatalf("env proxy must not affect probe: %+v", res)
	}
	if proxyHits.Load() != 3 {
		t.Fatalf("every request must go through the profile proxy, hits=%d", proxyHits.Load())
	}
}

func TestProbeProfileExitUsesProfileAnchorMode(t *testing.T) {
	for _, tc := range []struct {
		mode       string
		wantIPInfo int32
	}{
		{store.AnchorModeCountry, 0},
		{store.AnchorModeCity, 1},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			g := newGeoTargets(t)
			_, _, _, proxyPort := newMockAuthProxy(t, "u_geo", "p_geo_secret")
			p := store.BrowserProfile{
				ID:         "prof_0123456789ab",
				Port:       proxyPort,
				Auth:       store.Auth{Username: "u_geo", Password: "p_geo_secret"},
				ExitPolicy: store.ExitPolicy{Enabled: true, AnchorMode: tc.mode, TimeoutSec: 5},
			}
			res := ProbeProfileExit(context.Background(), p, ProbeOptions{
				Endpoints:        g.endpoints(),
				AllowHTTPForTest: true,
				AnchorMode:       store.AnchorModeAny,
			})
			if !res.OK {
				t.Fatalf("probe failed: %+v", res)
			}
			if g.ipinfoHits.Load() != tc.wantIPInfo {
				t.Fatalf("ipinfo hits=%d want %d", g.ipinfoHits.Load(), tc.wantIPInfo)
			}
		})
	}
}

func TestParseCloudflareTrace(t *testing.T) {
	f, err := parseCloudflareTrace([]byte("fl=x\nip=198.51.100.4\nloc=jp\n"))
	if err != nil || f.IP != "198.51.100.4" || f.Country != "JP" {
		t.Fatalf("f=%+v err=%v", f, err)
	}
	f, err = parseCloudflareTrace([]byte("ip=2001:db8::4\nloc=T1\n"))
	if err != nil || f.IP != "2001:db8::4" || f.Country != "" {
		t.Fatalf("non-ISO loc must be empty: f=%+v err=%v", f, err)
	}
	if _, err := parseCloudflareTrace([]byte("loc=US\n")); err == nil {
		t.Fatal("missing ip must fail")
	}
	if _, err := parseCloudflareTrace([]byte("ip=not-an-ip\nloc=US\n")); err == nil {
		t.Fatal("invalid ip must fail")
	}
}

func TestProbeToTickBindsRegionCityAnchor(t *testing.T) {
	g := newGeoTargets(t)
	res, _ := g.probe(t, store.AnchorModeCity)
	if !res.OK {
		t.Fatalf("probe failed: %+v", res)
	}
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeCity}
	obs := Observation{OK: true, EgressIP: res.EgressIP, Country: res.Country, Region: res.Region, City: res.City, LatencyMS: res.LatencyMS}
	tick := EvaluateSupervisorTick(policy, nil, false, TickState{}, obs, time.Now().UTC())
	if tick.Trip || tick.BindAnchor == nil {
		t.Fatalf("tick=%+v", tick)
	}
	a := tick.BindAnchor
	if a.CountryCode != "US" || a.Region != "california" || a.City != "los angeles" || a.IP != "" {
		t.Fatalf("anchor=%+v", a)
	}
}

func TestEvaluateSupervisorTickRegionAnchorBindsWithoutCity(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeRegion}
	obs := Observation{OK: true, EgressIP: "203.0.113.10", Country: "US", Region: "Texas", City: "Austin", LatencyMS: 5}
	res := EvaluateSupervisorTick(policy, nil, false, TickState{}, obs, time.Now().UTC())
	if res.BindAnchor == nil || res.BindAnchor.Region != "texas" || res.BindAnchor.City != "" || res.BindAnchor.IP != "" {
		t.Fatalf("res=%+v", res)
	}
}

func TestEvaluateSupervisorTickRegionMismatchThenMatchResets(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeRegion}
	anchor := &store.ExitAnchor{CountryCode: "US", Region: "california"}
	now := time.Now().UTC()
	other := Observation{OK: true, EgressIP: "203.0.113.10", Country: "US", Region: "Texas", LatencyMS: 5}
	same := Observation{OK: true, EgressIP: "203.0.113.10", Country: "US", Region: "California", LatencyMS: 5}

	r1 := EvaluateSupervisorTick(policy, anchor, false, TickState{}, other, now)
	if r1.Trip || r1.State.RegionMismatchStreak != 1 {
		t.Fatalf("r1=%+v", r1)
	}
	r2 := EvaluateSupervisorTick(policy, anchor, false, r1.State, same, now)
	if r2.Trip || r2.State.RegionMismatchStreak != 0 {
		t.Fatalf("match must reset streak: %+v", r2)
	}
	r3 := EvaluateSupervisorTick(policy, anchor, false, r2.State, other, now)
	if r3.Trip || r3.State.RegionMismatchStreak != 1 {
		t.Fatalf("mismatch after reset must not trip: %+v", r3)
	}
}

func TestEvaluateSupervisorTickCityNeedsTwoMismatches(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeCity}
	anchor := &store.ExitAnchor{CountryCode: "US", Region: "california", City: "los angeles"}
	now := time.Now().UTC()
	obs := Observation{OK: true, EgressIP: "203.0.113.10", Country: "US", Region: "California", City: "San Jose", LatencyMS: 5}

	r1 := EvaluateSupervisorTick(policy, anchor, false, TickState{}, obs, now)
	if r1.Trip || r1.State.CityMismatchStreak != 1 {
		t.Fatalf("single city mismatch must not trip: %+v", r1)
	}
	r2 := EvaluateSupervisorTick(policy, anchor, false, r1.State, obs, now)
	if !r2.Trip || r2.Violation != "city_drift" {
		t.Fatalf("second consecutive city mismatch must trip: %+v", r2)
	}
}

func TestEvaluateSupervisorTickGeoNormalization(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeCity}
	anchor := &store.ExitAnchor{CountryCode: "us", Region: "California", City: "Los Angeles"}
	obs := Observation{OK: true, EgressIP: "203.0.113.10", Country: " US ", Region: "  CALIFORNIA ", City: "los angeles\t", LatencyMS: 5}
	st := TickState{}
	for i := 0; i < 3; i++ {
		res := EvaluateSupervisorTick(policy, anchor, false, st, obs, time.Now().UTC())
		if res.Trip || res.State.RegionMismatchStreak != 0 || res.State.CityMismatchStreak != 0 {
			t.Fatalf("case/whitespace differences must not count as mismatch: %+v", res)
		}
		st = res.State
	}
}

func TestEvaluateSupervisorTickMissingCityIsUnknownNotDrift(t *testing.T) {
	policy := store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeCity}
	anchor := &store.ExitAnchor{CountryCode: "US", Region: "california", City: "los angeles"}
	obs := Observation{OK: true, EgressIP: "203.0.113.10", Country: "US", Region: "California", City: " ", LatencyMS: 5}
	res := EvaluateSupervisorTick(policy, anchor, false, TickState{}, obs, time.Now().UTC())
	if res.Trip || res.State.ConsecutiveUnknown != 1 || res.State.CityMismatchStreak != 0 {
		t.Fatalf("missing city must be unknown, not drift: %+v", res)
	}
}
