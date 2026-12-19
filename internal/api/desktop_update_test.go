package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/buildinfo"
)

const testManifestPublicURL = "https://raw.githubusercontent.com/Yang1999222/proxyctl/main/desktop/update-manifest.json"

func TestDesktopUpdateCheckHandler(t *testing.T) {
	goos, goarch := buildinfo.Platform()
	body := `{
	  "schema": 1,
	  "latest": {
	    "version": "9.9.9",
	    "published_at": "2026-12-12T08:00:00Z",
	    "release_page": "https://github.com/Yang1999222/proxyctl/releases/tag/desktop-v9.9.9",
	    "release_notes": "test",
	    "assets": [
	      {"name": "proxyctl.deb", "url": "https://github.com/example/asset.deb", "kind": "deb", "goos": "linux", "goarch": "amd64"},
	      {"name": "proxyctl-windows-amd64.zip", "url": "https://github.com/example/asset-win.zip", "kind": "zip", "goos": "windows", "goarch": "amd64"},
	      {"name": "proxyctl-darwin-arm64.zip", "url": "https://github.com/example/asset-mac.zip", "kind": "zip", "goos": "darwin", "goarch": "arm64"}
	    ]
	  }
	}`
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	t.Setenv("PROXYCTL_UPDATE_MANIFEST_URL", testManifestPublicURL)
	client := srv.Client()
	client.Transport = routeUpdateCheckRequestsToTestServer(client.Transport, srv.URL)
	desktopUpdateHTTPClient = client
	t.Cleanup(func() { desktopUpdateHTTPClient = nil })

	buildinfo.AppVersion = "0.1.0"
	t.Cleanup(func() { buildinfo.AppVersion = "0.0.0-dev" })

	s := NewInProcessServer()
	req := httptest.NewRequest(http.MethodPost, "/api/desktop/update-check", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var out desktopUpdateCheckResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.UpdateAvailable || out.LatestVersion != "9.9.9" || !out.ManualInstallOnly {
		t.Fatalf("response: %+v", out)
	}
	if len(out.Assets) != 1 {
		t.Fatalf("assets len=%d, want 1 for platform %s/%s: %+v", len(out.Assets), goos, goarch, out.Assets)
	}
	wantByGOOS := map[string]string{
		"linux":   "proxyctl.deb",
		"windows": "proxyctl-windows-amd64.zip",
	}
	wantName, ok := wantByGOOS[goos]
	if !ok {
		t.Fatalf("add expected asset name for test platform %s/%s", goos, goarch)
	}
	if out.Assets[0].Name != wantName {
		t.Fatalf("asset name=%q, want %q on %s/%s", out.Assets[0].Name, wantName, goos, goarch)
	}
}

func TestDesktopUpdateCheckHandlerNoAssetsForOtherPlatformsOnly(t *testing.T) {
	goos, _ := buildinfo.Platform()
	onlyOther := "linux"
	if goos == "linux" {
		onlyOther = "darwin"
	}
	body := `{
	  "schema": 1,
	  "latest": {
	    "version": "9.9.9",
	    "published_at": "2026-12-12T08:00:00Z",
	    "release_page": "https://example/releases",
	    "release_notes": "test",
	    "assets": [
	      {"name": "proxyctl-other.deb", "url": "https://github.com/example/other.deb", "kind": "deb", "goos": "` + onlyOther + `", "goarch": "amd64"}
	    ]
	  }
	}`
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	t.Setenv("PROXYCTL_UPDATE_MANIFEST_URL", testManifestPublicURL)
	client := srv.Client()
	client.Transport = routeUpdateCheckRequestsToTestServer(client.Transport, srv.URL)
	desktopUpdateHTTPClient = client
	t.Cleanup(func() { desktopUpdateHTTPClient = nil })

	buildinfo.AppVersion = "0.1.0"
	t.Cleanup(func() { buildinfo.AppVersion = "0.0.0-dev" })

	s := NewInProcessServer()
	req := httptest.NewRequest(http.MethodPost, "/api/desktop/update-check", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var out desktopUpdateCheckResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Assets) != 0 {
		t.Fatalf("assets=%+v, want empty when manifest has only %s assets on %s", out.Assets, onlyOther, goos)
	}
}

func TestDesktopAppInfoHandler(t *testing.T) {
	s := NewInProcessServer()
	req := httptest.NewRequest(http.MethodGet, "/api/desktop/app", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `"app_version"`) {
		t.Fatalf("%d %s", rec.Code, body)
	}
	for _, leak := range []string{"password", "passwd", "secret", "core.lock", `:\`, "/Users/", "/home/"} {
		if strings.Contains(strings.ToLower(body), strings.ToLower(leak)) {
			t.Fatalf("desktop app info leaked %q: %s", leak, body)
		}
	}
}

func TestDesktopSessionUpdateRemindersPatch(t *testing.T) {
	st := t.TempDir()
	t.Setenv("PROXYCTL_STATE", st)
	t.Setenv("PROXYCTL_HOME", t.TempDir())
	s := NewInProcessServer()
	req := httptest.NewRequest(http.MethodPatch, "/api/desktop/session", strings.NewReader(`{"update_reminders":true}`))
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"update_reminders":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func routeUpdateCheckRequestsToTestServer(inner http.RoundTripper, testServerURL string) http.RoundTripper {
	target, err := url.Parse(testServerURL)
	if err != nil {
		panic(err)
	}
	if inner == nil {
		inner = http.DefaultTransport
	}
	return updateCheckRoundTripper(func(req *http.Request) (*http.Response, error) {
		req2 := req.Clone(req.Context())
		u := *req.URL
		u.Scheme = target.Scheme
		u.Host = target.Host
		req2.URL = &u
		req2.Host = target.Host
		return inner.RoundTrip(req2)
	})
}

type updateCheckRoundTripper func(*http.Request) (*http.Response, error)

func (f updateCheckRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}