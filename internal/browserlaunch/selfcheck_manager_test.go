package browserlaunch

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

const selfCheckTestProfile = "prof_0123456789ab"

func newSelfCheckTestBridge(t *testing.T) *Bridge {
	t.Helper()
	b, err := NewBridge("127.0.0.1:9", "u", "p")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	b.SetVerifier(func(net.Conn) bool { return true })
	return b
}

func fakeRunning(m *Manager, profileID string, b *Bridge) *runningBrowser {
	inst := &runningBrowser{
		profileID: profileID,
		bridge:    b,
		startedAt: time.Now().UTC(),
		exited:    make(chan struct{}),
	}
	close(inst.exited)
	m.mu.Lock()
	m.instances[profileID] = inst
	m.mu.Unlock()
	return inst
}

func bridgeRoundTrip(t *testing.T, b *Bridge, raw, method string) (*http.Response, []byte) {
	t.Helper()
	c, err := net.DialTimeout("tcp", b.Addr(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(c, raw); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(c), &http.Request{Method: method})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return resp, body
}

// runSelfCheckFlow loads the self-check page with token and posts payload as the page would.
func runSelfCheckFlow(t *testing.T, b *Bridge, token, payload string) {
	t.Helper()
	resp, body := bridgeRoundTrip(t, b, "GET http://proxyctl.invalid/self-check?t="+token+" HTTP/1.1\r\n"+
		"Host: proxyctl.invalid\r\nSec-Fetch-Dest: document\r\nSec-Fetch-Mode: navigate\r\n\r\n", http.MethodGet)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("page status=%d", resp.StatusCode)
	}
	idx := bytes.Index(body, []byte("/report?n="))
	if idx < 0 {
		t.Fatalf("missing nonce: %s", body)
	}
	nonce := string(body[idx+len("/report?n="):])
	if i := strings.IndexAny(nonce, `"'&`); i >= 0 {
		nonce = nonce[:i]
	}
	resp, _ = bridgeRoundTrip(t, b, "POST http://proxyctl.invalid/report?n="+nonce+" HTTP/1.1\r\n"+
		"Host: proxyctl.invalid\r\nContent-Type: application/json\r\n"+
		"Content-Length: "+strconv.Itoa(len(payload))+"\r\n\r\n"+payload, http.MethodPost)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("report status=%d", resp.StatusCode)
	}
}

func TestSanitizeSelfCheckField(t *testing.T) {
	keep := []string{"Asia/Tokyo", "America/Argentina/Buenos_Aires", "Etc/GMT+8", "UTC", "en-US", "zh-Hans-CN"}
	for _, v := range keep {
		if got := sanitizeSelfCheckField("  " + v + " "); got != v {
			t.Fatalf("sanitize(%q)=%q", v, got)
		}
	}
	if got := sanitizeSelfCheckField("   "); got != "" {
		t.Fatalf("blank -> %q", got)
	}
	reject := []string{
		"203.0.113.77",
		"2001:db8::1",
		"password=hunter2",
		"<script>alert(1)</script>",
		"Asia/Tokyo\nAuthorization: Basic x",
		"`code`",
		strings.Repeat("A", maxSelfCheckFieldLen+1),
	}
	for _, v := range reject {
		if got := sanitizeSelfCheckField(v); got != SelfCheckInvalidValue {
			t.Fatalf("sanitize(%q)=%q want %q", v, got, SelfCheckInvalidValue)
		}
	}
}

func TestSelfCheckReportIsSanitizedOnRecord(t *testing.T) {
	b := newSelfCheckTestBridge(t)
	token, err := b.IssueSelfCheckToken(selfCheckTestProfile, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	runSelfCheckFlow(t, b, token, `{"timezone":"203.0.113.77","language":"password=SENTINEL"}`)
	rep := b.LastSelfCheckReport()
	if rep == nil {
		t.Fatal("expected report")
	}
	if rep.Timezone != SelfCheckInvalidValue || rep.Language != SelfCheckInvalidValue {
		t.Fatalf("unsanitized report: %+v", rep)
	}
}

func TestManagerLastSelfCheckNilWithoutRunOrReport(t *testing.T) {
	m := NewManager()
	if rep := m.LastSelfCheck(selfCheckTestProfile); rep != nil {
		t.Fatalf("not running must be nil, got %+v", rep)
	}
	b := newSelfCheckTestBridge(t)
	fakeRunning(m, selfCheckTestProfile, b)
	if rep := m.LastSelfCheck(selfCheckTestProfile); rep != nil {
		t.Fatalf("running without report must be nil, got %+v", rep)
	}
	if _, err := b.IssueSelfCheckToken(selfCheckTestProfile, time.Minute); err != nil {
		t.Fatal(err)
	}
	if rep := m.LastSelfCheck(selfCheckTestProfile); rep != nil {
		t.Fatalf("issued but unreported must be nil, got %+v", rep)
	}
}

func TestManagerLastSelfCheckReportsCurrentRun(t *testing.T) {
	m := NewManager()
	b := newSelfCheckTestBridge(t)
	fakeRunning(m, selfCheckTestProfile, b)
	token, err := b.IssueSelfCheckToken(selfCheckTestProfile, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	runSelfCheckFlow(t, b, token, `{"timezone":"Asia/Tokyo","language":"ja-JP"}`)
	rep := m.LastSelfCheck(selfCheckTestProfile)
	if rep == nil || rep.Timezone != "Asia/Tokyo" || rep.Language != "ja-JP" || rep.ReceivedAt.IsZero() {
		t.Fatalf("report=%+v", rep)
	}
	if other := m.LastSelfCheck("prof_ffffffffffff"); other != nil {
		t.Fatalf("other profile must not see report: %+v", other)
	}
}

func TestManagerLastSelfCheckRejectsForeignProfileReport(t *testing.T) {
	m := NewManager()
	b := newSelfCheckTestBridge(t)
	fakeRunning(m, selfCheckTestProfile, b)
	b.mu.Lock()
	b.selfCheckReport = &SelfCheckReport{Timezone: "UTC", Language: "en-US", ProfileID: "prof_ffffffffffff", ReceivedAt: time.Now().UTC()}
	b.mu.Unlock()
	if rep := m.LastSelfCheck(selfCheckTestProfile); rep != nil {
		t.Fatalf("foreign-profile report must be ignored, got %+v", rep)
	}
}

func TestManagerLastSelfCheckClearedOnStop(t *testing.T) {
	m := NewManager()
	b := newSelfCheckTestBridge(t)
	fakeRunning(m, selfCheckTestProfile, b)
	b.mu.Lock()
	b.selfCheckReport = &SelfCheckReport{Timezone: "UTC", Language: "en-US", ProfileID: selfCheckTestProfile, ReceivedAt: time.Now().UTC()}
	b.mu.Unlock()
	if m.LastSelfCheck(selfCheckTestProfile) == nil {
		t.Fatal("expected report before stop")
	}
	if _, err := m.Stop(selfCheckTestProfile); err != nil {
		t.Fatal(err)
	}
	if rep := m.LastSelfCheck(selfCheckTestProfile); rep != nil {
		t.Fatalf("report must be cleared after stop, got %+v", rep)
	}
	if rep := b.LastSelfCheckReport(); rep != nil {
		t.Fatalf("closed bridge must drop report, got %+v", rep)
	}
}

func TestManagerLastSelfCheckNilWhileStopping(t *testing.T) {
	m := NewManager()
	b := newSelfCheckTestBridge(t)
	inst := fakeRunning(m, selfCheckTestProfile, b)
	b.mu.Lock()
	b.selfCheckReport = &SelfCheckReport{Timezone: "UTC", ProfileID: selfCheckTestProfile, ReceivedAt: time.Now().UTC()}
	b.mu.Unlock()
	inst.stopping.Store(true)
	if rep := m.LastSelfCheck(selfCheckTestProfile); rep != nil {
		t.Fatalf("stopping instance must not expose report, got %+v", rep)
	}
}
