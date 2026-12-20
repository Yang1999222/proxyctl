package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"time"
)

// Controller abstracts the Mihomo external-controller transport.
type Controller interface {
	Dial(ctx context.Context) (net.Conn, error)
	BaseURL() string
}

type unixController struct {
	path string
}

func (c unixController) Dial(ctx context.Context) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", c.path)
}

func (c unixController) BaseURL() string { return "http://proxyctl.local" }

func isPipeControllerPath(path string) bool {
	p := strings.TrimSpace(path)
	return strings.HasPrefix(p, `\\.\pipe\`) || strings.HasPrefix(p, `\\?\pipe\`)
}

// NewController returns the platform controller.
func NewController(controllerPath string) Controller {
	if runtime.GOOS == "windows" || isPipeControllerPath(controllerPath) {
		return windowsPipeController{name: controllerPath}
	}
	return unixController{path: controllerPath}
}

// API performs an HTTP request against the external controller.
func API(ctx context.Context, c Controller, method, path string, body io.Reader) (*http.Response, error) {
	// Each call uses a short-lived Transport. Keep-alives would park the
	// controller socket in that discarded pool and leak handles, including
	// Windows named-pipe connections, until the Transport is garbage-collected.
	client := &http.Client{
		Transport: &http.Transport{
			DisableKeepAlives: true,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return c.Dial(ctx)
			},
		},
		Timeout: 5 * time.Second,
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL()+path, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return client.Do(req)
}

// Alive reports whether the controller answers /version.
func Alive(ctx context.Context, c Controller) bool {
	res, err := API(ctx, c, http.MethodGet, "/version", nil)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == 200
}

// Version returns the raw /version body.
func Version(ctx context.Context, c Controller) (string, error) {
	res, err := API(ctx, c, http.MethodGet, "/version", nil)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode != 200 {
		return "", fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return strings.TrimSpace(string(b)), nil
}

// ReloadYAML PUTs a full config document to /configs?force=true.
// Mihomo only accepts a JSON body {"payload": "<yaml>"}; raw YAML is rejected with 400.
func ReloadYAML(ctx context.Context, c Controller, yamlBytes []byte) error {
	body, err := json.Marshal(struct {
		Payload string `json:"payload"`
	}{Payload: string(yamlBytes)})
	if err != nil {
		return err
	}
	res, err := API(ctx, c, http.MethodPut, "/configs?force=true", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		return fmt.Errorf("热重载失败：HTTP %d %s", res.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}
