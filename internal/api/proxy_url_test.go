package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProxyURLGETMethodNotAllowedNoCredentials(t *testing.T) {
	srv := NewInProcessServer()
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/proxy-url", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "socks5") || strings.Contains(body, "proxy_url") {
		t.Fatalf("GET body must not contain credentials: %s", body)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control=%q want no-store", cc)
	}
}

func TestProxyURLPOSTRequiresExplicitRequest(t *testing.T) {
	srv := NewInProcessServer()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/proxy-url", nil)
	srv.mux.ServeHTTP(rec, req)
	if rec.Code == http.StatusMethodNotAllowed {
		t.Fatalf("POST should be routed, status=%d", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); rec.Code == http.StatusOK && cc != "no-store" {
		t.Fatalf("Cache-Control=%q want no-store on success", cc)
	}
}

func TestProfileProxyURLGETMethodNotAllowed(t *testing.T) {
	srv := NewInProcessServer()
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/profiles/p_test/proxy-url", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "proxy_url") {
		t.Fatal("GET must not return proxy_url field")
	}
}

func TestProxyURLServeModeStillRequiresAuth(t *testing.T) {
	sa := NewServeAuth("tok", "127.0.0.1:8765")
	h := sa.Wrap(NewInProcessServer().Handler())
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/proxy-url", strings.NewReader("{}"))
	req.Host = "127.0.0.1:8765"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("POST without token: status=%d", rec.Code)
	}
}