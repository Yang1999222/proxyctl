package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeAIRunTextStripsSecretsIPsAndPaths(t *testing.T) {
	in := `出口 IP 198.51.100.77 与 bound 203.0.113.9 / 2001:db8:abcd:0012::1 不一致；user@example.com token=abcd C:\Users\me\AppData\Local\proxyctl\profiles\prof_x\browser /home/me/.local/state/proxyctl`
	got := SanitizeAIRunText(in)
	for _, leak := range []string{
		"198.51.100.77",
		"203.0.113.9",
		"2001:db8:abcd:0012::1",
		"user@example.com",
		`C:\Users\me\AppData\Local\proxyctl`,
		`/home/me/.local/state/proxyctl`,
	} {
		if strings.Contains(got, leak) {
			t.Fatalf("sanitized text still contains %q: %q", leak, got)
		}
	}
	if got == "" {
		t.Fatal("sanitized text should keep a readable remainder")
	}
}

func TestAppendAIRunRecordPersistsRedactedEvents(t *testing.T) {
	dir := t.TempDir()
	stateRoot := filepath.Join(dir, "state")
	if err := os.MkdirAll(stateRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	err := AppendAIRunRecord(stateRoot, AIRunRecord{
		Kind:        AIRunKindBlockedLaunch,
		Status:      AIRunStatusBlocked,
		Title:       "已阻止启动",
		Reason:      "egress IP 198.51.100.77 does not match bound IPv4 203.0.113.10; see C:\\secret\\browser",
		AccountID:   "acct_0123456789ab",
		AccountName: "产品研究",
		ProfileName: "ai-env",
		ChainName:   "出口链路",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(aiRunRecordsPath(stateRoot))
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, leak := range []string{"198.51.100.77", "203.0.113.10", `C:\secret\browser`, `"password"`, `"email"`, `"token"`} {
		if strings.Contains(body, leak) {
			t.Fatalf("run record file leaked %q: %s", leak, body)
		}
	}
	recs, err := LoadAIRunRecords(stateRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 {
		t.Fatalf("expected 1 record, got %d", len(recs))
	}
	if recs[0].Kind != AIRunKindBlockedLaunch || recs[0].AccountName != "产品研究" {
		t.Fatalf("unexpected record: %+v", recs[0])
	}
	if strings.Contains(recs[0].Reason, "198.51.100.77") {
		t.Fatal("loaded record still contains a full IP")
	}
}
