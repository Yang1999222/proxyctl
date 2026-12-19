package diag

import (
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/probe"
	"github.com/Yang1999222/proxyctl/internal/store"
)

const sentinelFullIPv6 = "2001:db8:abcd:12:3456:789a:bcde:f012"

func TestMaskIPIdempotent(t *testing.T) {
	cases := map[string]string{
		"203.0.113.77":        "203.0.113.0/24",
		"203.0.113.0/24":      "203.0.113.0/24",
		"203.0.113.77/32":     "203.0.113.0/24",
		"10.0.0.0/8":          "10.0.0.0/8",
		"::ffff:203.0.113.77": "203.0.113.0/24",
		sentinelFullIPv6:      "2001:db8:abcd::/48",
		"2001:db8:abcd::/48":  "2001:db8:abcd::/48",
		"2001:db8:abcd::/128": "2001:db8:abcd::/48",
		"fe80::1%eth0":        "fe80::/48",
	}
	for in, want := range cases {
		got := MaskIP(in)
		if got != want {
			t.Fatalf("MaskIP(%q)=%q want %q", in, got, want)
		}
		if again := MaskIP(got); again != got {
			t.Fatalf("MaskIP not idempotent for %q: %q -> %q", in, got, again)
		}
	}
	for _, bad := range []string{"203.0.113.0/33", "2001:db8::/129", "not-an-ip", "1.2.3.4/x"} {
		if got := MaskIP(bad); got != "[invalid-ip]" {
			t.Fatalf("MaskIP(%q)=%q", bad, got)
		}
	}
}

func TestScrubTextIdempotentForMaskedPrefixes(t *testing.T) {
	for _, in := range []string{
		"ip=203.0.113.0/24",
		"ip=2001:db8:abcd::/48",
		"anchor ip=203.0.113.0/24, cc=US",
		"| `x` | 2001:db8:abcd::/48 |",
	} {
		if got := scrubText(in); got != in {
			t.Fatalf("scrubText changed already-masked text: %q -> %q", in, got)
		}
	}
	once := scrubText("from " + sentinelFullIP + " and " + sentinelFullIPv6 + ".")
	if twice := scrubText(once); twice != once {
		t.Fatalf("scrubText not idempotent: %q -> %q", once, twice)
	}
	if strings.Contains(once, "/24/24") || strings.Contains(once, "/48/48") {
		t.Fatalf("double mask: %q", once)
	}
}

func TestScrubTextMasksFullIPv4AndIPv6(t *testing.T) {
	cases := []struct{ in, full string }{
		{"stun mapped " + sentinelFullIP, sentinelFullIP},
		{"end of sentence " + sentinelFullIP + ".", sentinelFullIP},
		{"host:" + sentinelFullIP + ":443", sentinelFullIP},
		{"x" + sentinelFullIP + "y", sentinelFullIP},
		{"v6 " + sentinelFullIPv6, sentinelFullIPv6},
		{"[" + sentinelFullIPv6 + "]:443", sentinelFullIPv6},
		{"v6 " + sentinelFullIPv6 + ".", sentinelFullIPv6},
		{"compressed 2001:db8:abcd:12::77 here", "2001:db8:abcd:12::77"},
		{"mapped ::ffff:" + sentinelFullIP, sentinelFullIP},
		{"single host " + sentinelFullIP + "/32", sentinelFullIP + "/32"},
	}
	for _, tc := range cases {
		got := scrubText(tc.in)
		if strings.Contains(got, tc.full) {
			t.Fatalf("full IP %q leaked: %q -> %q", tc.full, tc.in, got)
		}
	}
	if got := scrubText("v6 " + sentinelFullIPv6); !strings.Contains(got, "2001:db8:abcd::/48") {
		t.Fatalf("expected /48 mask: %q", got)
	}
	if got := scrubText("at 12:30:45 build 1.2.3"); got != "at 12:30:45 build 1.2.3" {
		t.Fatalf("non-IP text altered: %q", got)
	}
}

func TestAuditReportNoDoubleMaskAndNoFullIPs(t *testing.T) {
	in := sampleAuditInput(t)
	in.Profile.ExitPolicy.Anchor.IP = sentinelFullIPv6
	in.Negative = append(in.Negative,
		probe.NegativeResult{ID: probe.NegIPv6DirectLeak, Status: probe.NegExposed, Detail: "reached via " + sentinelFullIPv6},
		probe.NegativeResult{ID: probe.NegUDP53DNSDirect, Status: probe.NegUnknown, Detail: "prefix 198.51.100.0/24 already masked"},
	)
	in.Store = store.Store{Profiles: []store.BrowserProfile{in.Profile}}
	md := RenderAuditMarkdown(in)
	for _, bad := range []string{"/24/24", "/48/48", "/24/", "/48/", sentinelFullIP, sentinelFullIPv6} {
		if strings.Contains(md, bad) {
			t.Fatalf("report contains %q:\n%s", bad, md)
		}
	}
	for _, want := range []string{"203.0.113.0/24", "2001:db8:abcd::/48", "198.51.100.0/24"} {
		if !strings.Contains(md, want) {
			t.Fatalf("report missing %q:\n%s", want, md)
		}
	}
	neg := RedactNegative(RedactNegative(in.Negative))
	for i, n := range RedactNegative(in.Negative) {
		if neg[i].Detail != n.Detail {
			t.Fatalf("RedactNegative not idempotent: %q vs %q", n.Detail, neg[i].Detail)
		}
	}
}
