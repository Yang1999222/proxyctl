package browserlaunch

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestPrepareBrowserDirMergesAndHardensWebRTC(t *testing.T) {
	base := t.TempDir()
	browserDir := filepath.Join(base, "browser")
	defaultDir := filepath.Join(browserDir, "Default")
	if err := os.MkdirAll(defaultDir, 0o700); err != nil {
		t.Fatal(err)
	}

	existing := `{
  "profile": {
    "name": "ExistingUser"
  },
  "webrtc": {
    "custom_keep": true,
    "nonproxied_udp_enabled": true
  }
}`
	prefsPath := filepath.Join(defaultDir, "Preferences")
	if err := os.WriteFile(prefsPath, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := PrepareBrowserDir(browserDir, store.FingerprintSpec{Lang: "ja-JP"}); err != nil {
		t.Fatalf("PrepareBrowserDir failed: %v", err)
	}

	raw, err := os.ReadFile(prefsPath)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("invalid Preferences JSON: %v", err)
	}

	prof, ok := got["profile"].(map[string]any)
	if !ok || prof["name"] != "ExistingUser" {
		t.Fatalf("existing profile key lost: %+v", got["profile"])
	}

	webrtc, ok := got["webrtc"].(map[string]any)
	if !ok {
		t.Fatalf("missing webrtc section: %+v", got)
	}
	if webrtc["custom_keep"] != true {
		t.Fatalf("existing webrtc key lost: %+v", webrtc)
	}
	if webrtc["ip_handling_policy"] != "disable_non_proxied_udp" {
		t.Fatalf("ip_handling_policy = %v", webrtc["ip_handling_policy"])
	}
	if webrtc["multiple_routes_enabled"] != false {
		t.Fatalf("multiple_routes_enabled = %v", webrtc["multiple_routes_enabled"])
	}
	if webrtc["nonproxied_udp_enabled"] != false {
		t.Fatalf("nonproxied_udp_enabled = %v", webrtc["nonproxied_udp_enabled"])
	}
	intl, ok := got["intl"].(map[string]any)
	if !ok || intl["accept_languages"] != "ja-JP" {
		t.Fatalf("intl.accept_languages = %v, want ja-JP", got["intl"])
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(prefsPath)
		if err != nil {
			t.Fatal(err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Fatalf("Preferences perm = %o, want 0600", mode)
		}
	}
}

func TestBuildLaunchArgsNoCredentialLeak(t *testing.T) {
	p := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Name: "jp-shop",
		Port: 23456,
		Auth: store.Auth{
			Username: "pc_secretuser",
			Password: "SUPER_SECRET_PASSWORD_NEVER_IN_ARGV",
		},
		Fingerprint: store.FingerprintSpec{
			Lang:         "ja-JP",
			WindowWidth:  1440,
			WindowHeight: 900,
			UserAgent:    "CustomBrowser/1.0",
		},
	}

	browserDir := filepath.Join(t.TempDir(), "browser")
	args := BuildLaunchArgs(p, browserDir, "127.0.0.1:41234")
	joined := strings.Join(args, "\n")

	if strings.Contains(joined, p.Auth.Password) {
		t.Fatalf("security violation: password leaked in browser argv: %q", joined)
	}
	if strings.Contains(joined, p.Auth.Username) {
		t.Fatalf("security violation: username leaked in browser argv: %q", joined)
	}

	wantFlags := []string{
		"--user-data-dir=" + filepath.Clean(browserDir),
		"--proxy-server=http://127.0.0.1:41234",
		"--proxy-bypass-list=<-loopback>",
		"--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE 127.0.0.1",
		"--disable-quic",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
		"--disable-sync",
		"--webrtc-ip-handling-policy=disable_non_proxied_udp",
		"--force-webrtc-ip-handling-policy",
		"--lang=ja-JP",
		"--accept-lang=ja-JP",
		"--window-size=1440,900",
		"--user-agent=CustomBrowser/1.0",
	}
	argSet := make(map[string]bool, len(args))
	for _, a := range args {
		argSet[a] = true
	}
	for _, want := range wantFlags {
		if !argSet[want] {
			t.Errorf("missing required launch arg %q in %v", want, args)
		}
	}
}

func TestBridgeHTTPAuthInjection(t *testing.T) {
	const user = "pc_bridge_u"
	const pass = "pc_bridge_secret_p"
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))

	var seenAuth atomic.Value
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("Proxy-Authorization")
		seenAuth.Store(got)
		if got != wantAuth {
			http.Error(w, "proxy auth required", http.StatusProxyAuthRequired)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "bridged-http-ok")
	}))
	defer upstream.Close()

	upURL, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}

	bridge, err := NewBridge(upURL.Host, user, pass)
	if err != nil {
		t.Fatalf("NewBridge failed: %v", err)
	}
	defer bridge.Close()
	bridge.SetVerifier(func(net.Conn) bool { return true })

	bridgeURL, err := url.Parse("http://" + bridge.Addr())
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy:             http.ProxyURL(bridgeURL),
			DisableKeepAlives: true,
		},
	}

	req, err := http.NewRequest(http.MethodGet, "http://example.invalid/check", nil)
	if err != nil {
		t.Fatal(err)
	}
	// Verify client-supplied Proxy-Authorization is overwritten by bridge credentials.
	req.Header.Set("Proxy-Authorization", "BasicZmFrZQ==")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("HTTP request via bridge failed: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "bridged-http-ok" {
		t.Fatalf("unexpected response: status=%d body=%q", resp.StatusCode, string(body))
	}
	if got, _ := seenAuth.Load().(string); got != wantAuth {
		t.Fatalf("upstream saw Proxy-Authorization=%q, want %q", got, wantAuth)
	}
}

func TestBridgeConnectTunnelAuthInjection(t *testing.T) {
	const user = "pc_tunnel_u"
	const pass = "pc_tunnel_secret_p"
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	errCh := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			errCh <- err
			return
		}
		defer conn.Close()
		br := bufio.NewReader(conn)
		req, err := http.ReadRequest(br)
		if err != nil {
			errCh <- err
			return
		}
		if req.Method != http.MethodConnect || req.Host != "secure.example:443" {
			errCh <- errors.New("unexpected CONNECT request")
			return
		}
		if got := req.Header.Get("Proxy-Authorization"); got != wantAuth {
			_, _ = io.WriteString(conn, "HTTP/1.1 407 Proxy Authentication Required\r\n\r\n")
			errCh <- errors.New("bad Proxy-Authorization: " + got)
			return
		}
		_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
		buf := make([]byte, 11)
		if _, err := io.ReadFull(br, buf); err != nil {
			errCh <- err
			return
		}
		_, _ = conn.Write(buf)
		errCh <- nil
	}()

	bridge, err := NewBridge(ln.Addr().String(), user, pass)
	if err != nil {
		t.Fatalf("NewBridge failed: %v", err)
	}
	defer bridge.Close()
	bridge.SetVerifier(func(net.Conn) bool { return true })

	c, err := net.DialTimeout("tcp", bridge.Addr(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))

	_, err = io.WriteString(c, "CONNECT secure.example:443 HTTP/1.1\r\nHost: secure.example:443\r\n\r\n")
	if err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatalf("read CONNECT response failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("CONNECT status = %d, want 200", resp.StatusCode)
	}

	if _, err := io.WriteString(c, "ping-tunnel"); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 11)
	if _, err := io.ReadFull(br, reply); err != nil {
		t.Fatalf("tunnel read failed: %v", err)
	}
	if string(reply) != "ping-tunnel" {
		t.Fatalf("tunnel echo = %q, want ping-tunnel", string(reply))
	}
	if err := <-errCh; err != nil {
		t.Fatalf("upstream error: %v", err)
	}
}

func TestBridgeFailClosedReverseTests(t *testing.T) {
	if _, err := NewBridge("192.168.1.10:8080", "u", "p"); err == nil {
		t.Fatal("expected non-loopback upstream to be rejected")
	}
	if _, err := NewBridge("127.0.0.1:8080", "", "p"); err == nil {
		t.Fatal("expected empty username to be rejected")
	}
	if _, err := NewBridge("127.0.0.1:8080", "u", ""); err == nil {
		t.Fatal("expected empty password to be rejected")
	}

	var upstreamHits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()
	upURL, _ := url.Parse(upstream.URL)

	// Case 1: verifier returns false -> connection closed, zero upstream hits.
	b1, err := NewBridge(upURL.Host, "u", "p")
	if err != nil {
		t.Fatal(err)
	}
	defer b1.Close()
	b1.SetVerifier(func(net.Conn) bool { return false })

	c1, err := net.DialTimeout("tcp", b1.Addr(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = c1.SetDeadline(time.Now().Add(2 * time.Second))
	_, _ = io.WriteString(c1, "GET http://example.invalid/ HTTP/1.1\r\nHost: example.invalid\r\n\r\n")
	out1, _ := io.ReadAll(c1)
	_ = c1.Close()
	if len(out1) != 0 {
		t.Fatalf("expected fail-closed empty response, got %q", string(out1))
	}

	// Case 2: nil verifier -> fail-closed.
	b2, err := NewBridge(upURL.Host, "u", "p")
	if err != nil {
		t.Fatal(err)
	}
	defer b2.Close()
	b2.SetVerifier(nil)

	c2, err := net.DialTimeout("tcp", b2.Addr(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = c2.SetDeadline(time.Now().Add(2 * time.Second))
	_, _ = io.WriteString(c2, "CONNECT example.invalid:443 HTTP/1.1\r\nHost: example.invalid:443\r\n\r\n")
	out2, _ := io.ReadAll(c2)
	_ = c2.Close()
	if len(out2) != 0 {
		t.Fatalf("expected nil verifier to fail closed, got %q", string(out2))
	}

	if hits := upstreamHits.Load(); hits != 0 {
		t.Fatalf("upstream received %d hits despite rejected verifiers", hits)
	}
}

func TestParseTCPv4OwnerPID(t *testing.T) {
	// Build a synthetic MIB_TCPTABLE_OWNER_PID buffer with 2 rows:
	// Row 0: server side (127.0.0.1:41234 -> 127.0.0.1:52000, pid 1000)
	// Row 1: client side (127.0.0.1:52000 -> 127.0.0.1:41234, pid 4242)
	buf := make([]byte, 4+2*mibTCPRowOwnerPIDSize)
	binary.LittleEndian.PutUint32(buf[0:4], 2)

	writeRow := func(idx int, localIP, remoteIP [4]byte, localPort, remotePort uint16, pid uint32) {
		off := 4 + idx*mibTCPRowOwnerPIDSize
		binary.LittleEndian.PutUint32(buf[off:off+4], 5) // MIB_TCP_STATE_ESTAB
		copy(buf[off+4:off+8], localIP[:])
		binary.BigEndian.PutUint16(buf[off+8:off+10], localPort)
		copy(buf[off+12:off+16], remoteIP[:])
		binary.BigEndian.PutUint16(buf[off+16:off+18], remotePort)
		binary.LittleEndian.PutUint32(buf[off+20:off+24], pid)
	}

	loopback := [4]byte{127, 0, 0, 1}
	writeRow(0, loopback, loopback, 41234, 52000, 1000)
	writeRow(1, loopback, loopback, 52000, 41234, 4242)

	pid, ok := parseTCPv4OwnerPID(buf, 52000, 41234)
	if !ok || pid != 4242 {
		t.Fatalf("parseTCPv4OwnerPID = (%d, %v), want (4242, true)", pid, ok)
	}
	if _, ok := parseTCPv4OwnerPID(buf, 52001, 41234); ok {
		t.Fatal("expected miss for non-matching client port")
	}
	if _, ok := parseTCPv4OwnerPID([]byte{1, 2}, 52000, 41234); ok {
		t.Fatal("expected miss for truncated buffer")
	}
}

func TestResetProfileDataGuards(t *testing.T) {
	mgr := NewManager()
	root := t.TempDir()
	validID := "prof_0123456789ab"
	profDir := filepath.Join(root, validID)
	browserDir := filepath.Join(profDir, "browser")
	if err := os.MkdirAll(browserDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(browserDir, "cookie.db"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Reject path traversal / invalid IDs.
	for _, badID := range []string{"", "../escape", "prof_short", "prof_ZZZZZZZZZZZZ"} {
		if err := mgr.ResetProfileData(badID, filepath.Join(root, badID)); err == nil {
			t.Errorf("expected invalid profile ID %q to be rejected", badID)
		}
	}

	// Reject mismatched profile directory basename.
	if err := mgr.ResetProfileData(validID, filepath.Join(root, "other_dir")); err == nil {
		t.Fatal("expected mismatched profileDir basename to be rejected")
	}

	// Reject while running.
	mgr.mu.Lock()
	mgr.instances[validID] = &runningBrowser{profileID: validID}
	mgr.mu.Unlock()
	if err := mgr.ResetProfileData(validID, profDir); !errors.Is(err, ErrProfileRunning) {
		t.Fatalf("expected ErrProfileRunning, got %v", err)
	}
	mgr.mu.Lock()
	delete(mgr.instances, validID)
	mgr.mu.Unlock()

	// Succeed when stopped.
	if err := mgr.ResetProfileData(validID, profDir); err != nil {
		t.Fatalf("ResetProfileData failed: %v", err)
	}
	if _, err := os.Stat(browserDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected browserDir to be removed, stat err = %v", err)
	}
}

func TestManagerStopAllBoundedTimeoutWhenProcessUnresponsive(t *testing.T) {
	origTimeout := stopWaitTimeout
	stopWaitTimeout = 200 * time.Millisecond
	t.Cleanup(func() { stopWaitTimeout = origTimeout })

	mgr := NewManager()
	ids := []string{"prof_000000000001", "prof_000000000002", "prof_000000000003"}
	insts := make([]*runningBrowser, 0, len(ids))

	for _, id := range ids {
		b, err := NewBridge("127.0.0.1:18080", "u", "p")
		if err != nil {
			t.Fatal(err)
		}
		inst := &runningBrowser{
			profileID:   id,
			browserKind: "chrome",
			bridge:      b,
			exited:      make(chan struct{}), // never closed: simulates hung process
		}
		insts = append(insts, inst)
		mgr.mu.Lock()
		mgr.instances[id] = inst
		mgr.mu.Unlock()
	}
	t.Cleanup(func() {
		mgr.mu.Lock()
		for _, id := range ids {
			delete(mgr.instances, id)
		}
		mgr.mu.Unlock()
		for _, inst := range insts {
			_ = inst.bridge.Close()
		}
	})

	start := time.Now()
	mgr.StopAll()
	elapsed := time.Since(start)

	if elapsed < 180*time.Millisecond || elapsed >= 500*time.Millisecond {
		t.Fatalf("StopAll elapsed = %v, want concurrent bounded timeout near %v (<500ms)", elapsed, stopWaitTimeout)
	}

	for _, inst := range insts {
		if !inst.stopping.Load() {
			t.Errorf("expected stopping=true for %s", inst.profileID)
		}
		conn, err := net.DialTimeout("tcp", inst.bridge.Addr(), 150*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			t.Errorf("expected bridge %s closed for %s", inst.bridge.Addr(), inst.profileID)
		}
	}
}
