package store

import "testing"

func TestCreateProfileAIPresetDefaultsRequireSupportedArea(t *testing.T) {
	s := NewEmpty()
	p, err := s.CreateProfile(BrowserProfile{Name: "ai", Preset: "AI", ExitPolicy: ExitPolicy{Enabled: true}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Preset != ProfilePresetAI || !RequireSupportedAreaEnabled(p.ExitPolicy) {
		t.Fatalf("preset=%q policy=%+v", p.Preset, p.ExitPolicy)
	}

	off := false
	p, err = s.CreateProfile(BrowserProfile{Name: "ai-off", Preset: ProfilePresetAI, ExitPolicy: ExitPolicy{Enabled: true, RequireSupportedArea: &off}})
	if err != nil {
		t.Fatal(err)
	}
	if p.ExitPolicy.RequireSupportedArea == nil || *p.ExitPolicy.RequireSupportedArea {
		t.Fatal("explicit opt-out must be kept")
	}

	p, err = s.CreateProfile(BrowserProfile{Name: "plain", ExitPolicy: ExitPolicy{Enabled: true}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Preset != "" || p.ExitPolicy.RequireSupportedArea != nil {
		t.Fatalf("non-AI profile changed: preset=%q require=%v", p.Preset, p.ExitPolicy.RequireSupportedArea)
	}
}

func TestCreateProfileAIPresetRejectsDisabledPolicyAndUnknownPreset(t *testing.T) {
	s := NewEmpty()
	if _, err := s.CreateProfile(BrowserProfile{Name: "ai-disabled", Preset: ProfilePresetAI}); err == nil {
		t.Fatal("AI preset with disabled exit policy must be rejected")
	}
	if _, err := s.CreateProfile(BrowserProfile{Name: "bogus", Preset: "residential", ExitPolicy: ExitPolicy{Enabled: true}}); err == nil {
		t.Fatal("unknown preset must be rejected")
	}
	if len(s.Profiles) != 0 {
		t.Fatalf("rejected creates must not append profiles, got %d", len(s.Profiles))
	}
}

func TestUpdateProfileKeepsPresetAndSupportedAreaUnlessExplicit(t *testing.T) {
	s := NewEmpty()
	p, err := s.CreateProfile(BrowserProfile{Name: "ai", Preset: ProfilePresetAI, ExitPolicy: ExitPolicy{Enabled: true}})
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.UpdateProfile(p.ID, BrowserProfile{Name: "ai", ExitPolicy: ExitPolicy{Enabled: true}})
	if err != nil {
		t.Fatal(err)
	}
	if u.Preset != ProfilePresetAI || !RequireSupportedAreaEnabled(u.ExitPolicy) {
		t.Fatalf("omitted flag must keep stored value: preset=%q policy=%+v", u.Preset, u.ExitPolicy)
	}
	if _, err := s.UpdateProfile(p.ID, BrowserProfile{Name: "ai", ExitPolicy: ExitPolicy{Enabled: false}}); err == nil {
		t.Fatal("disabling the exit policy must not bypass the supported-area check")
	}
	off := false
	u, err = s.UpdateProfile(p.ID, BrowserProfile{Name: "ai", ExitPolicy: ExitPolicy{Enabled: false, RequireSupportedArea: &off}})
	if err != nil {
		t.Fatalf("explicit opt-out then disabling must be allowed: %v", err)
	}
	if RequireSupportedAreaEnabled(u.ExitPolicy) || u.ExitPolicy.Enabled {
		t.Fatalf("policy=%+v", u.ExitPolicy)
	}
}
