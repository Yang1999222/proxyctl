package probe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSampleThroughputMBpsDirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write(make([]byte, 64 * 1024))
	}))
	defer srv.Close()
	mb, n, err := SampleThroughputMBps(context.Background(), "", srv.URL, 64*1024)
	if err != nil {
		t.Fatal(err)
	}
	if n != 64*1024 || mb <= 0 {
		t.Fatalf("n=%d mb=%f", n, mb)
	}
}

func TestSampleThroughputInvalidProxy(t *testing.T) {
	_, _, err := SampleThroughputMBps(context.Background(), "://bad", "http://127.0.0.1", 1024)
	if err == nil {
		t.Fatal("expected error")
	}
}