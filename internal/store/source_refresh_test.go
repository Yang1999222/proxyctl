package store

import (
	"testing"
	"time"
)

func TestSubscriptionRefreshDue(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	src := Source{
		Kind: SourceKindURL, URL: "https://example/sub", Interval: 3600,
		Updated: now.Add(-2 * time.Hour),
	}
	if !src.SubscriptionRefreshDue(now) {
		t.Fatal("should be due")
	}
	src.Updated = now.Add(-30 * time.Minute)
	if src.SubscriptionRefreshDue(now) {
		t.Fatal("should not be due")
	}
}