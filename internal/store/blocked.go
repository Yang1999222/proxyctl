package store

import (
	"net"
	"net/netip"
	"strings"
)

// BlockedReason returns a non-empty reason when a node must not be imported/selected.
func BlockedReason(n Node) string {
	server, _ := n.Config["server"].(string)
	return BlockedServerReason(server)
}

// BlockedServerReason rejects loopback, link-local, and unspecified addresses.
func BlockedServerReason(server string) string {
	host := strings.ToLower(strings.TrimSpace(server))
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return "节点服务器缺失"
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		host == "localhost.localdomain" || host == "ip6-localhost" || host == "ip6-loopback" {
		return "server 是回环地址"
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return "" // hostname — allowed
	}
	ip = ip.Unmap()
	switch {
	case ip.IsLoopback():
		return "server 是回环地址"
	case ip.IsUnspecified():
		return "server 是未指定地址"
	case ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast():
		return "server 是链路本地地址"
	}
	return ""
}

// IsPrivateServer reports RFC1918 / ULA / CGNAT (warn, still import).
func IsPrivateServer(server string) bool {
	host := strings.TrimSpace(server)
	host = strings.Trim(host, "[]")
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	if ip.IsPrivate() {
		return true
	}
	return netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
}
