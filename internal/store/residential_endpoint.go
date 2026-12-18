package store

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// ResidentialSlotHostPort parses socks5/socks5h proxy URI into dial target.
func ResidentialSlotHostPort(sl ResidentialSlot) (host string, port int, err error) {
	raw := strings.TrimSpace(sl.URI)
	if raw == "" {
		return "", 0, fmt.Errorf("住宅槽 %d 未配置 URI", sl.Index)
	}
	lower := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(lower, "socks5h://"):
		raw = "http://" + raw[len("socks5h://"):]
	case strings.HasPrefix(lower, "socks5://"):
		raw = "http://" + raw[len("socks5://"):]
	default:
		return "", 0, fmt.Errorf("住宅槽 URI 须为 socks5(h)://")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", 0, fmt.Errorf("住宅槽 URI 无效")
	}
	h := u.Hostname()
	p := u.Port()
	if p == "" {
		return h, 1080, nil
	}
	port, err = strconv.Atoi(p)
	if err != nil || port <= 0 || port > 65535 {
		return "", 0, fmt.Errorf("住宅槽端口无效")
	}
	return h, port, nil
}