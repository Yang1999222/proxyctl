package updatecheck

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestParseManifestRejectsHTTPAsset(t *testing.T) {
	body := `{
	  "schema": 1,
	  "latest": {
	    "version": "0.2.0",
	    "published_at": "2026-01-01T00:00:00Z",
	    "release_page": "https://example.com/r",
	    "assets": [{"name": "x", "url": "http://evil/x.deb", "kind": "deb", "goos": "linux", "goarch": "amd64"}]
	  }
	}`
	_, err := ParseManifest([]byte(body))
	if err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("want https reject, got %v", err)
	}
}

func TestNewerVersions(t *testing.T) {
	if !Newer("0.2.0", "0.1.0") || Newer("0.1.0", "0.1.0") || Newer("0.1.0", "0.2.0") {
		t.Fatal("semver compare")
	}
	if !Newer("v1.0.1", "v1.0.0") {
		t.Fatal("v prefix")
	}
}

func TestFetchManifestHTTPSOnly(t *testing.T) {
	_, err := Fetch(context.Background(), "http://example.com/m.json", nil)
	if err == nil {
		t.Fatal("expected reject http manifest URL")
	}
}

func TestFetchManifestRoundTrip(t *testing.T) {
	body := `{
	  "schema": 1,
	  "latest": {
	    "version": "0.2.0",
	    "published_at": "2026-12-12T08:00:00Z",
	    "release_page": "https://github.com/Yang1999222/proxyctl/releases/tag/desktop-v0.2.0",
	    "assets": [
	      {"name": "proxyctl_0.2.0_amd64.deb", "url": "https://github.com/Yang1999222/proxyctl/releases/download/desktop-v0.2.0/proxyctl.deb", "kind": "deb", "goos": "linux", "goarch": "amd64"}
	    ]
	  }
	}`
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	client := srv.Client()
	client.Transport = routeManifestRequestsToTestServer(client.Transport, srv.URL)
	manifestURL := "https://raw.githubusercontent.com/Yang1999222/proxyctl/main/desktop/update-manifest.json"
	m, err := Fetch(context.Background(), manifestURL, client)
	if err != nil {
		t.Fatal(err)
	}
	if m.Latest.Version != "0.2.0" {
		t.Fatalf("version %q", m.Latest.Version)
	}
	assets := FilterAssets(m.Latest.Assets, "linux", "amd64")
	if len(assets) != 1 {
		t.Fatalf("assets %d", len(assets))
	}
}

func TestResolveManifestURLEnvMustBeHTTPS(t *testing.T) {
	t.Setenv("PROXYCTL_UPDATE_MANIFEST_URL", "http://bad")
	if _, err := ResolveManifestURL(); err == nil {
		t.Fatal("expected https requirement")
	}
	t.Setenv("PROXYCTL_UPDATE_MANIFEST_URL", "")
	u, err := ResolveManifestURL()
	if err != nil || u != DefaultManifestURL {
		t.Fatalf("%q err=%v", u, err)
	}
}

// routeManifestRequestsToTestServer keeps the manifest URL on a non-blocked public host
// while dialing the httptest TLS server (loopback hosts are blocked in production).
func routeManifestRequestsToTestServer(inner http.RoundTripper, testServerURL string) http.RoundTripper {
	target, err := url.Parse(testServerURL)
	if err != nil {
		panic(err)
	}
	if inner == nil {
		inner = http.DefaultTransport
	}
	return roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		req2 := req.Clone(req.Context())
		u := *req.URL
		u.Scheme = target.Scheme
		u.Host = target.Host
		req2.URL = &u
		req2.Host = target.Host
		return inner.RoundTrip(req2)
	})
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}