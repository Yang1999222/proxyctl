package api

import (
	"strings"
	"testing"
)

func TestNormalizeDelayBatchIDs(t *testing.T) {
	ids := []string{" n1 ", "n2", "n1", "", "n2"}
	got, err := normalizeDelayBatchIDs(ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "n1" || got[1] != "n2" {
		t.Fatalf("got=%v", got)
	}
}

func TestNormalizeDelayBatchIDsRejectsEmpty(t *testing.T) {
	if _, err := normalizeDelayBatchIDs(nil); err == nil {
		t.Fatal("expected error")
	}
}

func TestDelayBatchLimitsMatchDesktopClient(t *testing.T) {
	if maxDelayBatchIDs != 50 {
		t.Fatalf("maxDelayBatchIDs=%d; sync ui/desktop/src/lib/delayBatch.ts MAX_DELAY_BATCH_IDS", maxDelayBatchIDs)
	}
	if defaultDelayBatchConcurrency != 8 {
		t.Fatalf("default=%d; sync ui/desktop DEFAULT_DELAY_BATCH_CONCURRENCY", defaultDelayBatchConcurrency)
	}
}

func TestNormalizeDelayBatchIDsMax(t *testing.T) {
	var ids []string
	for i := 0; i < maxDelayBatchIDs+1; i++ {
		ids = append(ids, "n")
	}
	if _, err := normalizeDelayBatchIDs(ids); err == nil || !strings.Contains(err.Error(), "最多") {
		t.Fatalf("err=%v", err)
	}
}