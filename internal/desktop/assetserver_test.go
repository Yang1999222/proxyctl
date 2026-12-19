package desktop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Yang1999222/proxyctl/internal/api"
)

func TestInProcessAPINoServeToken(t *testing.T) {
	srv := api.NewInProcessServer()
	h := srv.Handler()

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Loopback serve would reject missing token when auth is enabled.
	loop := api.NewServer("127.0.0.1:8765")
	loop.EnableServeAuth("secret")
	req2 := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req2.Host = "127.0.0.1:8765"
	rec2 := httptest.NewRecorder()
	loop.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("loopback serve without token: status=%d want 401", rec2.Code)
	}
}

func TestAssetServerOptionsRoutesAPIViaHandler(t *testing.T) {
	assets := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html>ok</html>")},
	}
	opts := AssetServerOptions(context.Background(), assets)
	if opts.Handler == nil {
		t.Fatal("expected handler")
	}

	apiReq := httptest.NewRequest(http.MethodPost, "/api/init", nil)
	apiRec := httptest.NewRecorder()
	opts.Handler.ServeHTTP(apiRec, apiReq)
	if apiRec.Code == http.StatusNotFound {
		t.Fatalf("api handler not wired: status=%d", apiRec.Code)
	}

	uiReq := httptest.NewRequest(http.MethodGet, "/overview", nil)
	uiRec := httptest.NewRecorder()
	opts.Handler.ServeHTTP(uiRec, uiReq)
	if uiRec.Code != http.StatusOK {
		t.Fatalf("spa fallback: status=%d", uiRec.Code)
	}
}

func TestNewAPIServerStartsExitSupervisor(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PROXYCTL_HOME", filepath.Join(dir, "config"))
	t.Setenv("PROXYCTL_STATE", filepath.Join(dir, "state"))
	t.Setenv("PROXYCTL_DATA", filepath.Join(dir, "data"))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := NewAPIServer(ctx)
	if !srv.ExitSupervisorRunning() {
		t.Fatal("desktop API server must start the P8 exit Supervisor")
	}
	srv.Shutdown()
	if srv.ExitSupervisorRunning() {
		t.Fatal("Shutdown must stop the exit Supervisor")
	}
}

func TestAssetServerOptionsForUsesProvidedServer(t *testing.T) {
	assets := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html>ok</html>")},
	}
	srv := api.NewInProcessServer()
	opts := AssetServerOptionsFor(srv, assets)
	if opts.Handler == nil {
		t.Fatal("expected handler")
	}

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	opts.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Retained server handle remains directly shut-down-able.
	srv.Shutdown()
}