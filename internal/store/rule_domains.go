package store

import (
	"errors"
	"strings"
)

// GroupResidential is the Mihomo selector for residential slot proxies.
const GroupResidential = "RESIDENTIAL"

var presetRouteDomains = map[string][]string{
	"google": {
		"google.com",
		"googleapis.com",
		"gstatic.com",
		"accounts.google.com",
		"googleusercontent.com",
	},
	"stripe": {
		"stripe.com",
		"stripe.network",
		"pay.stripe.com",
	},
	"claude": {
		"claude.ai",
		"anthropic.com",
	},
}

// ExpandRuleRouteDomains merges presets and explicit route_domains (deduped).
func ExpandRuleRouteDomains(d Diagnostics) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	add := func(doms ...string) error {
		for _, raw := range doms {
			d := strings.ToLower(strings.TrimSpace(raw))
			if d == "" {
				continue
			}
			d = strings.TrimPrefix(d, "*.")
			if strings.Contains(d, "*") {
				return errors.New("route_domains 不允许通配符")
			}
			if seen[d] {
				continue
			}
			seen[d] = true
			out = append(out, d)
		}
		return nil
	}
	if d.RulePresets.Google {
		if err := add(presetRouteDomains["google"]...); err != nil {
			return nil, err
		}
	}
	if d.RulePresets.Stripe {
		if err := add(presetRouteDomains["stripe"]...); err != nil {
			return nil, err
		}
	}
	if d.RulePresets.Claude {
		if err := add(presetRouteDomains["claude"]...); err != nil {
			return nil, err
		}
	}
	for _, line := range d.RouteDomains {
		for _, part := range strings.FieldsFunc(line, func(r rune) bool {
			return r == '\n' || r == ',' || r == ';'
		}) {
			if err := add(part); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}