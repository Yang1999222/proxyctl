package unlockprobe

import (
	"net/http"
	"regexp"
	"strings"
	"unicode"
)

// Result is one target's interpreted outcome.
type Result struct {
	Status    string `json:"status"`
	Region    string `json:"region,omitempty"`
	LatencyMS int    `json:"latency_ms,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

var (
	reCountryJSON = regexp.MustCompile(`(?i)"(?:country|requestCountry|currentCountry|geoCountry)"\s*:\s*"([A-Za-z]{2})"`)
	reDataCountry = regexp.MustCompile(`(?i)data-country=["']([A-Za-z]{2})["']`)
	reLocLine     = regexp.MustCompile(`(?i)\bloc=([A-Za-z]{2})\b`)
)

// Parse classifies an HTTP response. Ambiguous or transport-failed outcomes are
// unknown, never blocked. Network errors must be handled by the caller.
func Parse(key string, statusCode int, body []byte) Result {
	text := string(body)
	lower := strings.ToLower(text)
	region := extractRegion(text)

	switch {
	case statusCode == 0:
		return Result{Status: "unknown", Detail: "no_response"}
	case statusCode == http.StatusUnavailableForLegalReasons || statusCode == http.StatusForbidden:
		return Result{Status: "blocked", Region: region, Detail: "geo"}
	}

	if blockedHint(key, statusCode, lower) {
		return Result{Status: "blocked", Region: region, Detail: "geo"}
	}
	if unlockedHint(key, statusCode, lower) {
		return Result{Status: "unlocked", Region: region}
	}
	if statusCode >= 500 {
		return Result{Status: "unknown", Detail: "upstream"}
	}
	if statusCode >= 400 {
		return Result{Status: "unknown", Detail: "http"}
	}
	return Result{Status: "unknown", Region: region, Detail: "unparsed"}
}

func blockedHint(key string, statusCode int, lower string) bool {
	switch key {
	case "netflix":
		return strings.Contains(lower, "not available in your") ||
			strings.Contains(lower, "isn't available") ||
			strings.Contains(lower, "is not available") ||
			strings.Contains(lower, "/unsupported") ||
			statusCode == http.StatusNotFound
	case "youtube":
		return strings.Contains(lower, "premium is not available") ||
			strings.Contains(lower, "not available in your country")
	case "disney":
		return strings.Contains(lower, "not available in your region") ||
			strings.Contains(lower, "disney+ is unavailable")
	default:
		return false
	}
}

func unlockedHint(key string, statusCode int, lower string) bool {
	if statusCode < 200 || statusCode >= 400 {
		return false
	}
	switch key {
	case "netflix":
		return strings.Contains(lower, "watch now") ||
			strings.Contains(lower, "nflx") ||
			strings.Contains(lower, `"@type":"movie"`) ||
			strings.Contains(lower, `"@type":"tvseries"`)
	case "youtube":
		return strings.Contains(lower, "youtube premium") && !strings.Contains(lower, "not available")
	case "disney":
		return strings.Contains(lower, "disney+") && !strings.Contains(lower, "unavailable")
	default:
		return statusCode >= 200 && statusCode < 300
	}
}

func extractRegion(text string) string {
	for _, re := range []*regexp.Regexp{reCountryJSON, reDataCountry, reLocLine} {
		if m := re.FindStringSubmatch(text); len(m) == 2 {
			return normalizeRegion(m[1])
		}
	}
	return ""
}

func normalizeRegion(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if len(s) != 2 {
		return ""
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return ""
		}
	}
	return s
}
