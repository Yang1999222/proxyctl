package compiler

import "github.com/Yang1999222/proxyctl/internal/store"

// DNSBlock maps store diagnostics.dns_policy to a Mihomo dns section.
// Default (off) keeps P0: node server names via OS resolver; socks5h for targets.
func DNSBlock(d store.Diagnostics) map[string]any {
	policy := d.DNSPolicy
	if policy == "" {
		policy = store.DNSPolicyOff
	}
	switch policy {
	case store.DNSPolicyOff:
		return map[string]any{"enable": false}
	case store.DNSPolicySystem:
		return map[string]any{
			"enable":           true,
			"enhanced-mode":    "redir-host",
			"nameserver":       []any{"system"},
			"use-system-hosts": true,
		}
	case store.DNSPolicyCloudflare:
		return map[string]any{
			"enable":             true,
			"enhanced-mode":      "redir-host",
			"nameserver":         []any{"https://1.1.1.1/dns-query", "https://1.0.0.1/dns-query"},
			"default-nameserver": []any{"1.1.1.1", "1.0.0.1"},
			"use-system-hosts":   true,
		}
	case store.DNSPolicyGoogle:
		return map[string]any{
			"enable":             true,
			"enhanced-mode":      "redir-host",
			"nameserver":         []any{"https://dns.google/dns-query"},
			"default-nameserver": []any{"8.8.8.8", "8.8.4.4"},
			"use-system-hosts":   true,
		}
	default:
		return map[string]any{"enable": false}
	}
}