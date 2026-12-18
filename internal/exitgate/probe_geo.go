package exitgate

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/buildinfo"
	"github.com/Yang1999222/proxyctl/internal/store"
)

// Probe endpoint kinds understood by the response parsers.
const (
	KindCloudflareTrace = "cloudflare_trace"
	KindCountryIs       = "country_is"
	KindIPInfo          = "ipinfo"
)

// ProbeUserAgent is the fixed neutral UA for every exit probe request (P8-DESIGN §1.5).
func ProbeUserAgent() string {
	v := strings.TrimSpace(buildinfo.AppVersion)
	if v == "" {
		v = "0.0.0-dev"
	}
	return "proxyctl-exit-probe/" + v
}

type probeFields struct {
	IP      string
	Country string
	Region  string
	City    string
}

// anchorNeedsGeo reports whether mode needs region/city, the only case where ipinfo is queried.
func anchorNeedsGeo(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case store.AnchorModeRegion, store.AnchorModeCity:
		return true
	default:
		return false
	}
}

// splitProbeEndpoints separates identity endpoints (all queried, must agree) from the
// first ipinfo endpoint (region/city source).
func splitProbeEndpoints(endpoints []ProbeEndpoint) ([]ProbeEndpoint, *ProbeEndpoint) {
	var identity []ProbeEndpoint
	var geo *ProbeEndpoint
	for i := range endpoints {
		if strings.EqualFold(strings.TrimSpace(endpoints[i].Kind), KindIPInfo) {
			if geo == nil {
				ep := endpoints[i]
				geo = &ep
			}
			continue
		}
		identity = append(identity, endpoints[i])
	}
	return identity, geo
}

// egressConsensus cross-checks probe sources against the primary (§1.2). Sources must
// agree on country; addresses of the same family must be identical, while an address of
// the other family (dual-stack exit) is accepted only when both report the same valid
// country. Any disagreement is unknown, not drift. Errors never include the IPs.
type egressConsensus struct {
	country string
	primary netip.Addr
	v4, v6  netip.Addr
}

func newEgressConsensus(primary ProbeResult) (*egressConsensus, error) {
	a, err := netip.ParseAddr(strings.TrimSpace(primary.EgressIP))
	if err != nil {
		return nil, errors.New("primary probe returned invalid egress IP")
	}
	c := &egressConsensus{country: normalizeCC(primary.Country), primary: a.Unmap()}
	c.set(c.primary)
	return c, nil
}

func (c *egressConsensus) set(a netip.Addr) {
	if a.Is4() {
		c.v4 = a
	} else {
		c.v6 = a
	}
}

func (c *egressConsensus) add(other ProbeResult) error {
	b, err := netip.ParseAddr(strings.TrimSpace(other.EgressIP))
	if err != nil {
		return errors.New("probe sources disagree on egress IP")
	}
	b = b.Unmap()
	if cb := normalizeCC(other.Country); cb != c.country {
		return fmt.Errorf("probe sources disagree on country (%s vs %s)", ccOrUnknown(c.country), ccOrUnknown(cb))
	}
	known := c.v6
	if b.Is4() {
		known = c.v4
	}
	if known.IsValid() {
		if known != b {
			return errors.New("probe sources disagree on egress IP")
		}
		return nil
	}
	if c.country == "" {
		return errors.New("probe sources disagree on egress IP family and report no country to compare")
	}
	c.set(b)
	return nil
}

// secondaryIPs returns the other-family address confirmed by a cross-check source, if any.
func (c *egressConsensus) secondaryIPs() []string {
	other := c.v6
	if c.primary.Is6() {
		other = c.v4
	}
	if !other.IsValid() {
		return nil
	}
	return []string{other.String()}
}

// ReasonNoIPv4ForBound denies (unknown) when bound_ipv4 is set but no source reported IPv4.
const ReasonNoIPv4ForBound = "exit probe unknown: bound_ipv4 is set but no probe source reported an IPv4 egress"

// reportedEgressAddrs returns the primary egress address followed by any secondary ones.
// ok is false when any reported address is unparsable.
func reportedEgressAddrs(probe ProbeResult) ([]netip.Addr, bool) {
	raw := append([]string{probe.EgressIP}, probe.SecondaryIPs...)
	out := make([]netip.Addr, 0, len(raw))
	for _, s := range raw {
		a, err := netip.ParseAddr(strings.TrimSpace(s))
		if err != nil {
			return nil, false
		}
		out = append(out, a.Unmap())
	}
	return out, true
}

func firstIPv4(addrs []netip.Addr) (netip.Addr, bool) {
	for _, a := range addrs {
		if a.Is4() {
			return a, true
		}
	}
	return netip.Addr{}, false
}

func ccOrUnknown(cc string) string {
	if cc == "" {
		return "unknown"
	}
	return cc
}

// requireGeoFields enforces §4: a required region/city that is missing makes the probe unknown.
func requireGeoFields(mode string, res ProbeResult) error {
	m := strings.ToLower(strings.TrimSpace(mode))
	if (m == store.AnchorModeRegion || m == store.AnchorModeCity) && res.Region == "" {
		return errors.New("geo probe returned no region")
	}
	if m == store.AnchorModeCity && res.City == "" {
		return errors.New("geo probe returned no city")
	}
	return nil
}

func parseProbeResponse(body []byte, kind string) (probeFields, error) {
	k := strings.ToLower(strings.TrimSpace(kind))
	if k == KindCloudflareTrace {
		return parseCloudflareTrace(body)
	}
	ip, country, err := parseProbeBody(body, k)
	if err != nil {
		return probeFields{}, err
	}
	f := probeFields{IP: ip, Country: country}
	if k == KindIPInfo {
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			return probeFields{}, fmt.Errorf("decode probe JSON: %w", err)
		}
		f.Region = stringField(payload, "region")
		f.City = stringField(payload, "city")
	}
	return f, nil
}

// parseCloudflareTrace reads the key=value text of /cdn-cgi/trace (ip=, loc=).
func parseCloudflareTrace(body []byte) (probeFields, error) {
	var rawIP, loc string
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 0, 4096), maxProbeBodyBytes)
	for sc.Scan() {
		key, val, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "ip":
			rawIP = strings.TrimSpace(val)
		case "loc":
			loc = strings.TrimSpace(val)
		}
	}
	if err := sc.Err(); err != nil {
		return probeFields{}, fmt.Errorf("read trace response: %w", err)
	}
	addr, err := netip.ParseAddr(rawIP)
	if err != nil {
		return probeFields{}, errors.New("trace response missing valid ip")
	}
	return probeFields{IP: addr.Unmap().String(), Country: normalizeCC(loc)}, nil
}
