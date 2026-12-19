package unlockprobe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/exitgate"
)

const (
	MaxBodyBytes     = 64 << 10
	DefaultTimeout   = 15 * time.Second
	MaxTimeout       = 60 * time.Second
	probeUserAgent   = "proxyctl-unlock-probe/1"
	maxRedirects     = 3
	requiredLoopback = "127.0.0.1"
)

// FetchResult is a bounded HTTP response collected only through the local proxy.
type FetchResult struct {
	StatusCode int
	Body       []byte
	Latency    time.Duration
}

// Fetch performs GET rawURL strictly through an authenticated loopback proxy.
// It never uses environment proxy variables and never falls back to a direct client.
func Fetch(ctx context.Context, proxyURL, rawURL string, timeout time.Duration) (FetchResult, error) {
	if strings.TrimSpace(proxyURL) == "" {
		return FetchResult{}, errors.New("proxy URL is empty")
	}
	u, err := exitgate.ValidateProxyURL(proxyURL)
	if err != nil {
		return FetchResult{}, err
	}
	if u.Hostname() != requiredLoopback {
		return FetchResult{}, fmt.Errorf("proxy host must be %s", requiredLoopback)
	}
	target, err := url.Parse(rawURL)
	if err != nil || target.Scheme != "https" || target.Host == "" {
		return FetchResult{}, errors.New("probe url must be https")
	}
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if timeout > MaxTimeout {
		timeout = MaxTimeout
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	proxyForTransport := u
	if strings.EqualFold(u.Scheme, "socks5h") {
		cloned := *u
		cloned.Scheme = "socks5"
		proxyForTransport = &cloned
	}
	tr := &http.Transport{
		Proxy:             http.ProxyURL(proxyForTransport),
		DisableKeepAlives: true,
	}
	defer tr.CloseIdleConnections()
	if tr.Proxy == nil {
		return FetchResult{}, errors.New("proxy transport is required")
	}

	client := &http.Client{
		Transport: tr,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("too many redirects")
			}
			if req.URL == nil || req.URL.Scheme != "https" {
				return errors.New("redirect to disallowed scheme")
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return FetchResult{}, err
	}
	req.Header.Set("User-Agent", probeUserAgent)
	req.Header.Set("Accept", "text/html,application/json;q=0.9,*/*;q=0.8")

	start := time.Now()
	res, err := client.Do(req)
	latency := time.Since(start)
	if err != nil {
		return FetchResult{Latency: latency}, redactProxyError(err, proxyURL)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, MaxBodyBytes+1))
	if len(body) > MaxBodyBytes {
		body = body[:MaxBodyBytes]
	}
	return FetchResult{StatusCode: res.StatusCode, Body: body, Latency: latency}, nil
}

// ClientProxySet reports whether a constructed transport would send traffic
// through an explicit proxy. Used by reverse tests.
func ClientProxySet(proxyURL string) bool {
	u, err := exitgate.ValidateProxyURL(proxyURL)
	if err != nil {
		return false
	}
	proxyForTransport := u
	if strings.EqualFold(u.Scheme, "socks5h") {
		cloned := *u
		cloned.Scheme = "socks5"
		proxyForTransport = &cloned
	}
	tr := &http.Transport{Proxy: http.ProxyURL(proxyForTransport)}
	return tr.Proxy != nil
}

func redactProxyError(err error, proxyURL string) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	u, parseErr := url.Parse(proxyURL)
	if parseErr == nil && u.User != nil {
		if pass, ok := u.User.Password(); ok && pass != "" {
			msg = strings.ReplaceAll(msg, pass, "***")
		}
		if user := u.User.Username(); user != "" {
			msg = strings.ReplaceAll(msg, user, "***")
		}
		msg = strings.ReplaceAll(msg, proxyURL, "socks5h://***@"+u.Host)
	}
	return errors.New(msg)
}
