package importx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFetchRequiresDirectOrProxy(t *testing.T) {
	_, _, err := FetchSubscription(context.Background(), FetchOptions{
		URL: "https://example.com/sub", Direct: false, ProxyURL: "",
	})
	if err == nil {
		t.Fatal("expected error without route or --direct")
	}
}

func TestFetchDirectNoFallback(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(500)
	}))
	defer srv.Close()

	_, _, err := FetchSubscription(context.Background(), FetchOptions{
		URL: srv.URL, Direct: true, InsecureHTTP: true, Timeout: 2 * time.Second,
	})
	if err == nil {
		t.Fatal("expected HTTP 500 error")
	}
	if hits != 1 {
		t.Fatalf("hits=%d want 1 (no retry)", hits)
	}
}

func TestFetchErrorDoesNotEchoSubscriptionURL(t *testing.T) {
	const secret = "fetch-token-must-not-appear"
	_, _, err := FetchSubscription(context.Background(), FetchOptions{
		URL: "https://127.0.0.1:1/subscribe?token=" + secret, Direct: true, Timeout: 2 * time.Second,
	})
	if err == nil {
		t.Fatal("expected fetch error")
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "https://127.0.0.1:1") {
		t.Fatalf("fetch error leaked subscription URL: %v", err)
	}
}
