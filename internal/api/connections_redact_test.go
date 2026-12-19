package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
	"github.com/Yang1999222/proxyctl/internal/testsandbox"
)

func TestConnectionsAPIOmitsFullAddressesAndProcessPaths(t *testing.T) {
	cfgRoot, stateRoot, _ := testsandbox.Setenv(t)
	if err := paths.EnsureDirs(cfgRoot, stateRoot); err != nil {
		t.Fatal(err)
	}
	st := store.Store{
		Version: store.Version, Revision: 1, Port: store.DefaultPort,
		Auth: store.Auth{Username: "local-user", Password: "local-pass"},
	}
	if err := st.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), 0); err != nil {
		t.Fatal(err)
	}

	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	const fullDest = "203.0.113.88"
	const fullSrc = "198.51.100.9"
	const processPath = "/opt/secret-client/bin/app"
	ln := listenFakeController(t, e.sock)
	mux := http.NewServeMux()
	mux.HandleFunc("/version", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"test"}`))
	})
	mux.HandleFunc("/connections", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
  "downloadTotal":1,"uploadTotal":1,"memory":0,
  "connections":[{
    "id":"c-redact","upload":1,"download":1,"start":"2026-01-01T00:00:00Z",
    "username":"inbound-user-must-not-leak","password":"inbound-pass-must-not-leak",
    "metadata":{
      "host":"` + fullDest + `",
      "network":"udp",
      "destinationIP":"` + fullDest + `",
      "sourceIP":"` + fullSrc + `",
      "destinationPort":"53",
      "processPath":"` + processPath + `",
      "inboundUser":"inbound-user-must-not-leak"
    },
    "chains":["ROUTE"],
    "rule":"Match",
    "rulePayload":""
  }]
}`))
	})
	srvHTTP := &http.Server{Handler: mux}
	go func() { _ = srvHTTP.Serve(ln) }()
	t.Cleanup(func() { _ = srvHTTP.Close() })

	deadline := time.Now().Add(2 * time.Second)
	for {
		recReady := httptest.NewRecorder()
		NewInProcessServer().mux.ServeHTTP(recReady, httptest.NewRequest(http.MethodGet, "/api/status", nil))
		if recReady.Code == http.StatusOK && strings.Contains(recReady.Body.String(), `"controller_alive":true`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("fake controller did not become ready: %s", recReady.Body.String())
		}
		time.Sleep(20 * time.Millisecond)
	}

	rec := httptest.NewRecorder()
	NewInProcessServer().mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/connections", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("connections status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, leak := range []string{
		fullDest, fullSrc, processPath, "secret-client",
		"inbound-user-must-not-leak", "inbound-pass-must-not-leak",
		`"destinationIP"`, `"sourceIP"`, `"processPath"`, `"username"`, `"password"`,
	} {
		if strings.Contains(body, leak) {
			t.Fatalf("security violation: GET /api/connections leaked %q: %s", leak, body)
		}
	}
	if !strings.Contains(body, "203.0.113.0/24") {
		t.Fatalf("expected masked host in payload: %s", body)
	}
	if !strings.Contains(body, `"network":"udp"`) {
		t.Fatalf("expected transport field in payload: %s", body)
	}
}
