package updatecheck

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestResolveManifestURLRejectsBlockedHost(t *testing.T) {
	t.Setenv("PROXYCTL_UPDATE_MANIFEST_URL", "https://127.0.0.1/manifest.json")
	if _, err := ResolveManifestURL(); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("ResolveManifestURL() = %v, want blocked host error", err)
	}
}

func TestFetchBlockedManifestHostNoHTTPRequest(t *testing.T) {
	var hits atomic.Int32
	client := &http.Client{
		Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
			hits.Add(1)
			return nil, http.ErrNotSupported
		}),
	}
	_, err := Fetch(context.Background(), "https://127.0.0.1/blocked.json", client)
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("Fetch() = %v, want blocked host error", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("RoundTrip hits = %d, want 0 (fail-closed before network)", hits.Load())
	}
}

func TestFetchRedirectToBlockedHostRejected(t *testing.T) {
	var blockedHits atomic.Int32
	blocked := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		blockedHits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer blocked.Close()

	good := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, blocked.URL, http.StatusFound)
	}))
	defer good.Close()

	client := good.Client()
	client.Transport = routeManifestRequestsToTestServer(client.Transport, good.URL)
	manifestURL := "https://raw.githubusercontent.com/Yang1999222/proxyctl/main/desktop/update-manifest.json"

	_, err := Fetch(context.Background(), manifestURL, client)
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("Fetch() = %v, want blocked redirect error", err)
	}
	if blockedHits.Load() != 0 {
		t.Fatalf("blocked server hits = %d, want 0", blockedHits.Load())
	}
}

func TestFetchBlockedHostVariantsZeroHTTPRequests(t *testing.T) {
	variants := []string{
		"https://127.1/m.json",
		"https://2130706433/m.json",
		"https://0x7f000001/m.json",
		"https://[::1]/m.json",
		"https://[::ffff:127.0.0.1]/m.json",
		"https://localhost./m.json",
		"https://allowed@127.0.0.1/m.json",
	}
	for _, u := range variants {
		u := u
		t.Run(u, func(t *testing.T) {
			var hits atomic.Int32
			client := &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
				hits.Add(1)
				return nil, http.ErrNotSupported
			})}
			_, err := Fetch(context.Background(), u, client)
			if err == nil {
				t.Fatalf("Fetch() = nil, want rejection")
			}
			msg := strings.ToLower(err.Error())
			if !strings.Contains(msg, "not allowed") && !strings.Contains(msg, "credentials") {
				t.Fatalf("Fetch() = %v, want blocked host or credential rejection", err)
			}
			if hits.Load() != 0 {
				t.Fatalf("hits = %d, want 0", hits.Load())
			}
		})
	}
}

func TestFetchRedirectHTTPDowngradeRejected(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/manifest.json", http.StatusFound)
	}))
	defer srv.Close()
	client := srv.Client()
	client.Transport = routeManifestRequestsToTestServer(client.Transport, srv.URL)
	start := "https://raw.githubusercontent.com/Yang1999222/proxyctl/main/desktop/update-manifest.json"
	_, err := Fetch(context.Background(), start, client)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "https") {
		t.Fatalf("Fetch() = %v, want HTTPS redirect rejection", err)
	}
}

func TestWrapManifestHTTPClientChecksInjectedClientRedirects(t *testing.T) {
	var checkRedirectCalled atomic.Bool
	base := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			checkRedirectCalled.Store(true)
			return http.ErrUseLastResponse
		},
	}
	wrapped := wrapManifestHTTPClient(base)
	req, _ := http.NewRequest(http.MethodGet, "https://127.0.0.1/m.json", nil)
	err := wrapped.CheckRedirect(req, nil)
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("CheckRedirect = %v, want blocked before injected handler", err)
	}
	if checkRedirectCalled.Load() {
		t.Fatal("injected CheckRedirect ran before blocked-host rejection")
	}
}
