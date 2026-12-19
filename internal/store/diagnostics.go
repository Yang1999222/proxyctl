package store

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

const (
	DNSPolicyOff        = "off"
	DNSPolicySystem     = "system"
	DNSPolicyCloudflare = "cloudflare"
	DNSPolicyGoogle     = "google"

	RuleModeRule   = "rule"
	RuleModeGlobal = "global"

	TunStackSystem = "system"
	TunStackGVisor = "gvisor"
)

// NormalizeRuleMode accepts only rule or global. Direct mode is forbidden.
func NormalizeRuleMode(mode string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		return RuleModeRule, nil
	}
	switch m {
	case RuleModeRule, RuleModeGlobal:
		return m, nil
	case "direct":
		return "", errors.New("禁止直连模式")
	default:
		return "", errors.New("rule_mode 须为 rule 或 global")
	}
}

// RuleModeIsGlobal reports whether diagnostics ask for global proxy mode.
func RuleModeIsGlobal(mode string) bool {
	return strings.EqualFold(strings.TrimSpace(mode), RuleModeGlobal)
}

// NormalizeDiagnostics fills defaults and validates user input.
func (d *Diagnostics) NormalizeDiagnostics() error {
	if d.DNSPolicy == "" {
		d.DNSPolicy = DNSPolicyOff
	}
	switch d.DNSPolicy {
	case DNSPolicyOff, DNSPolicySystem, DNSPolicyCloudflare, DNSPolicyGoogle:
	default:
		return errors.New("dns_policy 无效")
	}
	mode, err := NormalizeRuleMode(d.RuleMode)
	if err != nil {
		return err
	}
	d.RuleMode = mode
	d.BoundIPv4 = strings.TrimSpace(d.BoundIPv4)
	if d.BoundIPv4 != "" {
		if ip := net.ParseIP(d.BoundIPv4); ip == nil || ip.To4() == nil {
			return errors.New("bound_ipv4 必须是 IPv4")
		}
	}
	norm, err := NormalizeDirectDomains(d.DirectDomains)
	if err != nil {
		return err
	}
	d.DirectDomains = norm
	routeNorm, err := NormalizeDirectDomains(d.RouteDomains)
	if err != nil {
		return err
	}
	d.RouteDomains = routeNorm
	if d.TunEnabled {
		if d.TunStack == "" {
			d.TunStack = TunStackSystem
		}
		switch d.TunStack {
		case TunStackSystem, TunStackGVisor:
		default:
			return errors.New("tun_stack 须为 system 或 gvisor")
		}
	} else {
		d.TunStack = ""
		d.TunDisableAutoRoute = false
	}
	normTargets, err := NormalizeUnlockProbeTargets(d.UnlockProbeTargets)
	if err != nil {
		return err
	}
	d.UnlockProbeTargets = normTargets
	return nil
}

const maxUnlockProbeTargets = 8

// NormalizeUnlockProbeTargets validates optional HTTPS URL overrides.
func NormalizeUnlockProbeTargets(in []UnlockProbeTarget) ([]UnlockProbeTarget, error) {
	if len(in) == 0 {
		return nil, nil
	}
	if len(in) > maxUnlockProbeTargets {
		return nil, errors.New("unlock_probe_targets 最多 8 条")
	}
	seen := map[string]bool{}
	out := make([]UnlockProbeTarget, 0, len(in))
	for _, t := range in {
		key := strings.ToLower(strings.TrimSpace(t.Key))
		raw := strings.TrimSpace(t.URL)
		if key == "" || raw == "" {
			return nil, errors.New("unlock_probe_targets 须包含 key 与 url")
		}
		if !validUnlockProbeTargetKey(key) {
			return nil, errors.New("unlock_probe_targets key 无效")
		}
		if seen[key] {
			return nil, errors.New("unlock_probe_targets key 重复")
		}
		seen[key] = true
		u, err := parseHTTPSProbeURL(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, UnlockProbeTarget{Key: key, URL: u})
	}
	return out, nil
}

func validUnlockProbeTargetKey(key string) bool {
	if key == "netflix" || key == "youtube" || key == "disney" {
		return true
	}
	id, ok := strings.CutPrefix(key, "custom:")
	if !ok || id == "" || len(id) > 24 {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func parseHTTPSProbeURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "", errors.New("unlock_probe_targets url 须为不含凭据的 HTTPS")
	}
	if u.Fragment != "" {
		u.Fragment = ""
	}
	return u.String(), nil
}

// IPRuleWarning returns a user-visible warning when static IP binding disagrees with egress.
func IPRuleWarning(d Diagnostics, egressIP string) string {
	egressIP = strings.TrimSpace(egressIP)
	if !d.StaticIP || d.BoundIPv4 == "" || egressIP == "" {
		return ""
	}
	if egressIP == d.BoundIPv4 {
		return ""
	}
	return "出口 IP " + egressIP + " 与绑定 " + d.BoundIPv4 + " 不一致"
}
