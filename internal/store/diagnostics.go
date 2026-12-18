package store

import (
	"errors"
	"net"
	"strings"
)

const (
	DNSPolicyOff        = "off"
	DNSPolicySystem     = "system"
	DNSPolicyCloudflare = "cloudflare"
	DNSPolicyGoogle     = "google"

	TunStackSystem = "system"
	TunStackGVisor = "gvisor"
)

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
	return nil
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