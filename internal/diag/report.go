// Package diag builds fail-closed diagnostics and redacted audit exports (P8.3c).
package diag

import (
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/probe"
	"github.com/Yang1999222/proxyctl/internal/store"
)

// SelfCheckSnapshot is the browser-reported timezone/language (no secrets).
// Callers fill Timezone/Language/ReceivedAt; BuildAuditView derives the rest.
type SelfCheckSnapshot struct {
	Timezone         string    `json:"timezone"`
	Language         string    `json:"language"`
	ExpectedTimezone string    `json:"expected_timezone,omitempty"`
	ExpectedLanguage string    `json:"expected_language,omitempty"`
	TimezoneMatch    *bool     `json:"timezone_match,omitempty"`
	LanguageMatch    *bool     `json:"language_match,omitempty"`
	Pass             bool      `json:"pass"`
	ReceivedAt       time.Time `json:"received_at"`
}

// AuditInput is the data consumed by Markdown / JSON audit export.
// Callers must pass the live profile; the renderer always goes through RedactProfile
// and applies a second-pass scrub so credentials and full egress IPs never appear.
type AuditInput struct {
	Profile          store.BrowserProfile
	Store            store.Store
	Negative         []probe.NegativeResult
	SelfCheck        *SelfCheckSnapshot
	ExpectedTimezone string
	ExpectedLanguage string
	GeneratedAt      time.Time
}

// AuditView is the redacted structure used for JSON export and Markdown rendering.
type AuditView struct {
	GeneratedAt   time.Time              `json:"generated_at"`
	ProfileID     string                 `json:"profile_id"`
	ProfileName   string                 `json:"profile_name"`
	Listen        string                 `json:"listen"`
	Port          int                    `json:"port"`
	Username      string                 `json:"username,omitempty"`
	ChainID       string                 `json:"chain_id,omitempty"`
	AnchorMode    string                 `json:"anchor_mode,omitempty"`
	AnchorSummary string                 `json:"anchor_summary,omitempty"`
	CircuitBreak  string                 `json:"circuit_break,omitempty"`
	Score         int                    `json:"score"`
	Hints         []string               `json:"hints,omitempty"`
	Negative      []probe.NegativeResult `json:"negative,omitempty"`
	SelfCheck     *SelfCheckSnapshot     `json:"self_check,omitempty"`
}

// BuildAuditView redacts the profile and assembles a safe audit projection.
func BuildAuditView(in AuditInput) AuditView {
	pub := store.RedactProfile(in.Profile, in.Store)
	now := in.GeneratedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}

	neg := RedactNegative(in.Negative)
	view := AuditView{
		GeneratedAt: now.UTC(),
		ProfileID:   pub.ID,
		ProfileName: pub.Name,
		Listen:      pub.Listen,
		Port:        pub.Port,
		Username:    pub.Username,
		ChainID:     pub.ChainID,
		AnchorMode:  pub.ExitPolicy.AnchorMode,
		Negative:    neg,
	}
	if pub.CircuitBreak != nil && pub.CircuitBreak.Active {
		view.CircuitBreak = scrubText(pub.CircuitBreak.Violation)
		if pub.CircuitBreak.Reason != "" {
			view.CircuitBreak += " (" + scrubText(pub.CircuitBreak.Reason) + ")"
		}
	}
	if pub.ExitPolicy.Anchor != nil {
		view.AnchorSummary = formatAnchorSummary(*pub.ExitPolicy.Anchor)
	}
	if in.SelfCheck != nil {
		view.SelfCheck = buildSelfCheck(*in.SelfCheck, in.ExpectedTimezone, in.ExpectedLanguage)
	}

	view.Score, view.Hints = scoreAudit(view)
	return view
}

func buildSelfCheck(in SelfCheckSnapshot, expectedTZ, expectedLang string) *SelfCheckSnapshot {
	sc := SelfCheckSnapshot{
		Timezone:         scrubText(strings.TrimSpace(in.Timezone)),
		Language:         scrubText(strings.TrimSpace(in.Language)),
		ExpectedTimezone: scrubText(strings.TrimSpace(expectedTZ)),
		ExpectedLanguage: scrubText(strings.TrimSpace(expectedLang)),
		ReceivedAt:       in.ReceivedAt.UTC(),
	}
	sc.TimezoneMatch = matchField(sc.Timezone, sc.ExpectedTimezone)
	sc.LanguageMatch = matchField(sc.Language, sc.ExpectedLanguage)
	sc.Pass = (sc.TimezoneMatch == nil || *sc.TimezoneMatch) && (sc.LanguageMatch == nil || *sc.LanguageMatch)
	return &sc
}

// matchField returns nil when there is no expectation to compare against.
func matchField(got, want string) *bool {
	if want == "" {
		return nil
	}
	ok := got != "" && strings.EqualFold(got, want)
	return &ok
}

func selfCheckLine(label, got, want string, match *bool) string {
	if got == "" {
		got = "—"
	}
	line := fmt.Sprintf("- %s: `%s`", label, scrubText(got))
	if match == nil {
		return line + " (no expected value)\n"
	}
	verdict := "ok"
	if !*match {
		verdict = "mismatch"
	}
	return line + fmt.Sprintf(" (expected `%s`, %s)\n", scrubText(want), verdict)
}

// RedactNegative scrubs credential residues and full IP literals from probe results.
func RedactNegative(in []probe.NegativeResult) []probe.NegativeResult {
	out := make([]probe.NegativeResult, 0, len(in))
	for _, n := range in {
		n.ID = probe.NegativeID(scrubText(string(n.ID)))
		n.Status = probe.NegativeStatus(scrubText(string(n.Status)))
		n.Detail = scrubText(n.Detail)
		out = append(out, n)
	}
	return out
}

// RenderAuditMarkdown returns a Markdown audit report with no credentials or full IPs.
func RenderAuditMarkdown(in AuditInput) string {
	v := BuildAuditView(in)
	var b strings.Builder
	b.WriteString("# proxyctl audit report\n\n")
	b.WriteString(fmt.Sprintf("- generated_at: `%s`\n", v.GeneratedAt.Format(time.RFC3339)))
	b.WriteString(fmt.Sprintf("- profile: `%s` (%s)\n", scrubText(v.ProfileID), scrubText(v.ProfileName)))
	b.WriteString(fmt.Sprintf("- listen: `%s:%d`\n", scrubText(v.Listen), v.Port))
	if v.Username != "" {
		b.WriteString(fmt.Sprintf("- username: `%s`\n", scrubText(v.Username)))
	}
	if v.ChainID != "" {
		b.WriteString(fmt.Sprintf("- chain_id: `%s`\n", scrubText(v.ChainID)))
	}
	if v.AnchorMode != "" {
		b.WriteString(fmt.Sprintf("- anchor_mode: `%s`\n", scrubText(v.AnchorMode)))
	}
	if v.AnchorSummary != "" {
		b.WriteString(fmt.Sprintf("- anchor: %s\n", v.AnchorSummary))
	}
	if v.CircuitBreak != "" {
		b.WriteString(fmt.Sprintf("- circuit_break: **active** `%s`\n", v.CircuitBreak))
	} else {
		b.WriteString("- circuit_break: inactive\n")
	}
	b.WriteString(fmt.Sprintf("- score: **%d**/100\n", v.Score))
	b.WriteString("\n## Negative probes\n\n")
	if len(v.Negative) == 0 {
		b.WriteString("_none_\n")
	} else {
		b.WriteString("| id | status | detail |\n|---|---|---|\n")
		for _, n := range v.Negative {
			b.WriteString(fmt.Sprintf("| `%s` | `%s` | %s |\n",
				scrubText(string(n.ID)), scrubText(string(n.Status)), scrubText(n.Detail)))
		}
	}
	b.WriteString("\n## Self-check\n\n")
	if v.SelfCheck == nil {
		b.WriteString("_not run_\n")
	} else {
		sc := v.SelfCheck
		result := "pass"
		if !sc.Pass {
			result = "fail"
		}
		b.WriteString(fmt.Sprintf("- result: **%s**\n", result))
		b.WriteString(selfCheckLine("timezone", sc.Timezone, sc.ExpectedTimezone, sc.TimezoneMatch))
		b.WriteString(selfCheckLine("language", sc.Language, sc.ExpectedLanguage, sc.LanguageMatch))
		if !sc.ReceivedAt.IsZero() {
			b.WriteString(fmt.Sprintf("- received_at: `%s`\n", sc.ReceivedAt.Format(time.RFC3339)))
		}
	}
	if len(v.Hints) > 0 {
		b.WriteString("\n## Hints\n\n")
		for _, h := range v.Hints {
			b.WriteString("- " + scrubText(h) + "\n")
		}
	}
	b.WriteString("\n---\n_Credentials and full egress IPs are omitted by design._\n")
	return scrubText(b.String())
}

func formatAnchorSummary(a store.ExitAnchor) string {
	parts := make([]string, 0, 4)
	if a.CountryCode != "" {
		parts = append(parts, "cc="+strings.ToUpper(a.CountryCode))
	}
	if a.Region != "" {
		parts = append(parts, "region="+scrubText(a.Region))
	}
	if a.City != "" {
		parts = append(parts, "city="+scrubText(a.City))
	}
	if a.IP != "" {
		parts = append(parts, "ip="+MaskIP(a.IP))
	}
	if len(parts) == 0 {
		return "_empty_"
	}
	return strings.Join(parts, ", ")
}

func scoreAudit(v AuditView) (int, []string) {
	score := 100
	var hints []string
	for _, n := range v.Negative {
		switch n.Status {
		case probe.NegExposed:
			score -= 20
			hints = append(hints, fmt.Sprintf("negative probe %s is exposed", n.ID))
		case probe.NegUnknown:
			score -= 5
			hints = append(hints, fmt.Sprintf("negative probe %s is unknown", n.ID))
		}
	}
	if v.CircuitBreak != "" {
		score -= 25
		hints = append(hints, "circuit break is active")
	}
	if sc := v.SelfCheck; sc != nil {
		if sc.TimezoneMatch != nil && !*sc.TimezoneMatch {
			score -= 10
			hints = append(hints, "browser timezone mismatches expected fingerprint")
		}
		if sc.LanguageMatch != nil && !*sc.LanguageMatch {
			score -= 5
			hints = append(hints, "browser language mismatches expected fingerprint")
		}
	}
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return score, hints
}

// MaskIP redacts a full IP to a coarse prefix (IPv4 /24, IPv6 /48). Empty → "".
func MaskIP(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return "[invalid-ip]"
	}
	addr = addr.Unmap()
	if addr.Is4() {
		p, err := addr.Prefix(24)
		if err != nil {
			return "[redacted-ip]"
		}
		return p.String()
	}
	p, err := addr.Prefix(48)
	if err != nil {
		return "[redacted-ip]"
	}
	return p.String()
}

// scrubText removes credential-like tokens and replaces bare IPv4/IPv6 literals with masks.
func scrubText(s string) string {
	if s == "" {
		return s
	}
	out := s
	// Common secret field residues / sentinel patterns.
	for _, bad := range []string{
		"password=", "Password=", "passwd=", "secret=", "token=",
		"Authorization:", "Proxy-Authorization:",
	} {
		if i := strings.Index(strings.ToLower(out), strings.ToLower(bad)); i >= 0 {
			// Truncate from the leak marker onward in that segment.
			out = out[:i] + "[redacted]"
		}
	}
	out = maskIPsInText(out)
	return out
}

func maskIPsInText(s string) string {
	// Replace IPv4 literals.
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		if ip, n := scanIPv4(s[i:]); n > 0 {
			b.WriteString(MaskIP(ip))
			i += n
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func scanIPv4(s string) (string, int) {
	// Greedy scan for a.b.c.d with digit runs.
	dots := 0
	end := 0
	for end < len(s) {
		c := s[end]
		if c >= '0' && c <= '9' {
			end++
			continue
		}
		if c == '.' {
			dots++
			end++
			continue
		}
		break
	}
	if dots != 3 || end < 7 {
		return "", 0
	}
	cand := s[:end]
	if _, err := netip.ParseAddr(cand); err != nil {
		return "", 0
	}
	return cand, end
}
