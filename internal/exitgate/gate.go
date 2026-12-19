// Package exitgate implements a fail-closed exit verification gate for isolated
// browser profiles. Every probe request is strictly routed through the profile's
// loopback authenticated proxy without ever falling back to direct connections
// or environment proxy variables.
package exitgate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

const maxProbeBodyBytes = 64 << 10 // 64 KiB

// Gate reason codes (prefix of GateResult.Reason) for supported-area enforcement.
const (
	ReasonUnsupportedRegion    = "unsupported_region"
	ReasonSupportedAreaUnknown = "probe_unknown"
)

// ProbeEndpoint defines an egress IP/country probe endpoint.
type ProbeEndpoint struct {
	URL  string
	Kind string // "country_is" | "ipinfo" | "ifconfig_co" | "generic"
}

// DefaultProbeEndpoints are the built-in HTTPS egress probe endpoints (P8-DESIGN §1.1).
// Every non-ipinfo endpoint is queried and all must agree on egress IP and country;
// the first one is the primary. The ipinfo endpoint is queried only for region/city anchors
// and for supported-area profiles whose exit country has excluded regions (UA).
var DefaultProbeEndpoints = []ProbeEndpoint{
	{URL: "https://www.cloudflare.com/cdn-cgi/trace", Kind: KindCloudflareTrace},
	{URL: "https://api.country.is/", Kind: KindCountryIs},
	{URL: "https://ipinfo.io/json", Kind: KindIPInfo},
}

// ProbeResult captures the outcome of probing egress identity through a proxy.
type ProbeResult struct {
	OK        bool      `json:"ok"`
	EgressIP  string    `json:"egress_ip,omitempty"`
	Country   string    `json:"country,omitempty"`
	Region    string    `json:"region,omitempty"`
	City      string    `json:"city,omitempty"`
	LatencyMS int       `json:"latency_ms,omitempty"`
	Endpoint  string    `json:"endpoint,omitempty"`
	Error     string    `json:"error,omitempty"`
	CheckedAt time.Time `json:"checked_at"`

	// SecondaryIPs holds the other-family egress address of a dual-stack exit (§1.2).
	SecondaryIPs []string `json:"-"`
}

// GateResult is the fail-closed evaluation verdict for a profile launch or preflight.
type GateResult struct {
	Allowed  bool   `json:"allowed"`
	Reason   string `json:"reason,omitempty"`
	Enforced bool   `json:"enforced"`
	// Unknown marks a denial caused by an unconfirmable exit (probe failure or a
	// missing field the policy requires); the Supervisor counts it as unknown, not drift.
	Unknown   bool        `json:"unknown,omitempty"`
	Probe     ProbeResult `json:"probe"`
	CheckedAt time.Time   `json:"checked_at"`
}

// ProbeOptions configures probe endpoints, timeout, and test-only HTTP allowance.
type ProbeOptions struct {
	Endpoints        []ProbeEndpoint
	Timeout          time.Duration
	AllowHTTPForTest bool
	// AnchorMode selects the endpoint set; region/city always query ipinfo.
	AnchorMode string
	// RequireSupportedArea also queries ipinfo when the exit country has excluded
	// regions (UA), whatever the anchor mode.
	RequireSupportedArea bool
}

// ValidateProxyURL verifies that raw is an authenticated loopback proxy URL using
// one of the allowed schemes (http, socks5, socks5h), host 127.0.0.1, a valid port,
// and non-empty username and password.
func ValidateProxyURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("proxy URL is empty")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, errors.New("invalid proxy URL")
	}

	switch strings.ToLower(u.Scheme) {
	case "http", "socks5", "socks5h":
	default:
		return nil, fmt.Errorf("unsupported proxy scheme %q", u.Scheme)
	}

	if u.Hostname() != "127.0.0.1" {
		return nil, fmt.Errorf("proxy host must be 127.0.0.1, got %q", u.Hostname())
	}

	portStr := u.Port()
	if portStr == "" {
		return nil, errors.New("proxy URL must specify a port")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 || strconv.Itoa(port) != portStr {
		return nil, fmt.Errorf("invalid proxy port %q", portStr)
	}

	if u.User == nil {
		return nil, errors.New("proxy URL must include username and password")
	}
	user := u.User.Username()
	pass, hasPass := u.User.Password()
	if user == "" || !hasPass || pass == "" {
		return nil, errors.New("proxy URL must include non-empty username and password")
	}

	return u, nil
}

// ProbeProxy queries configured egress probe endpoints strictly through proxyURL.
// It never uses ProxyFromEnvironment and never falls back to direct connections.
func ProbeProxy(ctx context.Context, proxyURL string, opts ProbeOptions) ProbeResult {
	u, err := ValidateProxyURL(proxyURL)
	if err != nil {
		return ProbeResult{
			OK:        false,
			Error:     err.Error(),
			CheckedAt: time.Now().UTC(),
		}
	}

	if ctx == nil {
		ctx = context.Background()
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = time.Duration(store.DefaultProbeTimeoutS) * time.Second
	}
	overallCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	endpoints := opts.Endpoints
	if len(endpoints) == 0 {
		endpoints = DefaultProbeEndpoints
	}

	// Go's net/http SOCKS5 dialer passes target hostnames to the proxy (remote DNS),
	// matching socks5h semantics; normalize socks5h to socks5 for http.Transport compatibility.
	proxyForTransport := u
	if strings.EqualFold(u.Scheme, "socks5h") {
		cloned := *u
		cloned.Scheme = "socks5"
		proxyForTransport = &cloned
	}

	tr := &http.Transport{
		Proxy:             http.ProxyURL(proxyForTransport),
		DisableKeepAlives: true,
	}
	defer tr.CloseIdleConnections()

	client := &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			if !isAllowedEndpointScheme(req.URL.Scheme, opts.AllowHTTPForTest) {
				return fmt.Errorf("redirect to disallowed scheme %q", req.URL.Scheme)
			}
			return nil
		},
	}

	identity, geo := splitProbeEndpoints(endpoints)
	needGeo := anchorNeedsGeo(opts.AnchorMode)
	if len(identity) == 0 {
		return failedProbe("no egress identity probe endpoint configured")
	}
	if needGeo && geo == nil {
		return failedProbe(fmt.Sprintf("anchor mode %q requires an ipinfo probe endpoint", opts.AnchorMode))
	}

	// Multi-source consensus: any failure or disagreement is unknown, never a fallback.
	var primary ProbeResult
	var consensus *egressConsensus
	for i, ep := range identity {
		res, err := probeEndpoint(overallCtx, client, ep, opts.AllowHTTPForTest, u)
		if err != nil {
			return failedProbe(err.Error())
		}
		if i == 0 {
			primary = res
			if consensus, err = newEgressConsensus(res); err != nil {
				return failedProbe(err.Error())
			}
			continue
		}
		if err := consensus.add(res); err != nil {
			return failedProbe(err.Error())
		}
	}

	needSubdivision := opts.RequireSupportedArea && countryHasUnsupportedSubdivisions(primary.Country)
	if needSubdivision && geo == nil {
		return failedProbe("supported-area check requires an ipinfo probe endpoint for this country")
	}
	if needGeo || needSubdivision {
		res, err := probeEndpoint(overallCtx, client, *geo, opts.AllowHTTPForTest, u)
		if err != nil {
			return failedProbe(err.Error())
		}
		if err := consensus.add(res); err != nil {
			return failedProbe(err.Error())
		}
		if err := requireGeoFields(opts.AnchorMode, res); err != nil {
			return failedProbe(err.Error())
		}
		if needSubdivision && res.Region == "" {
			return failedProbe("geo probe returned no region")
		}
		primary.Region = res.Region
		primary.City = res.City
	}
	primary.SecondaryIPs = consensus.secondaryIPs()
	return primary
}

func probeEndpoint(ctx context.Context, client *http.Client, ep ProbeEndpoint, allowHTTP bool, proxyU *url.URL) (ProbeResult, error) {
	if ctx.Err() != nil {
		return ProbeResult{}, ctx.Err()
	}
	epURL, parseErr := url.Parse(strings.TrimSpace(ep.URL))
	if parseErr != nil || epURL.Host == "" {
		return ProbeResult{}, fmt.Errorf("invalid probe endpoint %q", ep.URL)
	}
	if !isAllowedEndpointScheme(epURL.Scheme, allowHTTP) {
		return ProbeResult{}, fmt.Errorf("probe endpoint %q requires https scheme", ep.URL)
	}
	return probeOnce(ctx, client, epURL, ep, proxyU)
}

func failedProbe(msg string) ProbeResult {
	return ProbeResult{
		OK:        false,
		Error:     msg,
		CheckedAt: time.Now().UTC(),
	}
}

// ProbeProfileExit probes egress identity using the profile's authenticated loopback HTTP proxy.
func ProbeProfileExit(ctx context.Context, p store.BrowserProfile, opts ProbeOptions) ProbeResult {
	if opts.Timeout <= 0 {
		sec := p.ExitPolicy.TimeoutSec
		if sec <= 0 {
			sec = store.DefaultProbeTimeoutS
		}
		opts.Timeout = time.Duration(sec) * time.Second
	}
	opts.AnchorMode = p.ExitPolicy.AnchorMode
	opts.RequireSupportedArea = store.RequireSupportedAreaEnabled(p.ExitPolicy)
	return ProbeProxy(ctx, p.HTTPProxyURL(), opts)
}

// Evaluate applies policy to probe in a strictly fail-closed manner when policy.Enabled is true.
func Evaluate(policy store.ExitPolicy, probe ProbeResult) GateResult {
	now := time.Now().UTC()
	if !policy.Enabled {
		return GateResult{
			Allowed:   true,
			Enforced:  false,
			Probe:     probe,
			CheckedAt: now,
		}
	}

	if !probe.OK {
		reason := "exit probe failed"
		if msg := strings.TrimSpace(probe.Error); msg != "" {
			reason = "exit probe failed: " + msg
		}
		return GateResult{
			Allowed:   false,
			Reason:    reason,
			Enforced:  true,
			Unknown:   true,
			Probe:     probe,
			CheckedAt: now,
		}
	}

	rawIP := strings.TrimSpace(probe.EgressIP)
	parsedIP := net.ParseIP(rawIP)
	if rawIP == "" || parsedIP == nil {
		return GateResult{
			Allowed:   false,
			Reason:    "exit probe returned empty or invalid egress IP",
			Enforced:  true,
			Unknown:   true,
			Probe:     probe,
			CheckedAt: now,
		}
	}

	egressAddrs, ok := reportedEgressAddrs(probe)
	if !ok {
		return GateResult{
			Allowed:   false,
			Reason:    "exit probe returned an invalid secondary egress IP",
			Enforced:  true,
			Unknown:   true,
			Probe:     probe,
			CheckedAt: now,
		}
	}
	for _, addr := range egressAddrs {
		if CNAddrVeto(addr) {
			return GateResult{
				Allowed:   false,
				Reason:    "mainland_cn: egress IP matches offline CN CIDR veto",
				Enforced:  true,
				Probe:     probe,
				CheckedAt: now,
			}
		}
	}

	if store.RequireSupportedAreaEnabled(policy) {
		cc := normalizeCC(probe.Country)
		if cc == "" {
			return GateResult{
				Allowed:   false,
				Reason:    ReasonSupportedAreaUnknown + ": exit country unknown; supported-area check requires a valid 2-letter country code",
				Enforced:  true,
				Unknown:   true,
				Probe:     probe,
				CheckedAt: now,
			}
		}
		if !IsSupportedRegion(cc) {
			return GateResult{
				Allowed:   false,
				Reason:    fmt.Sprintf("%s: egress country %s is not in the supported-area table", ReasonUnsupportedRegion, cc),
				Enforced:  true,
				Probe:     probe,
				CheckedAt: now,
			}
		}
		if countryHasUnsupportedSubdivisions(cc) {
			if strings.TrimSpace(probe.Region) == "" {
				return GateResult{
					Allowed:   false,
					Reason:    fmt.Sprintf("%s: exit region unknown; supported-area check requires the region for %s", ReasonSupportedAreaUnknown, cc),
					Enforced:  true,
					Unknown:   true,
					Probe:     probe,
					CheckedAt: now,
				}
			}
			if IsUnsupportedSubdivision(cc, probe.Region) {
				return GateResult{
					Allowed:   false,
					Reason:    ReasonUnsupportedRegion + ": egress region is excluded by the supported-area policy",
					Enforced:  true,
					Probe:     probe,
					CheckedAt: now,
				}
			}
		}
	}

	if bound := strings.TrimSpace(policy.BoundIPv4); bound != "" {
		parsedBound := net.ParseIP(bound)
		if parsedBound == nil || parsedBound.To4() == nil {
			return GateResult{
				Allowed:   false,
				Reason:    fmt.Sprintf("invalid bound_ipv4 policy %q", bound),
				Enforced:  true,
				Probe:     probe,
				CheckedAt: now,
			}
		}
		v4, found := firstIPv4(egressAddrs)
		if !found {
			return GateResult{
				Allowed:   false,
				Reason:    ReasonNoIPv4ForBound,
				Enforced:  true,
				Unknown:   true,
				Probe:     probe,
				CheckedAt: now,
			}
		}
		if v4.String() != parsedBound.To4().String() {
			return GateResult{
				Allowed:   false,
				Reason:    fmt.Sprintf("egress IP %s does not match bound IPv4 %s", v4.String(), parsedBound.To4().String()),
				Enforced:  true,
				Probe:     probe,
				CheckedAt: now,
			}
		}
	}

	if len(policy.AllowedCountries) > 0 {
		country := strings.ToUpper(strings.TrimSpace(probe.Country))
		if !isISO2Country(country) {
			return GateResult{
				Allowed:   false,
				Reason:    "exit probe did not return a valid 2-letter country code",
				Enforced:  true,
				Probe:     probe,
				CheckedAt: now,
			}
		}
		matched := false
		allowed := make([]string, 0, len(policy.AllowedCountries))
		for _, c := range policy.AllowedCountries {
			cc := strings.ToUpper(strings.TrimSpace(c))
			if cc == "" {
				continue
			}
			allowed = append(allowed, cc)
			if cc == country {
				matched = true
			}
		}
		if !matched {
			return GateResult{
				Allowed:   false,
				Reason:    fmt.Sprintf("egress country %s is not in allowed countries [%s]", country, strings.Join(allowed, ",")),
				Enforced:  true,
				Probe:     probe,
				CheckedAt: now,
			}
		}
	}

	if policy.MaxLatencyMS > 0 && probe.LatencyMS > policy.MaxLatencyMS {
		return GateResult{
			Allowed:   false,
			Reason:    fmt.Sprintf("egress latency %dms exceeds max_latency_ms %d", probe.LatencyMS, policy.MaxLatencyMS),
			Enforced:  true,
			Probe:     probe,
			CheckedAt: now,
		}
	}

	return GateResult{
		Allowed:   true,
		Enforced:  true,
		Probe:     probe,
		CheckedAt: now,
	}
}

// CheckProfile probes the profile's exit via its local proxy and evaluates the result
// against the profile's ExitPolicy.
func CheckProfile(ctx context.Context, p store.BrowserProfile, opts ProbeOptions) GateResult {
	probe := ProbeProfileExit(ctx, p, opts)
	return Evaluate(p.ExitPolicy, probe)
}

// CheckAccountNetworkPath always probes the bound profile's authenticated proxy.
// AI account launch must not skip the network/exit precheck when ExitPolicy is off.
// Probe failure, invalid egress, or CN CIDR veto deny. When the policy is enabled,
// the full Evaluate rules apply. The result describes the network path only.
func CheckAccountNetworkPath(ctx context.Context, p store.BrowserProfile, opts ProbeOptions) GateResult {
	probe := ProbeProfileExit(ctx, p, opts)
	if p.ExitPolicy.Enabled {
		return Evaluate(p.ExitPolicy, probe)
	}
	now := time.Now().UTC()
	if !probe.OK {
		reason := "exit probe failed"
		if msg := strings.TrimSpace(probe.Error); msg != "" {
			reason = "exit probe failed: " + msg
		}
		return GateResult{
			Allowed:   false,
			Reason:    reason,
			Enforced:  true,
			Unknown:   true,
			Probe:     probe,
			CheckedAt: now,
		}
	}
	rawIP := strings.TrimSpace(probe.EgressIP)
	parsedIP := net.ParseIP(rawIP)
	if rawIP == "" || parsedIP == nil {
		return GateResult{
			Allowed:   false,
			Reason:    "exit probe returned empty or invalid egress IP",
			Enforced:  true,
			Unknown:   true,
			Probe:     probe,
			CheckedAt: now,
		}
	}
	egressAddrs, ok := reportedEgressAddrs(probe)
	if !ok {
		return GateResult{
			Allowed:   false,
			Reason:    "exit probe returned an invalid secondary egress IP",
			Enforced:  true,
			Unknown:   true,
			Probe:     probe,
			CheckedAt: now,
		}
	}
	for _, addr := range egressAddrs {
		if CNAddrVeto(addr) {
			return GateResult{
				Allowed:   false,
				Reason:    "mainland_cn: egress IP matches offline CN CIDR veto",
				Enforced:  true,
				Probe:     probe,
				CheckedAt: now,
			}
		}
	}
	return GateResult{
		Allowed:   true,
		Enforced:  true,
		Probe:     probe,
		CheckedAt: now,
	}
}

func probeOnce(ctx context.Context, client *http.Client, epURL *url.URL, ep ProbeEndpoint, proxyU *url.URL) (ProbeResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, epURL.String(), nil)
	if err != nil {
		return ProbeResult{}, fmt.Errorf("build probe request: %s", sanitizeErr(err, proxyU))
	}
	req.Header.Set("Accept", "application/json, text/plain")
	req.Header.Set("User-Agent", ProbeUserAgent())

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return ProbeResult{}, fmt.Errorf("probe request failed: %s", sanitizeErr(err, proxyU))
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ProbeResult{}, fmt.Errorf("probe endpoint returned HTTP %d", resp.StatusCode)
	}

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxProbeBodyBytes+1))
	if readErr != nil {
		return ProbeResult{}, fmt.Errorf("read probe response: %s", sanitizeErr(readErr, proxyU))
	}
	if int64(len(body)) > maxProbeBodyBytes {
		return ProbeResult{}, errors.New("probe response exceeded 64 KiB limit")
	}

	fields, parseErr := parseProbeResponse(body, ep.Kind)
	if parseErr != nil {
		return ProbeResult{}, parseErr
	}

	latencyMS := int(time.Since(start).Milliseconds())
	if latencyMS < 1 {
		latencyMS = 1
	}

	return ProbeResult{
		OK:        true,
		EgressIP:  fields.IP,
		Country:   fields.Country,
		Region:    fields.Region,
		City:      fields.City,
		LatencyMS: latencyMS,
		Endpoint:  ep.URL,
		CheckedAt: time.Now().UTC(),
	}, nil
}

func parseProbeBody(body []byte, kind string) (string, string, error) {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", "", fmt.Errorf("decode probe JSON: %w", err)
	}
	if payload == nil {
		return "", "", errors.New("empty probe JSON object")
	}

	rawIP := stringField(payload, "ip")
	parsedIP := net.ParseIP(rawIP)
	if parsedIP == nil {
		return "", "", errors.New("probe JSON missing valid ip")
	}

	var countryKeys []string
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "country_is", "ipinfo":
		countryKeys = []string{"country", "country_iso", "country_code", "countryCode"}
	default:
		countryKeys = []string{"country_iso", "country_code", "countryCode", "country"}
	}

	var country string
	for _, key := range countryKeys {
		cand := strings.ToUpper(stringField(payload, key))
		if isISO2Country(cand) {
			country = cand
			break
		}
	}

	return parsedIP.String(), country, nil
}

func stringField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func isAllowedEndpointScheme(scheme string, allowHTTP bool) bool {
	switch strings.ToLower(scheme) {
	case "https":
		return true
	case "http":
		return allowHTTP
	default:
		return false
	}
}

func isISO2Country(s string) bool {
	return len(s) == 2 && s[0] >= 'A' && s[0] <= 'Z' && s[1] >= 'A' && s[1] <= 'Z'
}

func sanitizeErr(err error, u *url.URL) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if u != nil && u.User != nil {
		if ui := u.User.String(); ui != "" {
			msg = strings.ReplaceAll(msg, ui+"@", "***@")
		}
		if pass, ok := u.User.Password(); ok && len(pass) >= 6 {
			msg = strings.ReplaceAll(msg, pass, "***")
		}
	}
	return msg
}
