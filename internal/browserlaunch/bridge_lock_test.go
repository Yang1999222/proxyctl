package browserlaunch

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func TestBridgeLockedRejectsAndCloses(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var connectHits atomic.Int32
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				br := bufio.NewReader(c)
				req, err := http.ReadRequest(br)
				if err != nil {
					return
				}
				if req.Method != http.MethodConnect {
					return
				}
				connectHits.Add(1)
				_, _ = io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n")
				buf := make([]byte, 1)
				_, _ = br.Read(buf) // block until peer closes (Lock)
			}(conn)
		}
	}()

	bridge, err := NewBridge(ln.Addr().String(), "u", "p")
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	bridge.SetVerifier(func(net.Conn) bool { return true })

	c, err := net.DialTimeout("tcp", bridge.Addr(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	_, err = io.WriteString(c, "CONNECT secure.example:443 HTTP/1.1\r\nHost: secure.example:443\r\n\r\n")
	if err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatalf("CONNECT: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("CONNECT status=%d", resp.StatusCode)
	}
	if connectHits.Load() != 1 {
		t.Fatalf("upstream connects=%d", connectHits.Load())
	}

	bridge.Lock("country_drift")
	if !bridge.Locked() || bridge.LockReason() != "country_drift" {
		t.Fatalf("locked=%v reason=%q", bridge.Locked(), bridge.LockReason())
	}

	// Existing tunnel must die (peer closed by Lock).
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	one := make([]byte, 1)
	_, readErr := br.Read(one)
	_ = c.Close()
	if readErr == nil {
		t.Fatal("expected locked bridge to close active tunnel")
	}

	// New request gets 503 and must not hit upstream again.
	c2, err := net.DialTimeout("tcp", bridge.Addr(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	_ = c2.SetDeadline(time.Now().Add(3 * time.Second))
	_, _ = io.WriteString(c2, "CONNECT secure.example:443 HTTP/1.1\r\nHost: secure.example:443\r\n\r\n")
	br2 := bufio.NewReader(c2)
	resp2, err := http.ReadResponse(br2, &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatalf("locked CONNECT read: %v", err)
	}
	if resp2.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("locked status=%d want 503", resp2.StatusCode)
	}
	if connectHits.Load() != 1 {
		t.Fatalf("locked path must not dial upstream; hits=%d", connectHits.Load())
	}

	bridge.Unlock()
	if bridge.Locked() {
		t.Fatal("expected Unlock to clear lock")
	}

	c3, err := net.DialTimeout("tcp", bridge.Addr(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c3.Close()
	_ = c3.SetDeadline(time.Now().Add(3 * time.Second))
	_, _ = io.WriteString(c3, "CONNECT secure.example:443 HTTP/1.1\r\nHost: secure.example:443\r\n\r\n")
	br3 := bufio.NewReader(c3)
	resp3, err := http.ReadResponse(br3, &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatalf("unlocked CONNECT: %v", err)
	}
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("after Unlock status=%d want 200", resp3.StatusCode)
	}
	if connectHits.Load() != 2 {
		t.Fatalf("after Unlock upstream hits=%d want 2", connectHits.Load())
	}
}

func TestBridgeRejectsLoopbackCONNECT(t *testing.T) {
	var hits atomic.Int32
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			hits.Add(1)
			_ = c.Close()
		}
	}()

	bridge, err := NewBridge(ln.Addr().String(), "u", "p")
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	bridge.SetVerifier(func(net.Conn) bool { return true })

	for _, target := range []string{"127.0.0.1:9", "localhost:80", "[::1]:443", "0.0.0.0:1"} {
		c, err := net.DialTimeout("tcp", bridge.Addr(), 2*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_ = c.SetDeadline(time.Now().Add(2 * time.Second))
		_, _ = io.WriteString(c, "CONNECT "+target+" HTTP/1.1\r\nHost: "+target+"\r\n\r\n")
		br := bufio.NewReader(c)
		resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
		_ = c.Close()
		if err != nil {
			t.Fatalf("%s: %v", target, err)
		}
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s status=%d want 403", target, resp.StatusCode)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("loopback CONNECT must not reach upstream; hits=%d", hits.Load())
	}
}

func TestIsBlockedProxyTarget(t *testing.T) {
	blocked := []string{"127.0.0.1:443", "localhost:80", "[::1]:1", "0.0.0.0:9", "::", ""}
	for _, s := range blocked {
		if !isBlockedProxyTarget(s) {
			t.Fatalf("expected blocked: %q", s)
		}
	}
	allowed := []string{"example.com:443", "203.0.113.1:443", "[2001:db8::1]:443"}
	for _, s := range allowed {
		if isBlockedProxyTarget(s) {
			t.Fatalf("expected allowed: %q", s)
		}
	}
}

func TestManagerLockNoopWhenNotRunning(t *testing.T) {
	m := NewManager()
	if m.Lock("prof_0123456789ab", "x") {
		t.Fatal("Lock on missing instance should be false")
	}
	if m.Unlock("prof_0123456789ab") {
		t.Fatal("Unlock on missing instance should be false")
	}
	m.LockAll("system_suspend") // must not panic
}

func TestManagerLockAllLocksRunningBridge(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()

	bridge, err := NewBridge(ln.Addr().String(), "u", "p")
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	bridge.SetVerifier(func(net.Conn) bool { return true })

	m := NewManager()
	m.mu.Lock()
	m.instances["prof_0123456789ab"] = &runningBrowser{
		profileID: "prof_0123456789ab",
		bridge:    bridge,
		exited:    make(chan struct{}),
	}
	m.mu.Unlock()

	m.LockAll("system_suspend")
	if !bridge.Locked() || bridge.LockReason() != "system_suspend" {
		t.Fatalf("LockAll failed: locked=%v reason=%q", bridge.Locked(), bridge.LockReason())
	}
	if !m.Unlock("prof_0123456789ab") || bridge.Locked() {
		t.Fatal("Unlock should clear bridge lock")
	}

	// OnCircuitBreak with closeBrowser=false must lock but leave process slot.
	m.OnCircuitBreak("prof_0123456789ab", "country_drift", false)
	if !bridge.Locked() {
		t.Fatal("OnCircuitBreak should Lock")
	}
	m.mu.Lock()
	_, still := m.instances["prof_0123456789ab"]
	m.mu.Unlock()
	if !still {
		t.Fatal("closeBrowser=false must keep browser instance")
	}
}

func TestBridgeLockedHTTPAlso503(t *testing.T) {
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()
	upURL, _ := url.Parse(upstream.URL)

	bridge, err := NewBridge(upURL.Host, "u", "p")
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	bridge.SetVerifier(func(net.Conn) bool { return true })
	bridge.Lock("probe_unknown")

	bridgeURL, _ := url.Parse("http://" + bridge.Addr())
	client := &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			Proxy:             http.ProxyURL(bridgeURL),
			DisableKeepAlives: true,
		},
	}
	resp, err := client.Get("http://example.invalid/x")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if hits.Load() != 0 {
		t.Fatalf("upstream hits=%d", hits.Load())
	}
}
