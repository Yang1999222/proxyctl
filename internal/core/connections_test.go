package core

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestFetchConnections(t *testing.T) {
	const payload = `{"downloadTotal":10,"uploadTotal":5,"memory":0,"connections":[{"id":"c1","upload":1,"download":2,"start":"2026-01-01T00:00:00Z","metadata":{"host":"example.com","network":"tcp"},"chains":["ROUTE","hop0"]}]}`
	mux := http.NewServeMux()
	mux.HandleFunc("/connections/c1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/connections", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(payload))
	})
	srv := &http.Server{Handler: mux}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	go func() { _ = srv.Serve(ln) }()

	ctrl := loopbackController{addr: ln.Addr().String()}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	snap, err := FetchConnections(ctx, ctrl)
	if err != nil {
		t.Fatal(err)
	}
	if snap.DownloadTotal != 10 || len(snap.Connections) != 1 {
		t.Fatalf("snap=%+v", snap)
	}
	if snap.Connections[0].Metadata.Host != "example.com" {
		t.Fatalf("meta=%+v", snap.Connections[0].Metadata)
	}
	n, err := CloseAllConnections(ctx, ctrl)
	if err != nil || n != 1 {
		t.Fatalf("close all n=%d err=%v", n, err)
	}
}

func TestCloseConnectionsByChainPrefix(t *testing.T) {
	const payload = `{
  "downloadTotal":0,"uploadTotal":0,"memory":0,
  "connections":[
    {"id":"keep","chains":["PROF_other_0123456789ab","hop"],"metadata":{"host":"a.example"}},
    {"id":"cut-group","chains":["PROF_prof_0123456789ab","node"],"metadata":{"host":"b.example"}},
    {"id":"cut-relay","chains":["PROF_prof_0123456789ab_R0","node"],"metadata":{"host":"c.example"}},
    {"id":"no-chain","chains":[],"metadata":{"host":"d.example"}}
  ]
}`
	deleted := map[string]int{}
	mux := http.NewServeMux()
	mux.HandleFunc("/connections/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			http.NotFound(w, r)
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/connections/")
		deleted[id]++
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/connections", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(payload))
	})
	srv := &http.Server{Handler: mux}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	go func() { _ = srv.Serve(ln) }()

	ctrl := loopbackController{addr: ln.Addr().String()}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if _, err := CloseConnectionsByChainPrefix(ctx, ctrl, ""); err == nil {
		t.Fatal("empty prefix must fail")
	}

	n, err := CloseConnectionsByChainPrefix(ctx, ctrl, "PROF_prof_0123456789ab")
	if err != nil || n != 2 {
		t.Fatalf("n=%d err=%v deleted=%v", n, err, deleted)
	}
	if deleted["cut-group"] != 1 || deleted["cut-relay"] != 1 {
		t.Fatalf("deleted=%v", deleted)
	}
	if deleted["keep"] != 0 || deleted["no-chain"] != 0 {
		t.Fatalf("must not close other profiles: %v", deleted)
	}
}

func TestConnectionMatchesChainPrefix(t *testing.T) {
	c := Connection{Chains: []string{"PROF_abc_0123456789ab_R1", "node"}}
	if !ConnectionMatchesChainPrefix(c, "PROF_abc_0123456789ab") {
		t.Fatal("relay suffix should match prefix")
	}
	if ConnectionMatchesChainPrefix(c, "PROF_other") {
		t.Fatal("other prefix must not match")
	}
	if ConnectionMatchesChainPrefix(Connection{}, "PROF_x") {
		t.Fatal("empty chains")
	}
}