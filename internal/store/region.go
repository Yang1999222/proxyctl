package store

import "regexp"

type regionRule struct {
	key string
	re  *regexp.Regexp
}

var regionRules = []regionRule{
	{key: "HK", re: regexp.MustCompile(`(?i)香港|hong\s*kong|\bhk\b`)},
	{key: "US", re: regexp.MustCompile(`(?i)美国|united states|\bus\b|salt lake|utah`)},
	{key: "JP", re: regexp.MustCompile(`(?i)日本|japan|\bjp\b|tokyo`)},
	{key: "TW", re: regexp.MustCompile(`(?i)台湾|taiwan|\btw\b`)},
	{key: "SG", re: regexp.MustCompile(`(?i)新加坡|singapore|\bsg\b`)},
	{key: "KR", re: regexp.MustCompile(`(?i)韩国|korea|\bkr\b|首尔`)},
	{key: "GB", re: regexp.MustCompile(`(?i)英国|united kingdom|\buk\b|\bgb\b|london`)},
	{key: "KH", re: regexp.MustCompile(`(?i)柬埔寨|cambodia|\bkh\b`)},
}

// RegionKeyForNodeName matches the desktop Nodes region chips (P2.4 hop filters).
func RegionKeyForNodeName(name string) string {
	for _, r := range regionRules {
		if r.re.MatchString(name) {
			return r.key
		}
	}
	return "OTHER"
}