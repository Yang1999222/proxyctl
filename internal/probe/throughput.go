package probe

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SampleThroughputMBps downloads via HTTP proxy and returns megabytes per second.
func SampleThroughputMBps(ctx context.Context, proxyURL, downloadURL string, maxBytes int64) (float64, int64, error) {
	if maxBytes < 1 {
		maxBytes = 512 << 10
	}
	tr := &http.Transport{}
	if strings.TrimSpace(proxyURL) != "" {
		u, err := url.Parse(proxyURL)
		if err != nil {
			return 0, 0, err
		}
		tr.Proxy = http.ProxyURL(u)
	}
	client := &http.Client{Transport: tr}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return 0, 0, err
	}
	start := time.Now()
	res, err := client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 400 {
		return 0, 0, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	n, err := io.Copy(io.Discard, io.LimitReader(res.Body, maxBytes))
	if err != nil {
		return 0, n, err
	}
	elapsed := time.Since(start)
	if elapsed < time.Millisecond {
		elapsed = time.Millisecond
	}
	mb := float64(n) / (1024 * 1024)
	secs := elapsed.Seconds()
	return mb / secs, n, nil
}