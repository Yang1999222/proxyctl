package diag

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/probe"
	"github.com/Yang1999222/proxyctl/internal/store"
)

const (
	sentinelPassword = "SENTinEl-Pa55w0rd-DO-NOT-LEAK"
	sentinelToken    = "tok_LEAKME_9f3a2b1c"
	sentinelFullIP   = "203.0.113.77"
)

func sampleAuditInput(t *testing.T) AuditInput {
	t.Helper()
	p := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Name: "audit-test",
		Port: 19001,
		Auth: store.Auth{Username: "pc_user", Password: sentinelPassword},
		ExitPolicy: store.ExitPolicy{
			Enabled:    true,
			AnchorMode: store.AnchorModeStatic,
			Anchor: &store.ExitAnchor{
				IP:          sentinelFullIP,
				CountryCode: "US",
				Region:      "California",
				City:        "Los Angeles",
			},
		},
		CircuitBreak: &store.CircuitBreakState{
			Active:    true,
			Violation: "country_drift",
			Reason:    "password=" + sentinelPassword + " ip=" + sentinelFullIP,
		},
	}
	st := store.Store{
		Profiles: []store.BrowserProfile{p},
		Sources: []store.Source{{
			ID:   "src1",
			Name: "s",
			Nodes: []store.Node{{
				ID:   "n1",
				Name: "node",
				Type: "ss",
				Config: map[string]any{
					"server":   "198.51.100.9",
					"password": sentinelPassword,
					"token":    sentinelToken,
				},
			}},
		}},
	}
	return AuditInput{
		Profile: p,
		Store:   st,
		Negative: []probe.NegativeResult{{
			ID:     probe.NegSTUNUDPDirect,
			Status: probe.NegExposed,
			Detail: "stun mapped " + sentinelFullIP + " password=" + sentinelPassword,
		}},
		SelfCheck: &SelfCheckSnapshot{
			Timezone: "Asia/Tokyo",
			Language: "ja-JP",
		},
		ExpectedTimezone: "America/Los_Angeles",
		GeneratedAt:      time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC),
	}
}

func TestAuditReportNeverLeaksSecrets(t *testing.T) {
	in := sampleAuditInput(t)
	md := RenderAuditMarkdown(in)
	view := BuildAuditView(in)
	rawJSON, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	blobs := []string{md, string(rawJSON)}

	for _, blob := range blobs {
		for _, secret := range []string{sentinelPassword, sentinelToken, "Proxy-Authorization"} {
			if strings.Contains(blob, secret) {
				t.Fatalf("leak %q in output:\n%s", secret, blob)
			}
		}
		if strings.Contains(blob, sentinelFullIP) {
			t.Fatalf("full IP leaked:\n%s", blob)
		}
		// Coarse mask of the planted egress IP must appear instead.
		if !strings.Contains(blob, "203.0.113.0/24") {
			t.Fatalf("expected masked IP prefix in output:\n%s", blob)
		}
	}
	if !strings.Contains(md, "proxyctl audit report") {
		t.Fatal("missing title")
	}
	if view.Score >= 100 {
		t.Fatalf("expected score penalty, got %d", view.Score)
	}
}

func TestMaskIP(t *testing.T) {
	if got := MaskIP("203.0.113.77"); got != "203.0.113.0/24" {
		t.Fatalf("got %q", got)
	}
	if got := MaskIP("2001:db8:abcd:0012::1"); !strings.HasPrefix(got, "2001:db8:abcd::/") {
		t.Fatalf("got %q", got)
	}
	if MaskIP("") != "" {
		t.Fatal("empty")
	}
}

func TestBuildAuditViewOmitsPasswordField(t *testing.T) {
	in := sampleAuditInput(t)
	v := BuildAuditView(in)
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), `"password"`) || strings.Contains(string(b), sentinelPassword) {
		t.Fatalf("json=%s", b)
	}
	if strings.Contains(string(b), `"username"`) || strings.Contains(string(b), "pc_user") {
		t.Fatalf("username leaked in audit view: %s", b)
	}
	md := RenderAuditMarkdown(in)
	if strings.Contains(md, "pc_user") || strings.Contains(md, sentinelPassword) {
		t.Fatalf("credentials leaked in audit markdown: %s", md)
	}
	if !strings.Contains(v.AnchorSummary, "203.0.113.0/24") {
		t.Fatalf("anchor=%q", v.AnchorSummary)
	}
}

func TestAuditReportSelfCheckNotRun(t *testing.T) {
	in := sampleAuditInput(t)
	in.SelfCheck = nil
	in.ExpectedLanguage = "ja-JP"
	v := BuildAuditView(in)
	if v.SelfCheck != nil {
		t.Fatalf("self_check=%+v want nil", v.SelfCheck)
	}
	for _, h := range v.Hints {
		if strings.Contains(h, "timezone") || strings.Contains(h, "language") {
			t.Fatalf("no self-check must not produce mismatch hint: %q", h)
		}
	}
	md := RenderAuditMarkdown(in)
	if !strings.Contains(md, "## Self-check\n\n_not run_\n") {
		t.Fatalf("expected not run:\n%s", md)
	}
}

func TestAuditReportSelfCheckPass(t *testing.T) {
	in := sampleAuditInput(t)
	in.SelfCheck = &SelfCheckSnapshot{
		Timezone:   "America/Los_Angeles",
		Language:   "en-us",
		ReceivedAt: time.Date(2026, 12, 18, 11, 59, 0, 0, time.UTC),
	}
	in.ExpectedLanguage = "en-US"
	v := BuildAuditView(in)
	sc := v.SelfCheck
	if sc == nil || !sc.Pass || sc.TimezoneMatch == nil || !*sc.TimezoneMatch || sc.LanguageMatch == nil || !*sc.LanguageMatch {
		t.Fatalf("self_check=%+v", sc)
	}
	md := RenderAuditMarkdown(in)
	for _, want := range []string{
		"- result: **pass**",
		"- timezone: `America/Los_Angeles` (expected `America/Los_Angeles`, ok)",
		"- language: `en-us` (expected `en-US`, ok)",
		"- received_at: `2026-12-18T11:59:00Z`",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("missing %q:\n%s", want, md)
		}
	}
}

func TestAuditReportSelfCheckFail(t *testing.T) {
	in := sampleAuditInput(t)
	in.ExpectedLanguage = "en-US"
	base := BuildAuditView(AuditInput{Profile: in.Profile, Store: in.Store, Negative: in.Negative, GeneratedAt: in.GeneratedAt})
	v := BuildAuditView(in)
	if v.SelfCheck == nil || v.SelfCheck.Pass {
		t.Fatalf("expected fail: %+v", v.SelfCheck)
	}
	if v.Score != base.Score-15 {
		t.Fatalf("score=%d want %d", v.Score, base.Score-15)
	}
	md := RenderAuditMarkdown(in)
	for _, want := range []string{
		"- result: **fail**",
		"(expected `America/Los_Angeles`, mismatch)",
		"- language: `ja-JP` (expected `en-US`, mismatch)",
		"browser language mismatches expected fingerprint",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("missing %q:\n%s", want, md)
		}
	}
}

func TestAuditReportSelfCheckNoExpectation(t *testing.T) {
	in := sampleAuditInput(t)
	in.ExpectedTimezone = ""
	v := BuildAuditView(in)
	if v.SelfCheck == nil || !v.SelfCheck.Pass || v.SelfCheck.TimezoneMatch != nil || v.SelfCheck.LanguageMatch != nil {
		t.Fatalf("self_check=%+v", v.SelfCheck)
	}
	if md := RenderAuditMarkdown(in); !strings.Contains(md, "- timezone: `Asia/Tokyo` (no expected value)") {
		t.Fatalf("md:\n%s", md)
	}
}

func TestAuditReportSelfCheckRedacted(t *testing.T) {
	in := sampleAuditInput(t)
	in.SelfCheck = &SelfCheckSnapshot{
		Timezone: "tz " + sentinelFullIP,
		Language: "x password=" + sentinelPassword,
	}
	in.ExpectedTimezone = "token=" + sentinelToken
	md := RenderAuditMarkdown(in)
	raw, err := json.Marshal(BuildAuditView(in))
	if err != nil {
		t.Fatal(err)
	}
	for _, blob := range []string{md, string(raw)} {
		for _, secret := range []string{sentinelPassword, sentinelToken, sentinelFullIP} {
			if strings.Contains(blob, secret) {
				t.Fatalf("self-check leaked %q:\n%s", secret, blob)
			}
		}
	}
}

func TestRenderAuditMarkdownNegativeTable(t *testing.T) {
	in := sampleAuditInput(t)
	md := RenderAuditMarkdown(in)
	if !strings.Contains(md, string(probe.NegSTUNUDPDirect)) {
		t.Fatal(md)
	}
	if !strings.Contains(md, "`exposed`") {
		t.Fatal(md)
	}
}
