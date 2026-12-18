package store

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"unicode"
)

const MaxDirectDomains = 200

// NormalizeDirectDomains validates and deduplicates direct domain whitelist entries.
func NormalizeDirectDomains(domains []string) ([]string, error) {
	if len(domains) > MaxDirectDomains {
		return nil, fmt.Errorf("direct_domains 至多 %d 条", MaxDirectDomains)
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(domains))
	for i, raw := range domains {
		d := strings.TrimSpace(strings.ToLower(raw))
		if d == "" {
			continue
		}
		if strings.ContainsAny(d, " \t,;|") {
			return nil, fmt.Errorf("第 %d 条域名含非法字符", i+1)
		}
		if err := validateDirectDomain(d); err != nil {
			return nil, fmt.Errorf("第 %d 条：%w", i+1, err)
		}
		if seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out, nil
}

func validateDirectDomain(d string) error {
	d = strings.TrimPrefix(d, "*.")
	if strings.TrimPrefix(d, ".") == "" {
		return errors.New("域名不能为空或仅有点")
	}
	if d == "*" || d == "all" {
		return errors.New("禁止匹配全部流量")
	}
	if net.ParseIP(d) != nil {
		return errors.New("请用 DOMAIN 规则域名，不要写 IP（P2.2 仅域名白名单）")
	}
	if strings.Contains(d, "..") || strings.HasPrefix(d, "-") {
		return errors.New("域名格式无效")
	}
	for _, r := range d {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '-' {
			continue
		}
		return errors.New("域名含非法字符")
	}
	labels := strings.Split(d, ".")
	if len(labels) < 1 || labels[len(labels)-1] == "" {
		return errors.New("域名格式无效")
	}
	return nil
}