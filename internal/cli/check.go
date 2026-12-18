package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/compiler"
	"github.com/Yang1999222/proxyctl/internal/core"
)

func cmdCheck(args []string) error {
	fs := newFlagSet("check")
	urlStr := fs.String("url", "", "经本机 SOCKS 实际请求的 URL")
	if err := fs.Parse(args); err != nil {
		return err
	}
	e, err := openEnv()
	if err != nil {
		return err
	}
	s, err := loadStore(e)
	if err != nil {
		return err
	}
	ctrl := core.NewController(e.sock)
	st := core.Inspect(e.pid, ctrl)
	if !st.ControllerAlive {
		return fmt.Errorf("核心未运行")
	}
	if len(s.RouteHops) == 0 {
		return fmt.Errorf("空链路")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	hop, err := compiler.ExitProxyName(s)
	if err != nil {
		hop = compiler.ExitHopName(len(s.RouteHops))
	}
	path := fmt.Sprintf("/proxies/%s/delay?timeout=5000&url=https://www.gstatic.com/generate_204", url.PathEscape(hop))
	res, err := core.API(ctx, ctrl, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
	fmt.Printf("delay: HTTP %d %s\n", res.StatusCode, strings.TrimSpace(string(body)))
	if *urlStr != "" {
		code, err := fetchViaSOCKS(ctx, s.ProxyURLH(), *urlStr)
		if err != nil {
			return err
		}
		fmt.Printf("fetch %s -> HTTP %d\n", *urlStr, code)
	}
	return nil
}

func fetchViaSOCKS(ctx context.Context, proxyURL, raw string) (int, error) {
	u, err := url.Parse(proxyURL)
	if err != nil {
		return 0, err
	}
	client := &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			Proxy: http.ProxyURL(u),
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return 0, err
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, nil
}
