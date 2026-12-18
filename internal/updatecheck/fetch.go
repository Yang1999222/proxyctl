package updatecheck

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const maxManifestBytes = 64 << 10

// ResolveManifestURL returns the HTTPS manifest URL (fixed default or opt-in env override).
func ResolveManifestURL() (string, error) {
	raw := strings.TrimSpace(os.Getenv("PROXYCTL_UPDATE_MANIFEST_URL"))
	if raw == "" {
		raw = DefaultManifestURL
	}
	if err := validateHTTPSURL(raw, "PROXYCTL_UPDATE_MANIFEST_URL"); err != nil {
		return "", err
	}
	if err := rejectBlockedManifestURL(raw); err != nil {
		return "", err
	}
	return raw, nil
}

// Fetch downloads and parses the update manifest. HTTPS only; no proxy-specific credentials in responses.
func Fetch(ctx context.Context, manifestURL string, client *http.Client) (Manifest, error) {
	if err := validateHTTPSURL(manifestURL, "manifest_url"); err != nil {
		return Manifest{}, err
	}
	if err := rejectBlockedManifestURL(manifestURL); err != nil {
		return Manifest{}, err
	}
	client = wrapManifestHTTPClient(client)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return Manifest{}, err
	}
	req.Header.Set("User-Agent", "proxyctl-desktop-update-check/1")
	res, err := client.Do(req)
	if err != nil {
		return Manifest{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Manifest{}, fmt.Errorf("manifest HTTP %d", res.StatusCode)
	}
	ct := res.Header.Get("Content-Type")
	if ct != "" && !strings.Contains(ct, "json") && !strings.Contains(ct, "text/plain") {
		return Manifest{}, errors.New("unexpected manifest content-type")
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxManifestBytes))
	if err != nil {
		return Manifest{}, err
	}
	return ParseManifest(b)
}

// wrapManifestHTTPClient applies HTTPS + blocked-host checks on every redirect hop.
// Injected test clients are wrapped the same way (never bypass CheckRedirect).
func wrapManifestHTTPClient(base *http.Client) *http.Client {
	if base == nil {
		base = &http.Client{Timeout: 20 * time.Second}
	}
	c := *base
	prev := c.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if err := rejectBlockedManifestURL(req.URL.String()); err != nil {
			return err
		}
		if prev != nil {
			return prev(req, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return &c
}