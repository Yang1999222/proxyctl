package store

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidProfileID(t *testing.T) {
	id := NewProfileID()
	if !ValidProfileID(id) {
		t.Fatalf("NewProfileID()=%q should be valid", id)
	}
	invalid := []string{
		"",
		"prof_",
		"prof_12345",
		"prof_0123456789AB", // uppercase hex
		"prof_0123456789ag", // non-hex
		"prof_0123456789abc",
		"../prof_0123456789ab",
		"prof_0123456789ab/..",
		"prof_0123456789ab\n",
		"ch_0123456789ab",
	}
	for _, s := range invalid {
		if ValidProfileID(s) {
			t.Fatalf("ValidProfileID(%q) = true, want false", s)
		}
	}
	if !ValidProfileID("prof_0123456789ab") {
		t.Fatal("expected valid lowercase hex profile id")
	}
}

func TestNormalizeExitPolicy(t *testing.T) {
	ep := ExitPolicy{
		Enabled:          true,
		AllowedCountries: []string{"us", " jp ", "US", ""},
		BoundIPv4:        " 203.0.113.10 ",
		MaxLatencyMS:     500,
		TimeoutSec:       0,
	}
	if err := NormalizeExitPolicy(&ep); err != nil {
		t.Fatalf("NormalizeExitPolicy unexpected err: %v", err)
	}
	if len(ep.AllowedCountries) != 2 || ep.AllowedCountries[0] != "JP" || ep.AllowedCountries[1] != "US" {
		t.Fatalf("AllowedCountries=%v", ep.AllowedCountries)
	}
	if ep.BoundIPv4 != "203.0.113.10" {
		t.Fatalf("BoundIPv4=%q", ep.BoundIPv4)
	}
	if ep.TimeoutSec != DefaultProbeTimeoutS {
		t.Fatalf("TimeoutSec=%d, want %d", ep.TimeoutSec, DefaultProbeTimeoutS)
	}
	if ep.AnchorMode != AnchorModeAny {
		t.Fatalf("AnchorMode=%q, want %q", ep.AnchorMode, AnchorModeAny)
	}
	if EffectiveMonitorIntervalSec(ep) != DefaultMonitorIntervalSec {
		t.Fatalf("EffectiveMonitorIntervalSec=%d", EffectiveMonitorIntervalSec(ep))
	}

	// Clamp low & high
	low := ExitPolicy{TimeoutSec: 1}
	if err := NormalizeExitPolicy(&low); err != nil || low.TimeoutSec != 3 {
		t.Fatalf("low timeout=%d err=%v", low.TimeoutSec, err)
	}
	high := ExitPolicy{TimeoutSec: 99}
	if err := NormalizeExitPolicy(&high); err != nil || high.TimeoutSec != 30 {
		t.Fatalf("high timeout=%d err=%v", high.TimeoutSec, err)
	}

	monLow := ExitPolicy{MonitorIntervalSec: 5}
	if err := NormalizeExitPolicy(&monLow); err != nil || monLow.MonitorIntervalSec != MinMonitorIntervalSec {
		t.Fatalf("monitor low=%d err=%v", monLow.MonitorIntervalSec, err)
	}
	monHigh := ExitPolicy{MonitorIntervalSec: 9999}
	if err := NormalizeExitPolicy(&monHigh); err != nil || monHigh.MonitorIntervalSec != MaxMonitorIntervalSec {
		t.Fatalf("monitor high=%d err=%v", monHigh.MonitorIntervalSec, err)
	}
	monOff := ExitPolicy{MonitorIntervalSec: -1}
	if err := NormalizeExitPolicy(&monOff); err != nil || EffectiveMonitorIntervalSec(monOff) != 0 {
		t.Fatalf("monitor off effective=%d err=%v", EffectiveMonitorIntervalSec(monOff), err)
	}

	country := ExitPolicy{AnchorMode: " COUNTRY "}
	if err := NormalizeExitPolicy(&country); err != nil || country.AnchorMode != AnchorModeCountry {
		t.Fatalf("AnchorMode country=%q err=%v", country.AnchorMode, err)
	}

	// Invalid cases
	if err := NormalizeExitPolicy(&ExitPolicy{AllowedCountries: []string{"USA"}}); err == nil {
		t.Fatal("expected error for 3-letter country code")
	}
	if err := NormalizeExitPolicy(&ExitPolicy{AllowedCountries: []string{"U1"}}); err == nil {
		t.Fatal("expected error for numeric country code")
	}
	if err := NormalizeExitPolicy(&ExitPolicy{BoundIPv4: "2001:db8::1"}); err == nil {
		t.Fatal("expected error for IPv6 bound_ipv4")
	}
	if err := NormalizeExitPolicy(&ExitPolicy{MaxLatencyMS: -1}); err == nil {
		t.Fatal("expected error for negative max_latency_ms")
	}
	if err := NormalizeExitPolicy(&ExitPolicy{AnchorMode: "continent"}); err == nil {
		t.Fatal("expected error for invalid anchor_mode")
	}
	if err := NormalizeExitPolicy(&ExitPolicy{MonitorIntervalSec: -2}); err == nil {
		t.Fatal("expected error for monitor_interval_sec < -1")
	}
	if err := NormalizeExitPolicy(&ExitPolicy{Anchor: &ExitAnchor{CountryCode: "USA"}}); err == nil {
		t.Fatal("expected error for bad anchor country")
	}
}

func TestNormalizeFingerprint(t *testing.T) {
	fp := FingerprintSpec{}
	if err := NormalizeFingerprint(&fp); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if fp.Lang != DefaultProfileLang || fp.WindowWidth != DefaultWindowWidth || fp.WindowHeight != DefaultWindowHeight {
		t.Fatalf("defaults not applied: %+v", fp)
	}

	if err := NormalizeFingerprint(&FingerprintSpec{WindowWidth: 320}); err == nil {
		t.Fatal("expected error for width < 640")
	}
	if err := NormalizeFingerprint(&FingerprintSpec{WindowWidth: 4000}); err == nil {
		t.Fatal("expected error for width > 3840")
	}
	if err := NormalizeFingerprint(&FingerprintSpec{WindowHeight: 100}); err == nil {
		t.Fatal("expected error for height < 480")
	}
	if err := NormalizeFingerprint(&FingerprintSpec{WindowHeight: 3000}); err == nil {
		t.Fatal("expected error for height > 2160")
	}
	if err := NormalizeFingerprint(&FingerprintSpec{UserAgent: "Mozilla/5.0\r\nX-Inject: 1"}); err == nil {
		t.Fatal("expected error for CR/LF in user_agent")
	}
	if err := NormalizeFingerprint(&FingerprintSpec{UserAgent: strings.Repeat("a", 513)}); err == nil {
		t.Fatal("expected error for >512 byte user_agent")
	}
	if err := NormalizeFingerprint(&FingerprintSpec{Lang: "en-US\n"}); err == nil {
		t.Fatal("expected error for LF in lang")
	}
	if err := NormalizeFingerprint(&FingerprintSpec{Timezone: "America/New_York\r"}); err == nil {
		t.Fatal("expected error for CR in timezone")
	}
}

func TestProfileCRUDAndRedaction(t *testing.T) {
	s := NewEmpty()
	s.Sources = []Source{{
		ID:   "src",
		Name: "src",
		Nodes: []Node{
			{ID: "a", Name: "US-1", Type: "ss", Config: map[string]any{"server": "203.0.113.1", "port": 8388}},
			{ID: "b", Name: "US-2", Type: "ss", Config: map[string]any{"server": "203.0.113.2", "port": 8389}},
		},
	}}
	ch, err := s.UpsertChain("us-chain", []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}

	p, err := s.CreateProfile(BrowserProfile{
		Name:       "Work US",
		Notes:      "primary account",
		ChainID:    ch.ID,
		Browser:    "chrome",
		ExitPolicy: ExitPolicy{Enabled: true, AllowedCountries: []string{"us"}},
	})
	if err != nil {
		t.Fatalf("CreateProfile err: %v", err)
	}
	if !ValidProfileID(p.ID) {
		t.Fatalf("invalid id=%q", p.ID)
	}
	if p.Auth.Username == "" || p.Auth.Password == "" {
		t.Fatalf("empty auth: %+v", p.Auth)
	}
	if p.Port < MinProfilePort || p.Port > MaxProfilePort || p.Port == s.Port {
		t.Fatalf("bad port=%d global=%d", p.Port, s.Port)
	}
	if !strings.HasPrefix(p.ProxyURLH(), "socks5h://") || !strings.Contains(p.ProxyURLH(), p.Auth.Password) {
		t.Fatalf("ProxyURLH=%q", p.ProxyURLH())
	}
	if !strings.HasPrefix(p.HTTPProxyURL(), "http://") || !strings.Contains(p.HTTPProxyURL(), p.Auth.Password) {
		t.Fatalf("HTTPProxyURL=%q", p.HTTPProxyURL())
	}
	if ProfileGroupName(p.ID) != "PROF_"+p.ID {
		t.Fatalf("ProfileGroupName=%q", ProfileGroupName(p.ID))
	}
	if ProfileListenerName(p.ID) != "prof_"+p.ID {
		t.Fatalf("ProfileListenerName=%q", ProfileListenerName(p.ID))
	}

	// Duplicate name rejected
	if _, err := s.CreateProfile(BrowserProfile{Name: "Work US"}); err == nil {
		t.Fatal("expected duplicate name error")
	}

	// Colliding port with global s.Port rejected
	if _, err := s.CreateProfile(BrowserProfile{Name: "BadPort", Port: s.Port}); err == nil {
		t.Fatal("expected global port collision error")
	}

	// Colliding port with existing profile rejected
	if _, err := s.CreateProfile(BrowserProfile{Name: "DupPort", Port: p.Port}); err == nil {
		t.Fatal("expected profile port collision error")
	}

	// Redaction MUST NOT leak Auth.Username or Auth.Password
	pub := RedactProfile(p, s)
	if pub.Listen != "127.0.0.1" || !pub.ChainValid || pub.ChainName != "us-chain" {
		t.Fatalf("unexpected public view: %+v", pub)
	}
	rawJSON, err := json.Marshal(pub)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawJSON), p.Auth.Password) {
		t.Fatalf("password leaked in BrowserProfilePublic JSON: %s", rawJSON)
	}
	if p.Auth.Username != "" && strings.Contains(string(rawJSON), p.Auth.Username) {
		t.Fatalf("username leaked in BrowserProfilePublic JSON: %s", rawJSON)
	}

	// Update preserves ID, Auth, CreatedAt and allows port change
	origAuth := p.Auth
	origCreated := p.CreatedAt
	newPort := 18901
	if newPort == p.Port || newPort == s.Port {
		newPort = 18902
	}
	updated, err := s.UpdateProfile(p.ID, BrowserProfile{
		ID:      "prof_000000000000", // must be ignored
		Name:    "Work US Renamed",
		Notes:   "updated",
		ChainID: ch.ID,
		Browser: "edge",
		Port:    newPort,
		Auth:    Auth{Username: "hacker", Password: "bad"}, // must be ignored
		ExitPolicy: ExitPolicy{
			Enabled:          true,
			AllowedCountries: []string{"jp"},
			MaxLatencyMS:     300,
		},
		Fingerprint: FingerprintSpec{
			Lang:         "ja-JP",
			Timezone:     "Asia/Tokyo",
			WindowWidth:  1440,
			WindowHeight: 900,
		},
	})
	if err != nil {
		t.Fatalf("UpdateProfile err: %v", err)
	}
	if updated.ID != p.ID || updated.Auth != origAuth || !updated.CreatedAt.Equal(origCreated) {
		t.Fatalf("immutable fields changed: got=%+v wantID=%s", updated, p.ID)
	}
	if updated.Port != newPort || updated.Browser != BrowserKindEdge || updated.Name != "Work US Renamed" {
		t.Fatalf("mutable fields not updated: %+v", updated)
	}
	if err := s.ValidateProfiles(); err != nil {
		t.Fatalf("ValidateProfiles err: %v", err)
	}

	// Delete
	del, err := s.DeleteProfile(p.ID)
	if err != nil || del.ID != p.ID {
		t.Fatalf("DeleteProfile got=%+v err=%v", del, err)
	}
	if len(s.Profiles) != 0 {
		t.Fatalf("expected 0 profiles after delete, got %d", len(s.Profiles))
	}
}

func TestResolveProfileChainHopsFallbackToLastResolvedIDs(t *testing.T) {
	s := NewEmpty()
	s.Sources = []Source{{
		ID:   "src",
		Name: "src",
		Nodes: []Node{
			{ID: "n1", Name: "JP-1", Type: "ss", Config: map[string]any{"server": "203.0.113.1", "port": 8388}},
		},
	}}
	// Chain with max_delay_ms filter fails ResolveHops(hops, nil), so fallback to LastResolvedIDs must succeed.
	ch := NamedChain{
		ID:   ChainID("fast-jp"),
		Name: "fast-jp",
		Hops: []RouteHop{{
			Filter: &HopFilter{Region: "JP", MaxDelayMS: 120},
		}},
		LastResolvedIDs: []string{"n1"},
	}
	s.Chains = []NamedChain{ch}

	hops, gotCh, err := s.ResolveProfileChainHops(ch.ID)
	if err != nil {
		t.Fatalf("expected fallback resolution to succeed, err=%v", err)
	}
	if gotCh.ID != ch.ID || len(hops) != 1 || hops[0].NodeID != "n1" {
		t.Fatalf("hops=%+v ch=%+v", hops, gotCh)
	}
}

func TestValidateProfilesRejectsInvalidState(t *testing.T) {
	base := func(p BrowserProfile) Store {
		s := NewEmpty()
		s.Port = 17890
		s.Profiles = []BrowserProfile{p}
		return s
	}
	good := BrowserProfile{
		ID:   "prof_0123456789ab",
		Name: "ok",
		Port: 18000,
		Auth: Auth{Username: "u", Password: "p"},
	}
	if err := base(good).ValidateProfiles(); err != nil {
		t.Fatalf("good profile failed: %v", err)
	}

	// Bad ID
	badID := good
	badID.ID = "../escape"
	if err := base(badID).ValidateProfiles(); err == nil {
		t.Fatal("expected error for invalid profile id")
	}

	// Global port collision
	samePort := good
	samePort.Port = 17890
	if err := base(samePort).ValidateProfiles(); err == nil {
		t.Fatal("expected error for global port collision")
	}

	// Port out of range
	lowPort := good
	lowPort.Port = 80
	if err := base(lowPort).ValidateProfiles(); err == nil {
		t.Fatal("expected error for port < 1024")
	}

	// Empty password
	noPass := good
	noPass.Auth.Password = ""
	if err := base(noPass).ValidateProfiles(); err == nil {
		t.Fatal("expected error for empty password")
	}

	// Duplicate port between profiles
	s := base(good)
	second := good
	second.ID = "prof_fedcba987654"
	s.Profiles = append(s.Profiles, second)
	if err := s.ValidateProfiles(); err == nil {
		t.Fatal("expected error for duplicate profile port")
	}
}
