package store

import (
	"strings"
	"testing"
)

func TestAIAccountCRUDAndUnbind(t *testing.T) {
	s := NewEmpty()
	s.Sources = []Source{{
		ID: "src_1", Name: "src", Kind: SourceKindFile,
		Nodes: []Node{{ID: "n1", Name: "n1", Type: "ss", Config: map[string]any{"server": "203.0.113.10", "port": 443, "cipher": "aes-256-gcm", "password": "x"}}},
	}}
	ch, err := s.UpsertChain("us-chain", []string{"n1"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.CreateProfile(BrowserProfile{Name: "env-a", ChainID: ch.ID, ExitPolicy: ExitPolicy{Enabled: true, TimeoutSec: DefaultProbeTimeoutS}})
	if err != nil {
		t.Fatal(err)
	}

	created, err := s.CreateAIAccount(AIAccount{
		Name: "工作主账号", Platform: "claude", Plan: "Max", ProfileID: p.ID, LaunchMethod: AIAccountLaunchBrowser,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !ValidAIAccountID(created.ID) {
		t.Fatalf("id=%s", created.ID)
	}
	pub := s.RedactAIAccount(created)
	if !pub.ProfileBound || pub.ProfileName != "env-a" || !pub.LaunchReady {
		t.Fatalf("public=%+v", pub)
	}
	if pub.ChainID != ch.ID || pub.ChainName != "us-chain" || !pub.ChainValid {
		t.Fatalf("expected bound chain projection, got %+v", pub)
	}
	if pub.LoginStatus != AIAccountLoginStatusClientConfirm {
		t.Fatalf("login_status=%q", pub.LoginStatus)
	}

	if _, err := s.CreateAIAccount(AIAccount{Name: "工作主账号", Platform: "claude"}); err == nil {
		t.Fatal("expected duplicate name rejection")
	}
	if _, err := s.CreateAIAccount(AIAccount{Name: "bad", Platform: "claude", ProfileID: "prof_deadbeefdead"}); err == nil {
		t.Fatal("expected missing profile rejection")
	}

	updated, err := s.UpdateAIAccount(created.ID, AIAccount{
		Name: "工作主账号", Platform: "claude", Plan: "Pro", LaunchMethod: AIAccountLaunchClaudeDesktop,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.ProfileID != "" || updated.LaunchMethod != AIAccountLaunchClaudeDesktop {
		t.Fatalf("updated=%+v", updated)
	}
	if s.RedactAIAccount(updated).LaunchReady {
		t.Fatal("claude desktop must not be launch-ready")
	}

	rebound, err := s.UpdateAIAccount(created.ID, AIAccount{
		Name: "工作主账号", Platform: "claude", ProfileID: p.ID, LaunchMethod: AIAccountLaunchBrowser,
	})
	if err != nil {
		t.Fatal(err)
	}
	s.UnbindAIAccountsFromProfile(p.ID)
	got, _, ok := s.FindAIAccount(rebound.ID)
	if !ok || got.ProfileID != "" {
		t.Fatalf("expected unbind, got %+v", got)
	}

	if _, err := s.DeleteAIAccount(created.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.ValidateAIAccounts(); err != nil {
		t.Fatal(err)
	}
}

func TestAIAccountRejectsControlChars(t *testing.T) {
	s := NewEmpty()
	if _, err := s.CreateAIAccount(AIAccount{Name: "bad\nname", Platform: "claude"}); err == nil {
		t.Fatal("expected name control-char rejection")
	}
	if _, err := s.CreateAIAccount(AIAccount{Name: "ok", Platform: "not-a-platform"}); err == nil || !strings.Contains(err.Error(), "平台") {
		t.Fatalf("expected platform rejection, err=%v", err)
	}
}
