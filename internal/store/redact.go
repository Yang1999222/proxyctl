package store

import (
	"regexp"
	"strings"
)

var secretURLRe = regexp.MustCompile(`(?i)\b(?:https?|socks5h?|ss|ssr|vmess|vless|trojan|hysteria2|hy2|tuic)://[^\s"'<>]+`)

// RedactSecretURLs masks subscription URLs and proxy share links in free text.
func RedactSecretURLs(s string) string {
	if s == "" {
		return s
	}
	return secretURLRe.ReplaceAllString(s, "***")
}

var secretKeys = map[string]bool{
	"username": true,
	"password": true, "uuid": true, "private-key": true, "private_key": true,
	"token": true, "psk": true, "auth": true, "secret": true,
	"private-key-passphrase": true, "client-key": true,
	"protocol-param": true,
}

// RedactNode returns a shallow copy with secret config fields masked.
func RedactNode(n Node) Node {
	out := n
	out.Config = redactMap(n.Config)
	return out
}

func redactMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		lk := strings.ToLower(k)
		if secretKeys[lk] || strings.Contains(lk, "password") || strings.Contains(lk, "private") {
			out[k] = "***"
			continue
		}
		switch t := v.(type) {
		case map[string]any:
			out[k] = redactMap(t)
		default:
			out[k] = v
		}
	}
	return out
}
