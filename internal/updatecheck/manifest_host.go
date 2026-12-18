package updatecheck

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

func rejectBlockedManifestURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if err := validateHTTPSURL(raw, "manifest_url"); err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("manifest URL host is not allowed")
	}
	if blockedManifestHostName(u.Hostname()) {
		return fmt.Errorf("manifest URL host is not allowed")
	}
	return nil
}

// BlockedManifestHost reports whether raw must not be used as a manifest URL
// (loopback/literal loopback forms, *.local, or unparseable URLs).
func BlockedManifestHost(raw string) bool {
	return rejectBlockedManifestURL(raw) != nil
}

func blockedManifestHostName(host string) bool {
	host = normalizeManifestHost(host)
	if host == "" {
		return true
	}
	if host == "localhost" || strings.HasSuffix(host, ".local") {
		return true
	}
	if ip := parseManifestHostIP(host); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

func normalizeManifestHost(host string) string {
	host = strings.TrimSpace(host)
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	return host
}

func parseManifestHostIP(host string) net.IP {
	if ip := net.ParseIP(host); ip != nil {
		return ip
	}
	if ip := parseIPv4DottedForms(host); ip != nil {
		return ip
	}
	if strings.HasPrefix(host, "0x") || strings.HasPrefix(host, "0X") {
		if ip := parseHexIPv4(host[2:]); ip != nil {
			return ip
		}
	}
	if isDecimalUint(host) {
		var n uint64
		for i := 0; i < len(host); i++ {
			n = n*10 + uint64(host[i]-'0')
		}
		if n <= 0xffffffff {
			return net.IPv4(byte(n>>24), byte(n>>16), byte(n>>8), byte(n)).To4()
		}
	}
	return nil
}

func parseHexIPv4(hex string) net.IP {
	if len(hex) == 0 || len(hex) > 8 {
		return nil
	}
	var n uint32
	for i := 0; i < len(hex); i++ {
		c := hex[i]
		var d byte
		switch {
		case c >= '0' && c <= '9':
			d = c - '0'
		case c >= 'a' && c <= 'f':
			d = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			d = c - 'A' + 10
		default:
			return nil
		}
		n = n*16 + uint32(d)
	}
	return net.IPv4(byte(n>>24), byte(n>>16), byte(n>>8), byte(n)).To4()
}

func parseIPv4DottedForms(host string) net.IP {
	if !strings.Contains(host, ".") {
		return nil
	}
	parts := strings.Split(host, ".")
	if len(parts) == 0 || len(parts) > 4 {
		return nil
	}
	var out [4]byte
	for i, p := range parts {
		if p == "" {
			return nil
		}
		var oct uint16
		for j := 0; j < len(p); j++ {
			if p[j] < '0' || p[j] > '9' {
				return nil
			}
			oct = oct*10 + uint16(p[j]-'0')
		}
		if oct > 255 {
			return nil
		}
		out[i] = byte(oct)
	}
	// Shorthand IPv4: "127.1" => 127.0.0.1 (remaining octets are zero).
	for i := len(parts); i < 4; i++ {
		out[i] = 0
	}
	return net.IPv4(out[0], out[1], out[2], out[3]).To4()
}

func isDecimalUint(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}