package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestHashEgressIPStableAndUnmaps(t *testing.T) {
	salt := []byte("0123456789abcdef0123456789abcdef")
	h1, err := HashEgressIP(salt, "203.0.113.10")
	if err != nil {
		t.Fatal(err)
	}
	h2, err := HashEgressIP(salt, "::ffff:203.0.113.10")
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 {
		t.Fatalf("Unmap mismatch: %s vs %s", h1, h2)
	}
	h3, err := HashEgressIP(salt, "198.51.100.1")
	if err != nil || h3 == h1 {
		t.Fatalf("different IPs must differ: %s %s err=%v", h1, h3, err)
	}
	if strings.Contains(h1, "203.0.113") {
		t.Fatal("hash leaked plaintext IP")
	}
}

func TestRecordExitHistoryNoPlaintextAndPrune(t *testing.T) {
	state := t.TempDir()
	id := "prof_0123456789ab"
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

	if _, err := RecordExitEvent(state, id, "203.0.113.10", "us", AnchorModeCountry, now.Add(-50*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordExitEvent(state, id, "198.51.100.2", "jp", AnchorModeCountry, now); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(ExitHistoryPathForTest(state, id))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "203.0.113") || strings.Contains(string(raw), "198.51.100") {
		t.Fatalf("plaintext IP in history file: %s", raw)
	}
	var f exitHistoryFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	// 50h-old event pruned when recording the new one.
	if len(f.Events) != 1 {
		t.Fatalf("events=%d want 1 after prune, body=%s", len(f.Events), raw)
	}
	if f.Events[0].Country != "JP" {
		t.Fatalf("country=%q", f.Events[0].Country)
	}

	saltPath := filepath.Join(state, "exit-ip.salt")
	if _, err := os.Stat(saltPath); err != nil {
		t.Fatalf("salt missing: %v", err)
	}
}

func TestCheckExitCollisionOtherProfileAndStrict(t *testing.T) {
	state := t.TempDir()
	a := "prof_aaaaaaaaaaaa"
	b := "prof_bbbbbbbbbbbb"
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	ip := "203.0.113.77"

	if _, err := RecordExitEvent(state, a, ip, "US", AnchorModeAny, now); err != nil {
		t.Fatal(err)
	}
	res, err := CheckExitCollision(state, b, ip, now)
	if err != nil {
		t.Fatal(err)
	}
	if !res.HasCollision() || res.Collisions[0].Kind != "other_profile" || res.Collisions[0].ProfileID != a {
		t.Fatalf("collision=%+v", res)
	}
	if DecideExitCollision(ExitPolicy{}, res) != CollisionWarn {
		t.Fatal("default must warn")
	}
	if DecideExitCollision(ExitPolicy{StrictIPCollision: true}, res) != CollisionBlocked {
		t.Fatal("strict must block")
	}
	if DecideExitCollision(ExitPolicy{StrictIPCollision: true}, ExitCollisionResult{}) != CollisionOK {
		t.Fatal("no collision must be ok")
	}
}

func TestPreResetSnapshotCollisionAndHistorySurvives(t *testing.T) {
	state := t.TempDir()
	id := "prof_cccccccccccc"
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	ip := "203.0.113.88"

	if _, err := RecordExitEvent(state, id, ip, "DE", AnchorModeStatic, now); err != nil {
		t.Fatal(err)
	}
	histBefore, err := os.ReadFile(ExitHistoryPathForTest(state, id))
	if err != nil {
		t.Fatal(err)
	}

	if err := SnapshotPreResetExits(state, id, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(PreResetExitsPathForTest(state, id)); err != nil {
		t.Fatal(err)
	}

	// Simulate ResetProfileData: only remove browser/
	browser := filepath.Join(state, "profiles", id, "browser")
	if err := os.MkdirAll(browser, 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(browser, "x"), []byte("1"), 0o600)
	if err := os.RemoveAll(browser); err != nil {
		t.Fatal(err)
	}

	histAfter, err := os.ReadFile(ExitHistoryPathForTest(state, id))
	if err != nil {
		t.Fatal(err)
	}
	if string(histBefore) != string(histAfter) {
		t.Fatal("reset must not clear exit-history.json")
	}

	res, err := CheckExitCollision(state, id, ip, now)
	if err != nil {
		t.Fatal(err)
	}
	foundPre := false
	for _, c := range res.Collisions {
		if c.Kind == "pre_reset" {
			foundPre = true
		}
	}
	if !foundPre {
		t.Fatalf("expected pre_reset collision, got %+v", res)
	}
}

func TestCorruptExitHistoryFailClosed(t *testing.T) {
	state := t.TempDir()
	id := "prof_dddddddddddd"
	dir := filepath.Join(state, "profiles", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := ExitHistoryPathForTest(state, id)
	if err := os.WriteFile(path, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := RecordExitEvent(state, id, "203.0.113.1", "US", "", time.Now().UTC())
	if err == nil {
		t.Fatal("expected fail-closed on corrupt history")
	}
	matches, _ := filepath.Glob(path + ".corrupted.*.bak")
	if len(matches) == 0 {
		t.Fatal("expected corrupted bak quarantine")
	}
}

func TestRecordExitEventConcurrentNoLostEvents(t *testing.T) {
	state := t.TempDir()
	id := "prof_0123456789ab"
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	const n = 16
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		i := i
		go func() {
			defer wg.Done()
			ip := fmt.Sprintf("203.0.113.%d", (i%200)+1)
			if _, err := RecordExitEvent(state, id, ip, "US", AnchorModeAny, now.Add(time.Duration(i)*time.Millisecond)); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	f, err := loadExitHistoryFile(exitHistoryPath(state, id))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Events) != n {
		t.Fatalf("events=%d want %d (lost concurrent writes)", len(f.Events), n)
	}
}
