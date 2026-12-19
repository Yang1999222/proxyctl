package unlockprobe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestFetchRejectsEmptyProxy(t *testing.T) {
	_, err := Fetch(context.Background(), "", "https://example.invalid/", time.Second)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestFetchRejectsUnauthenticatedProxy(t *testing.T) {
	_, err := Fetch(context.Background(), "socks5h://127.0.0.1:17890", "https://example.invalid/", time.Second)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestFetchRejectsNonLoopbackProxy(t *testing.T) {
	_, err := Fetch(context.Background(), "socks5h://u:p@8.8.8.8:1080", "https://example.invalid/", time.Second)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestFetchNeverUsesDirectWhenProxyDown(t *testing.T) {
	hits := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(200)
		_, _ = w.Write([]byte("Watch Now"))
	}))
	t.Cleanup(srv.Close)

	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("ALL_PROXY", "socks5://127.0.0.1:1")
	t.Cleanup(func() {
		_ = os.Unsetenv("HTTP_PROXY")
		_ = os.Unsetenv("HTTPS_PROXY")
		_ = os.Unsetenv("ALL_PROXY")
	})

	_, err := Fetch(context.Background(), "socks5h://u:secretpass@127.0.0.1:1", srv.URL, 800*time.Millisecond)
	if err == nil {
		t.Fatal("proxy down must fail closed")
	}
	if hits != 0 {
		t.Fatalf("direct or env-proxy leak: target hits=%d", hits)
	}
	if strings.Contains(err.Error(), "secretpass") {
		t.Fatalf("error leaked proxy password: %v", err)
	}
}

func TestClientProxySet(t *testing.T) {
	if !ClientProxySet("socks5h://u:p@127.0.0.1:17890") {
		t.Fatal("expected explicit proxy")
	}
	if ClientProxySet("") {
		t.Fatal("empty proxy must not count as set")
	}
}

func TestResolveTargetsDefaultAndUnknown(t *testing.T) {
	got, err := ResolveTargets(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Key != "netflix" || !strings.HasPrefix(got[0].URL, "https://") {
		t.Fatalf("got=%+v", got)
	}
	if _, err := ResolveTargets([]string{"hulu"}, nil); err == nil {
		t.Fatal("expected unknown target")
	}
	if _, err := ResolveTargets([]string{"custom:lab"}, nil); err == nil {
		t.Fatal("custom without url must fail")
	}
}
