package core

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestFetchConnectionsStripsInboundCredentials(t *testing.T) {
	const secretUser = "inbound-user-must-not-survive"
	const secretPass = "inbound-pass-must-not-survive"
	payload := `{
  "downloadTotal":1,"uploadTotal":2,"memory":0,
  "connections":[{
    "id":"c-secret",
    "upload":1,"download":2,
    "start":"2026-01-01T00:00:00Z",
    "username":"` + secretUser + `",
    "password":"` + secretPass + `",
    "metadata":{
      "host":"example.com",
      "network":"tcp",
      "inboundUser":"` + secretUser + `",
      "user":"` + secretUser + `"
    },
    "chains":["ROUTE"]
  }]
}`
	mux := http.NewServeMux()
	mux.HandleFunc("/connections", func(w http.ResponseWriter, r *http.Request) {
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
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, leak := range []string{secretUser, secretPass, "inboundUser", `"username"`, `"password"`} {
		if strings.Contains(body, leak) {
			t.Fatalf("security violation: connections snapshot leaked %q: %s", leak, body)
		}
	}
	if len(snap.Connections) != 1 || snap.Connections[0].Metadata.Host != "example.com" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
}
