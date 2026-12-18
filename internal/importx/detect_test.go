package importx

import "testing"

func TestDetectLocalCandidatesNeverNil(t *testing.T) {
	if DetectLocalCandidates() == nil {
		t.Fatal("expected non-nil empty slice, got nil")
	}
}