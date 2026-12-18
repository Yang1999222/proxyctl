package browserlaunch

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestIsSelfCheckHost(t *testing.T) {
	if !isSelfCheckHost("proxyctl.invalid") || !isSelfCheckHost("PROXYCTL.INVALID:80") {
		t.Fatal("expected host match")
	}
	if !isSelfCheckHost("prof.proxyctl.invalid") {
		t.Fatal("expected subdomain match")
	}
	if isSelfCheckHost("example.com") || isSelfCheckHost("proxyctl.invalid.evil") {
		t.Fatal("unexpected match")
	}
}

func TestSelfCheckAuthorizedPageAndReport(t *testing.T) {
	upstreamHits := atomic.Int32{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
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

	token, err := bridge.IssueSelfCheckToken("prof_0123456789ab", time.Minute)
	if err != nil || token == "" {
		t.Fatalf("token=%q err=%v", token, err)
	}

	// GET /self-check with token + top-level fetch metadata.
	c, err := net.DialTimeout("tcp", bridge.Addr(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	req := "GET http://proxyctl.invalid/self-check?t=" + token + " HTTP/1.1\r\n" +
		"Host: proxyctl.invalid\r\n" +
		"Sec-Fetch-Dest: document\r\n" +
		"Sec-Fetch-Mode: navigate\r\n\r\n"
	_, _ = io.WriteString(c, req)
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	_ = c.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	csp := resp.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "script-src 'unsafe-inline'") {
		t.Fatalf("csp=%q", csp)
	}
	if !bytes.Contains(body, []byte("/report?n=")) {
		t.Fatalf("html missing report nonce: %s", body)
	}
	if upstreamHits.Load() != 0 {
		t.Fatal("authorized self-check must not hit upstream")
	}

	// Extract nonce from HTML.
	idx := bytes.Index(body, []byte("/report?n="))
	rest := string(body[idx+len("/report?n="):])
	nonce := rest
	if i := strings.IndexAny(nonce, `"'&`); i >= 0 {
		nonce = nonce[:i]
	}
	if nonce == "" {
		t.Fatal("empty nonce")
	}

	// Token is one-time: replay must NOT be answered locally (forward upstream).
	c2, err := net.DialTimeout("tcp", bridge.Addr(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = c2.SetDeadline(time.Now().Add(5 * time.Second))
	_, _ = io.WriteString(c2, req)
	br2 := bufio.NewReader(c2)
	resp2, err := http.ReadResponse(br2, &http.Request{Method: http.MethodGet})
	_ = c2.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp2.StatusCode == http.StatusOK && strings.Contains(resp2.Header.Get("Content-Security-Policy"), "default-src") {
		t.Fatal("replay must not serve local self-check HTML")
	}
	if upstreamHits.Load() < 1 {
		t.Fatal("replay without valid token should forward upstream")
	}

	// POST /report with nonce.
	c3, err := net.DialTimeout("tcp", bridge.Addr(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = c3.SetDeadline(time.Now().Add(5 * time.Second))
	payload := `{"timezone":"Asia/Tokyo","language":"ja-JP"}`
	reportReq := "POST http://proxyctl.invalid/report?n=" + nonce + " HTTP/1.1\r\n" +
		"Host: proxyctl.invalid\r\n" +
		"Content-Type: application/json\r\n" +
		"Content-Length: " + strconv.Itoa(len(payload)) + "\r\n\r\n" + payload
	_, _ = io.WriteString(c3, reportReq)
	br3 := bufio.NewReader(c3)
	resp3, err := http.ReadResponse(br3, &http.Request{Method: http.MethodPost})
	_ = c3.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("report status=%d", resp3.StatusCode)
	}
	rep := bridge.LastSelfCheckReport()
	if rep == nil || rep.Timezone != "Asia/Tokyo" || rep.Language != "ja-JP" || rep.ProfileID != "prof_0123456789ab" {
		t.Fatalf("report=%+v", rep)
	}
}

func TestSelfCheckUnauthorizedForwardsUpstream(t *testing.T) {
	upstreamHits := atomic.Int32{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "upstream")
	}))
	defer upstream.Close()
	upURL, _ := url.Parse(upstream.URL)

	bridge, err := NewBridge(upURL.Host, "u", "p")
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close()
	bridge.SetVerifier(func(net.Conn) bool { return true })

	cases := []string{
		"GET http://proxyctl.invalid/self-check HTTP/1.1\r\nHost: proxyctl.invalid\r\n\r\n",
		"GET http://proxyctl.invalid/self-check?t=bad HTTP/1.1\r\nHost: proxyctl.invalid\r\n\r\n",
		"GET http://proxyctl.invalid/other HTTP/1.1\r\nHost: proxyctl.invalid\r\n\r\n",
		"GET http://proxyctl.invalid/self-check?t=x HTTP/1.1\r\nHost: proxyctl.invalid\r\nSec-Fetch-Dest: empty\r\nSec-Fetch-Mode: cors\r\n\r\n",
	}
	for _, raw := range cases {
		c, err := net.DialTimeout("tcp", bridge.Addr(), 3*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_ = c.SetDeadline(time.Now().Add(3 * time.Second))
		_, _ = io.WriteString(c, raw)
		br := bufio.NewReader(c)
		resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
		_ = c.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.Header.Get("Content-Security-Policy") != "" {
			t.Fatalf("unauthorized must not get local CSP response: %v", raw)
		}
	}
	if upstreamHits.Load() < int32(len(cases)) {
		t.Fatalf("upstream hits=%d want >= %d", upstreamHits.Load(), len(cases))
	}
}

func TestSelfCheckURLHelper(t *testing.T) {
	u := SelfCheckURL("abc")
	if u != "http://proxyctl.invalid/self-check?t=abc" {
		t.Fatalf("url=%q", u)
	}
}

func TestSelfCheckReportJSONRoundTrip(t *testing.T) {
	r := SelfCheckReport{Timezone: "UTC", Language: "en-US", ReceivedAt: time.Now().UTC()}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("password")) {
		t.Fatal("unexpected")
	}
}
