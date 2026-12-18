package exitgate

import (
	"net/netip"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

const (
	// MaxConsecutiveUnknown trips the circuit after this many Supervisor failures.
	MaxConsecutiveUnknown = 3
	// RegionCityMismatchTrip requires this many consecutive region/city mismatches.
	RegionCityMismatchTrip = 2
)

// Observation is one Supervisor probe result (injected; tests never hit the network).
type Observation struct {
	OK        bool
	Unknown   bool // multi-source conflict / missing required geo fields
	EgressIP  string
	Country   string
	Region    string
	City      string
	LatencyMS int
	Error     string

	// SecondaryIPs is the other-family address of a dual-stack exit (§1.2).
	SecondaryIPs []string
}

// TickState is per-profile streak counters carried across Supervisor ticks.
type TickState struct {
	ConsecutiveUnknown   int
	RegionMismatchStreak int
	CityMismatchStreak   int
}

// TickResult is the pure outcome of one Supervisor evaluation.
type TickResult struct {
	State TickState

	// AlreadyLocked means CircuitBreak was active; Supervisor must not unlock.
	AlreadyLocked bool

	Trip      bool
	Violation string
	Reason    string

	// BindAnchor is set when the first successful observation should persist an anchor.
	BindAnchor *store.ExitAnchor

	// RecordHistory asks the Supervisor to append a salted history event.
	RecordHistory bool
	HistoryIP     string
	HistoryCC     string
}

// EvaluateSupervisorTick applies P8 drift / unknown / CN rules without I/O.
func EvaluateSupervisorTick(policy store.ExitPolicy, anchor *store.ExitAnchor, circuitActive bool, st TickState, obs Observation, now time.Time) TickResult {
	_ = store.NormalizeExitPolicy(&policy)
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	out := TickResult{State: st}

	if circuitActive {
		out.AlreadyLocked = true
		// Probe success or failure must never clear an active drift break here.
		return out
	}

	if !policy.Enabled {
		out.State.ConsecutiveUnknown = 0
		out.State.RegionMismatchStreak = 0
		out.State.CityMismatchStreak = 0
		return out
	}

	if !obs.OK || obs.Unknown {
		out.State.ConsecutiveUnknown = st.ConsecutiveUnknown + 1
		if out.State.ConsecutiveUnknown >= MaxConsecutiveUnknown {
			out.Trip = true
			out.Violation = "probe_unknown"
			out.Reason = "consecutive probe unknown reached threshold"
			if msg := strings.TrimSpace(obs.Error); msg != "" {
				out.Reason = out.Reason + ": " + msg
			}
		}
		return out
	}

	rawIP := strings.TrimSpace(obs.EgressIP)
	addr, err := netip.ParseAddr(rawIP)
	if err != nil || !addr.IsValid() {
		out.State.ConsecutiveUnknown = st.ConsecutiveUnknown + 1
		if out.State.ConsecutiveUnknown >= MaxConsecutiveUnknown {
			out.Trip = true
			out.Violation = "probe_unknown"
			out.Reason = "invalid egress IP"
		}
		return out
	}
	addr = addr.Unmap()
	ipStr := addr.String()

	probe := ProbeResult{
		OK:           true,
		EgressIP:     ipStr,
		Country:      obs.Country,
		SecondaryIPs: obs.SecondaryIPs,
		LatencyMS:    obs.LatencyMS,
		CheckedAt:    now,
	}
	egressAddrs, ok := reportedEgressAddrs(probe)
	if !ok {
		return unknownTick(out, st, "invalid secondary egress IP")
	}
	for _, a := range egressAddrs {
		if CNAddrVeto(a) {
			out.Trip = true
			out.Violation = "mainland_cn"
			out.Reason = "egress IP matches offline CN CIDR veto"
			out.State.ConsecutiveUnknown = 0
			return out
		}
	}
	if policy.BoundIPv4 != "" {
		if _, found := firstIPv4(egressAddrs); !found {
			return unknownTick(out, st, ReasonNoIPv4ForBound)
		}
	}

	// Reuse launch gate constraints (bound IP / allowed countries / latency).
	gate := Evaluate(policy, probe)
	if !gate.Allowed && gate.Unknown {
		out.State.ConsecutiveUnknown = st.ConsecutiveUnknown + 1
		if out.State.ConsecutiveUnknown >= MaxConsecutiveUnknown {
			out.Trip = true
			out.Violation = "probe_unknown"
			out.Reason = gate.Reason
		}
		return out
	}
	if !gate.Allowed {
		out.Trip = true
		out.Violation = violationFromGateReason(gate.Reason)
		out.Reason = gate.Reason
		out.State.ConsecutiveUnknown = 0
		return out
	}
	if store.RequireSupportedAreaEnabled(policy) && IsUnsupportedSubdivision(obs.Country, obs.Region) {
		out.Trip = true
		out.Violation = ReasonUnsupportedRegion
		out.Reason = ReasonUnsupportedRegion + ": egress region is excluded by the supported-area policy"
		out.State.ConsecutiveUnknown = 0
		return out
	}

	cc := normalizeCC(obs.Country)
	region := normalizeGeo(obs.Region)
	city := normalizeGeo(obs.City)
	mode := policy.AnchorMode
	if mode == "" {
		mode = store.AnchorModeAny
	}

	// Missing geo required by mode → unknown streak (not drift).
	if (mode == store.AnchorModeCountry || mode == store.AnchorModeRegion || mode == store.AnchorModeCity || mode == store.AnchorModeStatic) &&
		cc == "" && mode != store.AnchorModeAny {
		if mode == store.AnchorModeCountry || mode == store.AnchorModeStatic {
			out.State.ConsecutiveUnknown = st.ConsecutiveUnknown + 1
			if out.State.ConsecutiveUnknown >= MaxConsecutiveUnknown {
				out.Trip = true
				out.Violation = "probe_unknown"
				out.Reason = "missing country for anchor mode"
			}
			return out
		}
	}
	if mode == store.AnchorModeRegion && region == "" {
		out.State.ConsecutiveUnknown = st.ConsecutiveUnknown + 1
		if out.State.ConsecutiveUnknown >= MaxConsecutiveUnknown {
			out.Trip = true
			out.Violation = "probe_unknown"
			out.Reason = "missing region for anchor mode"
		}
		return out
	}
	if mode == store.AnchorModeCity && (region == "" || city == "") {
		out.State.ConsecutiveUnknown = st.ConsecutiveUnknown + 1
		if out.State.ConsecutiveUnknown >= MaxConsecutiveUnknown {
			out.Trip = true
			out.Violation = "probe_unknown"
			out.Reason = "missing city/region for anchor mode"
		}
		return out
	}
	if (mode == store.AnchorModeRegion || mode == store.AnchorModeCity) && cc == "" {
		out.State.ConsecutiveUnknown = st.ConsecutiveUnknown + 1
		if out.State.ConsecutiveUnknown >= MaxConsecutiveUnknown {
			out.Trip = true
			out.Violation = "probe_unknown"
			out.Reason = "missing country for anchor mode"
		}
		return out
	}

	out.State.ConsecutiveUnknown = 0
	out.RecordHistory = true
	out.HistoryIP = ipStr
	out.HistoryCC = cc

	if mode == store.AnchorModeAny {
		out.State.RegionMismatchStreak = 0
		out.State.CityMismatchStreak = 0
		return out
	}

	if anchor == nil || (anchor.CountryCode == "" && anchor.IP == "" && anchor.Region == "" && anchor.City == "") {
		out.BindAnchor = &store.ExitAnchor{
			IP:          ipStr,
			CountryCode: cc,
			Region:      region,
			City:        city,
			BoundAt:     now,
		}
		if mode == store.AnchorModeCountry {
			out.BindAnchor.IP = ""
			out.BindAnchor.Region = ""
			out.BindAnchor.City = ""
		}
		if mode == store.AnchorModeRegion {
			out.BindAnchor.IP = ""
			out.BindAnchor.City = ""
		}
		if mode == store.AnchorModeCity {
			out.BindAnchor.IP = ""
		}
		out.State.RegionMismatchStreak = 0
		out.State.CityMismatchStreak = 0
		return out
	}

	switch mode {
	case store.AnchorModeCountry:
		if cc != normalizeCC(anchor.CountryCode) {
			out.Trip = true
			out.Violation = "country_drift"
			out.Reason = "egress country drifted from anchor"
		}
	case store.AnchorModeRegion:
		if cc != normalizeCC(anchor.CountryCode) {
			out.Trip = true
			out.Violation = "country_drift"
			out.Reason = "egress country drifted from anchor"
			break
		}
		if region != normalizeGeo(anchor.Region) {
			out.State.RegionMismatchStreak = st.RegionMismatchStreak + 1
			if out.State.RegionMismatchStreak >= RegionCityMismatchTrip {
				out.Trip = true
				out.Violation = "region_drift"
				out.Reason = "egress region drifted from anchor"
			}
		} else {
			out.State.RegionMismatchStreak = 0
		}
	case store.AnchorModeCity:
		if cc != normalizeCC(anchor.CountryCode) {
			out.Trip = true
			out.Violation = "country_drift"
			out.Reason = "egress country drifted from anchor"
			break
		}
		if region != normalizeGeo(anchor.Region) {
			out.State.RegionMismatchStreak = st.RegionMismatchStreak + 1
			if out.State.RegionMismatchStreak >= RegionCityMismatchTrip {
				out.Trip = true
				out.Violation = "region_drift"
				out.Reason = "egress region drifted from anchor"
			}
			break
		}
		out.State.RegionMismatchStreak = 0
		if city != normalizeGeo(anchor.City) {
			out.State.CityMismatchStreak = st.CityMismatchStreak + 1
			if out.State.CityMismatchStreak >= RegionCityMismatchTrip {
				out.Trip = true
				out.Violation = "city_drift"
				out.Reason = "egress city drifted from anchor"
			}
		} else {
			out.State.CityMismatchStreak = 0
		}
	case store.AnchorModeStatic:
		if !anchoredIPsEqual(ipStr, anchor.IP) {
			out.Trip = true
			out.Violation = "ip_drift"
			out.Reason = "egress IP drifted from static anchor"
			break
		}
		if anchor.CountryCode != "" && cc != normalizeCC(anchor.CountryCode) {
			out.Trip = true
			out.Violation = "country_drift"
			out.Reason = "egress country drifted from static anchor"
		}
	}
	return out
}

func unknownTick(out TickResult, st TickState, reason string) TickResult {
	out.State.ConsecutiveUnknown = st.ConsecutiveUnknown + 1
	if out.State.ConsecutiveUnknown >= MaxConsecutiveUnknown {
		out.Trip = true
		out.Violation = "probe_unknown"
		out.Reason = reason
	}
	return out
}

func anchoredIPsEqual(observed, anchored string) bool {
	a, err := netip.ParseAddr(strings.TrimSpace(observed))
	if err != nil || !a.IsValid() {
		return false
	}
	b, err := netip.ParseAddr(strings.TrimSpace(anchored))
	if err != nil || !b.IsValid() {
		return false
	}
	return a.Unmap().Compare(b.Unmap()) == 0
}

func normalizeCC(s string) string {
	cc := strings.ToUpper(strings.TrimSpace(s))
	if !isISO2Country(cc) {
		return ""
	}
	return cc
}

func normalizeGeo(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func violationFromGateReason(reason string) string {
	r := strings.ToLower(reason)
	switch {
	case strings.Contains(r, "mainland_cn"):
		return "mainland_cn"
	case strings.HasPrefix(r, ReasonUnsupportedRegion):
		return ReasonUnsupportedRegion
	case strings.Contains(r, "bound ipv4"), strings.Contains(r, "bound_ipv4"):
		return "bound_ipv4_mismatch"
	case strings.Contains(r, "latency"):
		return "latency_exceeded"
	case strings.Contains(r, "allowed countries"), strings.Contains(r, "country"):
		return "country_denied"
	default:
		return "exit_policy_denied"
	}
}
