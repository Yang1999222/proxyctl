package importx

import (
	"fmt"
	"strings"
)

// splitProxyURI splits scheme, userinfo, host:port using the last '@' before ? or #.
// Matches vpnkit heuristic when userinfo contains '@' or '/'.
func splitProxyURI(raw string) (scheme, userinfo, hostport, fragment string, err error) {
	raw = strings.TrimSpace(raw)
	colon := strings.Index(raw, "://")
	if colon < 0 {
		return "", "", "", "", fmt.Errorf("缺少 scheme://")
	}
	scheme = strings.ToLower(raw[:colon])
	rest := raw[colon+3:]
	fragment = ""
	if hash := strings.Index(rest, "#"); hash >= 0 {
		fragment = rest[hash+1:]
		rest = rest[:hash]
	}
	query := ""
	if q := strings.Index(rest, "?"); q >= 0 {
		query = rest[q:]
		rest = rest[:q]
	}
	_ = query
	at := strings.LastIndex(rest, "@")
	if at >= 0 {
		userinfo = rest[:at]
		hostport = rest[at+1:]
	} else {
		hostport = rest
	}
	if strings.TrimSpace(hostport) == "" {
		return "", "", "", "", fmt.Errorf("缺少主机")
	}
	return scheme, userinfo, hostport, fragment, nil
}