package exitgate

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func newMockAuthProxy(t *testing.T, expectedUser, expectedPass string) (*httptest.Server, *atomic.Int32, *atomic.Bool, int) {
	t.Helper()
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(expectedUser+":"+expectedPass))
	var hits atomic.Int32
	var sawAuth atomic.Bool

	forwardClient := &http.Client{
		Transport: &http.Transport{
			Proxy:             nil,
			DisableKeepAlives: true,
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Proxy-Authorization") != wantAuth {
			w.Header().Set("Proxy-Authenticate", `Basic realm="proxyctl-test"`)
			http.Error(w, "proxy auth required", http.StatusProxyAuthRequired)
			return
		}
		sawAuth.Store(true)

		outReq, err := http.NewRequestWithContext(r.Context(), r.Method, r.URL.String(), nil)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		outReq.Header.Set("Accept", r.Header.Get("Accept"))
		outReq.Header.Set("User-Agent", r.Header.Get("User-Agent"))

		resp, err := forwardClient.Do(outReq)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		for k, vals := range resp.Header {
			for _, v := range vals {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	t.Cleanup(func() {
		forwardClient.CloseIdleConnections()
		srv.Close()
	})

	parsed, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse mock proxy URL: %v", err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatalf("parse mock proxy port: %v", err)
	}
	return srv, &hits, &sawAuth, port
}

func TestValidateProxyURL(t *testing.T) {
	valid := []string{
		"http://user1:secretpass@127.0.0.1:17890",
		"socks5://user1:secretpass@127.0.0.1:17891",
		"socks5h://user1:secretpass@127.0.0.1:17892",
		"HTTP://user1:secretpass@127.0.0.1:1024",
	}
	for _, raw := range valid {
		u, err := ValidateProxyURL(raw)
		if err != nil {
			t.Errorf("ValidateProxyURL(%q) unexpected error: %v", raw, err)
		}
		if u == nil {
			t.Errorf("ValidateProxyURL(%q) returned nil URL", raw)
		}
	}

	const testSecret = "super-secret-password-999"
	invalid := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "malformed", raw: "://user:" + testSecret + "@127.0.0.1:17890"},
		{name: "https scheme", raw: "https://user:" + testSecret + "@127.0.0.1:17890"},
		{name: "ftp scheme", raw: "ftp://user:" + testSecret + "@127.0.0.1:17890"},
		{name: "localhost hostname", raw: "http://user:" + testSecret + "@localhost:17890"},
		{name: "ipv6 loopback", raw: "http://user:" + testSecret + "@[::1]:17890"},
		{name: "wildcard 0.0.0.0", raw: "http://user:" + testSecret + "@0.0.0.0:17890"},
		{name: "lan ip", raw: "http://user:" + testSecret + "@192.168.1.5:17890"},
		{name: "remote domain", raw: "http://user:" + testSecret + "@proxy.example.com:17890"},
		{name: "missing port", raw: "http://user:" + testSecret + "@127.0.0.1"},
		{name: "port zero", raw: "http://user:" + testSecret + "@127.0.0.1:0"},
		{name: "port too high", raw: "http://user:" + testSecret + "@127.0.0.1:65536"},
		{name: "non-numeric port", raw: "http://user:" + testSecret + "@127.0.0.1:abc"},
		{name: "missing auth", raw: "http://127.0.0.1:17890"},
		{name: "missing password", raw: "http://user@127.0.0.1:17890"},
		{name: "empty password", raw: "http://user:@127.0.0.1:17890"},
		{name: "empty username", raw: "http://:" + testSecret + "@127.0.0.1:17890"},
	}

	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			u, err := ValidateProxyURL(tc.raw)
			if err == nil {
				t.Fatalf("ValidateProxyURL(%q) succeeded (%v), expected error", tc.raw, u)
			}
			if strings.Contains(err.Error(), testSecret) {
				t.Fatalf("ValidateProxyURL error leaked secret password: %q", err.Error())
			}
		})
	}
}

func TestProbeProxyViaMockProxy(t *testing.T) {
	var targetHits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ip":"203.0.113.42","country":"us"}`))
	}))
	defer target.Close()

	_, proxyHits, sawAuth, proxyPort := newMockAuthProxy(t, "profuser", "profsecret123")
	proxyURL := fmt.Sprintf("http://profuser:profsecret123@127.0.0.1:%d", proxyPort)

	res := ProbeProxy(context.Background(), proxyURL, ProbeOptions{
		Endpoints:        []ProbeEndpoint{{URL: target.URL, Kind: "country_is"}},
		Timeout:          5 * time.Second,
		AllowHTTPForTest: true,
	})
	if !res.OK {
		t.Fatalf("ProbeProxy failed: %+v", res)
	}
	if res.EgressIP != "203.0.113.42" {
		t.Fatalf("EgressIP = %q, want 203.0.113.42", res.EgressIP)
	}
	if res.Country != "US" {
		t.Fatalf("Country = %q, want US", res.Country)
	}
	if res.LatencyMS < 1 {
		t.Fatalf("LatencyMS = %d, want >= 1", res.LatencyMS)
	}
	if res.Endpoint != target.URL {
		t.Fatalf("Endpoint = %q, want %q", res.Endpoint, target.URL)
	}
	if res.CheckedAt.IsZero() {
		t.Fatal("CheckedAt must be set")
	}
	if proxyHits.Load() != 1 || !sawAuth.Load() {
		t.Fatalf("expected mock proxy to receive 1 authenticated request, hits=%d sawAuth=%v", proxyHits.Load(), sawAuth.Load())
	}
	if targetHits.Load() != 1 {
		t.Fatalf("targetHits = %d, want 1", targetHits.Load())
	}
}

func TestProbeProxyIgnoresEnvironmentProxy(t *testing.T) {
	// Even if NO_PROXY=* or HTTP_PROXY points to a dead port, ProbeProxy MUST use
	// only the explicit loopback proxy URL.
	t.Setenv("NO_PROXY", "127.0.0.1,localhost,*")
	t.Setenv("no_proxy", "*")
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("http_proxy", "http://127.0.0.1:1")

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ip":"198.51.100.11","country":"JP"}`))
	}))
	defer target.Close()

	_, proxyHits, sawAuth, proxyPort := newMockAuthProxy(t, "envuser", "envsecret123")
	proxyURL := fmt.Sprintf("http://envuser:envsecret123@127.0.0.1:%d", proxyPort)

	res := ProbeProxy(context.Background(), proxyURL, ProbeOptions{
		Endpoints:        []ProbeEndpoint{{URL: target.URL, Kind: "country_is"}},
		Timeout:          5 * time.Second,
		AllowHTTPForTest: true,
	})
	if !res.OK {
		t.Fatalf("ProbeProxy failed with NO_PROXY=* set: %+v", res)
	}
	if proxyHits.Load() != 1 || !sawAuth.Load() {
		t.Fatalf("ProbeProxy bypassed configured proxy! hits=%d sawAuth=%v", proxyHits.Load(), sawAuth.Load())
	}
}

func TestProbeProxyRejectsBadAuthAndNeverLeaksPassword(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ip":"203.0.113.42","country":"US"}`))
	}))
	defer target.Close()

	_, proxyHits, sawAuth, proxyPort := newMockAuthProxy(t, "profuser", "correct-secret-123")
	const wrongSecret = "wrong-secret-456"
	proxyURL := fmt.Sprintf("http://profuser:%s@127.0.0.1:%d", wrongSecret, proxyPort)

	res := ProbeProxy(context.Background(), proxyURL, ProbeOptions{
		Endpoints:        []ProbeEndpoint{{URL: target.URL, Kind: "country_is"}},
		Timeout:          5 * time.Second,
		AllowHTTPForTest: true,
	})
	if res.OK {
		t.Fatalf("expected failure with wrong proxy auth, got %+v", res)
	}
	if proxyHits.Load() != 1 || sawAuth.Load() {
		t.Fatalf("expected proxy to reject bad auth: hits=%d sawAuth=%v", proxyHits.Load(), sawAuth.Load())
	}
	if strings.Contains(res.Error, wrongSecret) {
		t.Fatalf("ProbeResult.Error leaked password: %q", res.Error)
	}
}

func TestProbeProxyRequiresHTTPSByDefault(t *testing.T) {
	var targetHits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		_, _ = w.Write([]byte(`{"ip":"203.0.113.42","country":"US"}`))
	}))
	defer target.Close()

	_, proxyHits, _, proxyPort := newMockAuthProxy(t, "u1", "p1secret")
	proxyURL := fmt.Sprintf("http://u1:p1secret@127.0.0.1:%d", proxyPort)

	res := ProbeProxy(context.Background(), proxyURL, ProbeOptions{
		Endpoints:        []ProbeEndpoint{{URL: target.URL, Kind: "generic"}},
		Timeout:          3 * time.Second,
		AllowHTTPForTest: false,
	})
	if res.OK {
		t.Fatalf("expected HTTP endpoint rejection when AllowHTTPForTest is false, got %+v", res)
	}
	if proxyHits.Load() != 0 || targetHits.Load() != 0 {
		t.Fatalf("HTTP endpoint should be rejected before dialing: proxyHits=%d targetHits=%d", proxyHits.Load(), targetHits.Load())
	}
}

func TestProbeProxyUnreachableNeverFallsBackToDirect(t *testing.T) {
	var targetHits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		_, _ = w.Write([]byte(`{"ip":"203.0.113.99","country":"US"}`))
	}))
	defer target.Close()

	// Reserve and immediately close a loopback port so dialing fails fast.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	closedPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	proxyURL := fmt.Sprintf("http://u1:p1secret@127.0.0.1:%d", closedPort)
	res := ProbeProxy(context.Background(), proxyURL, ProbeOptions{
		Endpoints:        []ProbeEndpoint{{URL: target.URL, Kind: "generic"}},
		Timeout:          3 * time.Second,
		AllowHTTPForTest: true,
	})
	if res.OK {
		t.Fatalf("expected unreachable proxy to fail closed, got %+v", res)
	}
	if targetHits.Load() != 0 {
		t.Fatalf("SECURITY FAILURE: direct connection reached target server when proxy was unreachable! targetHits=%d", targetHits.Load())
	}
}

func TestProbeProxySourceFailureNeverFallsBack(t *testing.T) {
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream down", http.StatusServiceUnavailable)
	}))
	defer failSrv.Close()

	var okHits atomic.Int32
	ifconfigSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		okHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ip":"198.51.100.7","country":"United States","country_iso":"us","asn":64500}`))
	}))
	defer ifconfigSrv.Close()

	_, _, _, proxyPort := newMockAuthProxy(t, "fbuser", "fbsecret123")
	proxyURL := fmt.Sprintf("http://fbuser:fbsecret123@127.0.0.1:%d", proxyPort)

	res := ProbeProxy(context.Background(), proxyURL, ProbeOptions{
		Endpoints: []ProbeEndpoint{
			{URL: failSrv.URL, Kind: "country_is"},
			{URL: ifconfigSrv.URL, Kind: "ifconfig_co"},
		},
		Timeout:          5 * time.Second,
		AllowHTTPForTest: true,
	})
	if res.OK {
		t.Fatalf("a failed source must make the probe unknown, got %+v", res)
	}
	if okHits.Load() != 0 {
		t.Fatalf("later source must not be used as a fallback, hits=%d", okHits.Load())
	}
}

func TestProbeProxyRejectsOversizedBody(t *testing.T) {
	bigSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ip":"203.0.113.1","country":"US","pad":"`))
		_, _ = w.Write([]byte(strings.Repeat("a", maxProbeBodyBytes+1024)))
		_, _ = w.Write([]byte(`"}`))
	}))
	defer bigSrv.Close()

	_, _, _, proxyPort := newMockAuthProxy(t, "biguser", "bigsecret123")
	proxyURL := fmt.Sprintf("http://biguser:bigsecret123@127.0.0.1:%d", proxyPort)

	res := ProbeProxy(context.Background(), proxyURL, ProbeOptions{
		Endpoints:        []ProbeEndpoint{{URL: bigSrv.URL, Kind: "generic"}},
		Timeout:          5 * time.Second,
		AllowHTTPForTest: true,
	})
	if res.OK {
		t.Fatalf("expected oversized response to fail closed, got %+v", res)
	}
	if !strings.Contains(res.Error, "64 KiB") {
		t.Fatalf("expected 64 KiB limit error, got %q", res.Error)
	}
}

func TestParseProbeBodyCountryFields(t *testing.T) {
	cases := []struct {
		name        string
		kind        string
		body        string
		wantIP      string
		wantCountry string
		wantErr     bool
	}{
		{
			name:        "country_is",
			kind:        "country_is",
			body:        `{"ip":"203.0.113.1","country":"de"}`,
			wantIP:      "203.0.113.1",
			wantCountry: "DE",
		},
		{
			name:        "ifconfig_co full name plus iso",
			kind:        "ifconfig_co",
			body:        `{"ip":"203.0.113.2","country":"Japan","country_iso":"jp"}`,
			wantIP:      "203.0.113.2",
			wantCountry: "JP",
		},
		{
			name:        "countryCode camelCase",
			kind:        "generic",
			body:        `{"ip":"203.0.113.3","countryCode":"sg"}`,
			wantIP:      "203.0.113.3",
			wantCountry: "SG",
		},
		{
			name:        "country_code snake_case",
			kind:        "generic",
			body:        `{"ip":"203.0.113.4","country_code":"gb"}`,
			wantIP:      "203.0.113.4",
			wantCountry: "GB",
		},
		{
			name:        "non-iso country ignored",
			kind:        "generic",
			body:        `{"ip":"203.0.113.5","country":"United States"}`,
			wantIP:      "203.0.113.5",
			wantCountry: "",
		},
		{
			name:    "missing ip fails",
			kind:    "generic",
			body:    `{"country":"US"}`,
			wantErr: true,
		},
		{
			name:    "invalid json fails",
			kind:    "generic",
			body:    `<html>error</html>`,
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ip, country, err := parseProbeBody([]byte(tc.body), tc.kind)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got ip=%q country=%q", ip, country)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ip != tc.wantIP || country != tc.wantCountry {
				t.Fatalf("got (%q, %q), want (%q, %q)", ip, country, tc.wantIP, tc.wantCountry)
			}
		})
	}
}

func TestEvaluateFailClosed(t *testing.T) {
	okProbe := ProbeResult{
		OK:        true,
		EgressIP:  "203.0.113.10",
		Country:   "US",
		LatencyMS: 120,
		CheckedAt: time.Now().UTC(),
	}

	cases := []struct {
		name         string
		policy       store.ExitPolicy
		probe        ProbeResult
		wantAllowed  bool
		wantEnforced bool
	}{
		{
			name:         "policy disabled allows failed probe",
			policy:       store.ExitPolicy{Enabled: false, AllowedCountries: []string{"JP"}, BoundIPv4: "1.1.1.1", MaxLatencyMS: 10},
			probe:        ProbeResult{OK: false, Error: "proxy down"},
			wantAllowed:  true,
			wantEnforced: false,
		},
		{
			name:         "enabled denies failed probe",
			policy:       store.ExitPolicy{Enabled: true},
			probe:        ProbeResult{OK: false, Error: "dial refused"},
			wantAllowed:  false,
			wantEnforced: true,
		},
		{
			name:         "enabled denies empty egress IP",
			policy:       store.ExitPolicy{Enabled: true},
			probe:        ProbeResult{OK: true, EgressIP: "", Country: "US", LatencyMS: 50},
			wantAllowed:  false,
			wantEnforced: true,
		},
		{
			name:         "enabled denies invalid egress IP",
			policy:       store.ExitPolicy{Enabled: true},
			probe:        ProbeResult{OK: true, EgressIP: "not-an-ip", Country: "US", LatencyMS: 50},
			wantAllowed:  false,
			wantEnforced: true,
		},
		{
			name:         "enabled denies bound IPv4 mismatch",
			policy:       store.ExitPolicy{Enabled: true, BoundIPv4: "203.0.113.99"},
			probe:        okProbe,
			wantAllowed:  false,
			wantEnforced: true,
		},
		{
			name:         "enabled denies IPv6 when bound IPv4 set",
			policy:       store.ExitPolicy{Enabled: true, BoundIPv4: "203.0.113.10"},
			probe:        ProbeResult{OK: true, EgressIP: "2001:db8::1", Country: "US", LatencyMS: 50},
			wantAllowed:  false,
			wantEnforced: true,
		},
		{
			name:         "enabled denies missing country when allowed_countries set",
			policy:       store.ExitPolicy{Enabled: true, AllowedCountries: []string{"US", "JP"}},
			probe:        ProbeResult{OK: true, EgressIP: "203.0.113.10", Country: "", LatencyMS: 50},
			wantAllowed:  false,
			wantEnforced: true,
		},
		{
			name:         "enabled denies unlisted country",
			policy:       store.ExitPolicy{Enabled: true, AllowedCountries: []string{"JP", "SG"}},
			probe:        okProbe,
			wantAllowed:  false,
			wantEnforced: true,
		},
		{
			name:         "enabled denies latency overshoot",
			policy:       store.ExitPolicy{Enabled: true, MaxLatencyMS: 100},
			probe:        okProbe, // 120ms > 100ms
			wantAllowed:  false,
			wantEnforced: true,
		},
		{
			name:         "enabled allows latency exact boundary",
			policy:       store.ExitPolicy{Enabled: true, MaxLatencyMS: 120},
			probe:        okProbe, // 120ms == 120ms
			wantAllowed:  true,
			wantEnforced: true,
		},
		{
			name: "enabled passes when all constraints match",
			policy: store.ExitPolicy{
				Enabled:          true,
				AllowedCountries: []string{"JP", "US"},
				BoundIPv4:        "203.0.113.10",
				MaxLatencyMS:     500,
			},
			probe:        okProbe,
			wantAllowed:  true,
			wantEnforced: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Evaluate(tc.policy, tc.probe)
			if got.Allowed != tc.wantAllowed || got.Enforced != tc.wantEnforced {
				t.Fatalf("Evaluate() = {Allowed:%v Enforced:%v Reason:%q}, want {Allowed:%v Enforced:%v}",
					got.Allowed, got.Enforced, got.Reason, tc.wantAllowed, tc.wantEnforced)
			}
			if !got.Allowed && strings.TrimSpace(got.Reason) == "" {
				t.Fatal("denied GateResult must include a non-empty Reason")
			}
			if got.CheckedAt.IsZero() {
				t.Fatal("GateResult.CheckedAt must be set")
			}
		})
	}
}

func TestCheckProfileEndToEnd(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ip":"203.0.113.77","country":"US"}`))
	}))
	defer target.Close()

	_, _, _, proxyPort := newMockAuthProxy(t, "u_profile", "p_secret_777")
	opts := ProbeOptions{
		Endpoints:        []ProbeEndpoint{{URL: target.URL, Kind: "country_is"}},
		AllowHTTPForTest: true,
	}

	baseProfile := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Name: "us-account",
		Port: proxyPort,
		Auth: store.Auth{
			Username: "u_profile",
			Password: "p_secret_777",
		},
		ExitPolicy: store.ExitPolicy{
			Enabled:          true,
			AllowedCountries: []string{"US"},
			BoundIPv4:        "203.0.113.77",
			MaxLatencyMS:     5000,
			TimeoutSec:       5,
		},
	}

	t.Run("pass on match", func(t *testing.T) {
		res := CheckProfile(context.Background(), baseProfile, opts)
		if !res.Allowed || !res.Enforced || !res.Probe.OK {
			t.Fatalf("expected allowed enforced result, got %+v", res)
		}
		if res.Probe.EgressIP != "203.0.113.77" || res.Probe.Country != "US" {
			t.Fatalf("unexpected probe: %+v", res.Probe)
		}
	})

	t.Run("deny on country mismatch", func(t *testing.T) {
		p := baseProfile
		p.ExitPolicy.AllowedCountries = []string{"JP"}
		res := CheckProfile(context.Background(), p, opts)
		if res.Allowed || !res.Enforced {
			t.Fatalf("expected fail-closed denial on country mismatch, got %+v", res)
		}
		if res.Reason == "" {
			t.Fatal("expected non-empty denial reason")
		}
	})

	t.Run("deny on missing profile auth", func(t *testing.T) {
		p := baseProfile
		p.Auth = store.Auth{}
		res := CheckProfile(context.Background(), p, opts)
		if res.Allowed || !res.Enforced || res.Probe.OK {
			t.Fatalf("expected fail-closed denial on empty profile auth, got %+v", res)
		}
	})

	t.Run("allow when policy disabled", func(t *testing.T) {
		p := baseProfile
		p.ExitPolicy.Enabled = false
		p.ExitPolicy.AllowedCountries = []string{"JP"}
		res := CheckProfile(context.Background(), p, opts)
		if !res.Allowed || res.Enforced {
			t.Fatalf("expected allowed with Enforced=false when policy disabled, got %+v", res)
		}
	})
}

func TestCheckAccountNetworkPathFailClosed(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ip":"203.0.113.77","country":"US"}`))
	}))
	defer target.Close()

	_, hits, _, proxyPort := newMockAuthProxy(t, "u_acct", "p_secret_acct")
	opts := ProbeOptions{
		Endpoints:        []ProbeEndpoint{{URL: target.URL, Kind: "country_is"}},
		AllowHTTPForTest: true,
	}
	p := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Name: "acct-env",
		Port: proxyPort,
		Auth: store.Auth{Username: "u_acct", Password: "p_secret_acct"},
		ExitPolicy: store.ExitPolicy{
			Enabled:    false,
			TimeoutSec: 5,
		},
	}

	res := CheckAccountNetworkPath(context.Background(), p, opts)
	if !res.Allowed || !res.Enforced || !res.Probe.OK {
		t.Fatalf("expected enforced network-path pass, got %+v", res)
	}
	if hits.Load() == 0 {
		t.Fatal("account precheck must probe through the profile proxy even when exit policy is disabled")
	}

	p.Auth = store.Auth{}
	denied := CheckAccountNetworkPath(context.Background(), p, opts)
	if denied.Allowed || !denied.Enforced || denied.Probe.OK {
		t.Fatalf("expected fail-closed denial when profile auth is missing, got %+v", denied)
	}
}
