package importx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

const ClashMetaUA = "clash.meta"

// FetchOptions controls subscription download.
type FetchOptions struct {
	URL          string
	Direct       bool
	InsecureHTTP bool
	// ProxyURL, when set and Direct is false, is used as the HTTP proxy
	// (socks5h://user:pass@127.0.0.1:port from an applied route).
	ProxyURL string
	Timeout  time.Duration
	Client   *http.Client
}

// FetchSubscription downloads a remote YAML subscription.
// Default is via existing route. Never falls back to direct on failure.
func FetchSubscription(ctx context.Context, opt FetchOptions) ([]byte, string, error) {
	raw := strings.TrimSpace(opt.URL)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return nil, "", errors.New("订阅需要完整的 URL，且不支持 URL 内嵌用户名密码")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !opt.InsecureHTTP {
			return nil, "", errors.New("仅接受 https；若确需 http 请加 --insecure-http")
		}
	default:
		return nil, "", errors.New("订阅 URL 协议无效")
	}

	if !opt.Direct {
		if strings.TrimSpace(opt.ProxyURL) == "" {
			return nil, "", errors.New("订阅默认经现有链路抓取，但核心未运行或尚无链路；请先 apply+start，或显式加 --direct")
		}
	}

	timeout := opt.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	client := opt.Client
	if client == nil {
		transport := &http.Transport{}
		if !opt.Direct {
			proxyURL, err := url.Parse(opt.ProxyURL)
			if err != nil {
				return nil, "", fmt.Errorf("无效的本地代理 URL：%w", err)
			}
			transport.Proxy = http.ProxyURL(proxyURL)
		}
		client = &http.Client{Timeout: timeout, Transport: transport}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", ClashMetaUA)
	req.Header.Set("Accept", "text/plain, text/yaml, application/yaml, application/octet-stream, */*")

	res, err := client.Do(req)
	if err != nil {
		// Do not retry via direct. net/http errors include the request URL.
		return nil, "", fmt.Errorf("订阅下载失败：%s", store.RedactSecretURLs(err.Error()))
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, "", fmt.Errorf("订阅下载失败：HTTP %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, store.MaxImportBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(b) == 0 || len(b) > store.MaxImportBytes {
		return nil, "", errors.New("订阅内容为空或超过 10 MiB")
	}
	return b, subscriptionUsage(res.Header.Get("Subscription-Userinfo")), nil
}

func subscriptionUsage(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var parts []string
	for _, item := range strings.Split(raw, ";") {
		kv := strings.SplitN(strings.TrimSpace(item), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "upload", "download", "total", "expire":
			parts = append(parts, kv[0]+"="+kv[1])
		}
	}
	return strings.Join(parts, "; ")
}
