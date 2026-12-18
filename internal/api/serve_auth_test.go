package api

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestServeAuthOriginUsesBoundPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, boundPort, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	sa := NewServeAuth("secret-token", "127.0.0.1:0")
	sa.applyBoundListener(ln)
	if sa.servePort != boundPort {
		t.Fatalf("servePort=%q want %q", sa.servePort, boundPort)
	}
	h := sa.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.Host = net.JoinHostPort("127.0.0.1", boundPort)
	req.Header.Set("Origin", "http://127.0.0.1:9999")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("wrong origin port: status=%d", rec.Code)
	}
}

func TestValidLoopbackOrigin(t *testing.T) {
	if !validLoopbackOrigin("", "8765") {
		t.Fatal("empty origin")
	}
	if !validLoopbackOrigin("http://127.0.0.1:8765", "8765") {
		t.Fatal("127.0.0.1 matching port")
	}
	if validLoopbackOrigin("http://127.0.0.1:5173", "8765") {
		t.Fatal("wrong port must reject")
	}
	if validLoopbackOrigin("http://127.0.0.1", "8765") {
		t.Fatal("origin without port must reject when serve port set")
	}
	if validLoopbackOrigin("http://evil.example:8765", "8765") {
		t.Fatal("external origin")
	}
}

func TestServeAuthBootstrapCookieSecFetchSite(t *testing.T) {
	sa := NewServeAuth("secret-token", "127.0.0.1:8765")
	h := sa.withBootstrapCookie(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "127.0.0.1:8765"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("missing Sec-Fetch-Site must not set bootstrap cookie")
	}

	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.Host = "127.0.0.1:8765"
	req2.Header.Set("Sec-Fetch-Site", "cross-site")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if len(rec2.Result().Cookies()) != 0 {
		t.Fatal("cross-site must not set bootstrap cookie")
	}

	req3 := httptest.NewRequest(http.MethodGet, "/", nil)
	req3.Host = "127.0.0.1:8765"
	req3.Header.Set("Sec-Fetch-Site", "same-origin")
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if len(rec3.Result().Cookies()) == 0 {
		t.Fatal("same-origin should set bootstrap cookie")
	}

	req4 := httptest.NewRequest(http.MethodGet, "/", nil)
	req4.Host = "127.0.0.1:8765"
	req4.Header.Set("Sec-Fetch-Site", "none")
	req4.Header.Set("Sec-Fetch-Mode", "navigate")
	req4.Header.Set("Sec-Fetch-Dest", "document")
	rec4 := httptest.NewRecorder()
	h.ServeHTTP(rec4, req4)
	if len(rec4.Result().Cookies()) == 0 {
		t.Fatal("none + navigate document should set bootstrap cookie")
	}

	req5 := httptest.NewRequest(http.MethodGet, "/", nil)
	req5.Host = "127.0.0.1:8765"
	req5.Header.Set("Sec-Fetch-Site", "same-site")
	rec5 := httptest.NewRecorder()
	h.ServeHTTP(rec5, req5)
	if len(rec5.Result().Cookies()) != 0 {
		t.Fatal("same-site must not set bootstrap cookie")
	}

	req6 := httptest.NewRequest(http.MethodGet, "/", nil)
	req6.Host = "127.0.0.1:8765"
	req6.Header.Set("Sec-Fetch-Site", "none")
	req6.Header.Set("Sec-Fetch-Mode", "cors")
	req6.Header.Set("Sec-Fetch-Dest", "empty")
	rec6 := httptest.NewRecorder()
	h.ServeHTTP(rec6, req6)
	if len(rec6.Result().Cookies()) != 0 {
		t.Fatal("none without navigate document must not set bootstrap cookie")
	}
}

func TestServeAuthRejectsBadHostAndOrigin(t *testing.T) {
	sa := NewServeAuth("secret-token", "127.0.0.1:8765")
	h := sa.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.Host = "evil.test:8765"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("host: status=%d", rec.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req2.Host = "127.0.0.1:8765"
	req2.Header.Set("Origin", "http://evil.test")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("origin: status=%d", rec2.Code)
	}

	req3 := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req3.Host = "127.0.0.1:8765"
	req3.Header.Set("Origin", "http://127.0.0.1:9999")
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusForbidden {
		t.Fatalf("origin wrong port: status=%d", rec3.Code)
	}
}

func TestServeAuthAPIRequiresToken(t *testing.T) {
	sa := NewServeAuth("secret-token", "127.0.0.1:8765")
	h := sa.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.Host = "127.0.0.1:8765"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token: status=%d", rec.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req2.Host = "127.0.0.1:8765"
	req2.Header.Set("Authorization", "Bearer secret-token")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("bearer: status=%d body=%s", rec2.Code, rec2.Body.String())
	}

	req3 := httptest.NewRequest(http.MethodGet, "/", nil)
	req3.Host = "127.0.0.1:8765"
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("static path: status=%d", rec3.Code)
	}
}