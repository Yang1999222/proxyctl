package unlockprobe

import (
	"context"
	"fmt"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

// FetchFunc is the HTTP GET used by Probe. Production uses Fetch.
type FetchFunc func(ctx context.Context, proxyURL, rawURL string, timeout time.Duration) (FetchResult, error)

// Options controls a single selected-exit probe (A1).
type Options struct {
	ProxyURL string
	Targets  []Target
	Timeout  time.Duration
	Fetch    FetchFunc
}

// ProbeTargets runs each target through the authenticated local proxy.
func ProbeTargets(ctx context.Context, opt Options) (map[string]Result, error) {
	if opt.Fetch == nil {
		opt.Fetch = Fetch
	}
	if opt.Timeout <= 0 {
		opt.Timeout = DefaultTimeout
	}
	if len(opt.Targets) == 0 {
		return nil, fmt.Errorf("targets 无效")
	}
	out := make(map[string]Result, len(opt.Targets))
	for _, t := range opt.Targets {
		fr, err := opt.Fetch(ctx, opt.ProxyURL, t.URL, opt.Timeout)
		if err != nil {
			out[t.Key] = Result{Status: "unknown", Detail: "fetch", LatencyMS: int(fr.Latency / time.Millisecond)}
			continue
		}
		parsed := Parse(t.Key, fr.StatusCode, fr.Body)
		parsed.LatencyMS = int(fr.Latency / time.Millisecond)
		out[t.Key] = parsed
	}
	return out, nil
}

// ProbeUnlockMap converts probe results into store entries with source=probe.
func ProbeUnlockMap(results map[string]Result) map[string]store.UnlockEntry {
	out := make(map[string]store.UnlockEntry, len(results))
	now := time.Now().UTC().Format(time.RFC3339)
	for key, r := range results {
		sk := store.StoreUnlockKey(key)
		if sk == "" {
			continue
		}
		st := r.Status
		if st != "unlocked" && st != "blocked" && st != "unknown" {
			st = "unknown"
		}
		out[sk] = store.UnlockEntry{
			Status:    st,
			Region:    r.Region,
			CheckedAt: now,
			Source:    "probe",
		}
	}
	return out
}
