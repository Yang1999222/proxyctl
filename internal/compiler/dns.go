package compiler

import (
	"fmt"
	"net"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/store"
)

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

// assertDNSListenLoopback rejects a DNS listener that is missing loopback binding.
// An omitted listen key is allowed: the product does not open a DNS port by default.
func assertDNSListenLoopback(raw any) error {
	if raw == nil {
		return nil
	}
	dns, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("dns 段格式无效")
	}
	listen, exists := dns["listen"]
	if !exists || listen == nil {
		return nil
	}
	s := strings.TrimSpace(fmt.Sprint(listen))
	if s == "" {
		return nil
	}
	host := s
	if h, _, err := net.SplitHostPort(s); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		return fmt.Errorf("DNS listen 必须绑定回环地址（当前 %q）", s)
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("DNS listen 必须绑定回环地址（当前 %q）", s)
	}
	return nil
}
