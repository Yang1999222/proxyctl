package browserlaunch

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// SelfCheckHost is the RFC 6761 .invalid name used for in-bridge page self-check (P8.3b).
const SelfCheckHost = "proxyctl.invalid"

const (
	defaultSelfCheckTTL = 60 * time.Second
	selfCheckPath       = "/self-check"
	selfCheckReportPath = "/report"

	maxSelfCheckFieldLen = 64
	// SelfCheckInvalidValue replaces browser-reported fields that fail validation.
	SelfCheckInvalidValue = "[invalid]"
)

// SelfCheckReport is the browser-reported timezone/language snapshot.
type SelfCheckReport struct {
	Timezone   string    `json:"timezone"`
	Language   string    `json:"language"`
	ProfileID  string    `json:"profile_id,omitempty"`
	ReceivedAt time.Time `json:"received_at"`
}

type selfCheckGrant struct {
	token       string
	profileID   string
	expires     time.Time
	reportNonce string
	reportDone  bool
}

// IssueSelfCheckToken mints a one-time token bound to profileID (short TTL).
// The browser opens http://proxyctl.invalid/self-check?t=<token> via the bridge.
func (b *Bridge) IssueSelfCheckToken(profileID string, ttl time.Duration) (string, error) {
	if b == nil {
		return "", fmt.Errorf("bridge is nil")
	}
	if ttl <= 0 {
		ttl = defaultSelfCheckTTL
	}
	token, err := randomHex(16)
	if err != nil {
		return "", err
	}
	nonce, err := randomHex(16)
	if err != nil {
		return "", err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.selfCheck = &selfCheckGrant{
		token:       token,
		profileID:   strings.TrimSpace(profileID),
		expires:     time.Now().UTC().Add(ttl),
		reportNonce: nonce,
	}
	b.selfCheckReport = nil
	return token, nil
}

// LastSelfCheckReport returns the latest POST /report payload, if any.
func (b *Bridge) LastSelfCheckReport() *SelfCheckReport {
	if b == nil {
		return nil
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.selfCheckReport == nil {
		return nil
	}
	cp := *b.selfCheckReport
	return &cp
}

// ClearSelfCheck drops any pending grant and recorded report.
func (b *Bridge) ClearSelfCheck() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.selfCheck = nil
	b.selfCheckReport = nil
	b.mu.Unlock()
}

// sanitizeSelfCheckField keeps only short IANA-zone / BCP 47-shaped values so
// page-controlled input cannot smuggle arbitrary text into reports.
func sanitizeSelfCheckField(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if len(s) > maxSelfCheckFieldLen {
		return SelfCheckInvalidValue
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '_', r == '-', r == '+', r == '/':
		default:
			return SelfCheckInvalidValue
		}
	}
	return s
}

// SelfCheckURL builds the absolute URL the managed browser should open.
func SelfCheckURL(token string) string {
	return "http://" + SelfCheckHost + selfCheckPath + "?t=" + token
}

func isSelfCheckHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return false
	}
	if i := strings.Index(h, ":"); i >= 0 {
		h = h[:i]
	}
	h = strings.TrimPrefix(h, "[")
	h = strings.TrimSuffix(h, "]")
	if h == SelfCheckHost {
		return true
	}
	return strings.HasSuffix(h, "."+SelfCheckHost)
}

func isTopLevelNavigation(req *http.Request) bool {
	dest := strings.ToLower(strings.TrimSpace(req.Header.Get("Sec-Fetch-Dest")))
	mode := strings.ToLower(strings.TrimSpace(req.Header.Get("Sec-Fetch-Mode")))
	if dest == "" && mode == "" {
		// No Fetch Metadata — allow token gate alone (tests / older Chromium).
		return true
	}
	return dest == "document" || mode == "navigate"
}

// trySelfCheck handles authorized proxyctl.invalid requests locally.
// Returns true when the request was fully answered locally.
// Unauthorized proxyctl.invalid traffic must return false so the bridge forwards upstream.
func (b *Bridge) trySelfCheck(client net.Conn, req *http.Request) bool {
	if b == nil || req == nil || req.URL == nil {
		return false
	}
	path := req.URL.Path
	if path == "" {
		path = "/"
	}

	switch {
	case req.Method == http.MethodGet && path == selfCheckPath:
		return b.serveSelfCheckPage(client, req)
	case req.Method == http.MethodPost && path == selfCheckReportPath:
		return b.serveSelfCheckReport(client, req)
	default:
		return false
	}
}

func (b *Bridge) serveSelfCheckPage(client net.Conn, req *http.Request) bool {
	if !isTopLevelNavigation(req) {
		return false
	}
	token := strings.TrimSpace(req.URL.Query().Get("t"))
	if token == "" {
		return false
	}

	b.mu.Lock()
	g := b.selfCheck
	if g == nil || g.token == "" || token != g.token || time.Now().UTC().After(g.expires) {
		b.mu.Unlock()
		return false // forward upstream — no local fail fingerprint
	}
	// Consume page token; keep reportNonce for one POST /report.
	reportNonce := g.reportNonce
	profileID := g.profileID
	g.token = ""
	b.mu.Unlock()

	html := selfCheckHTML(reportNonce)
	var sb strings.Builder
	sb.WriteString("HTTP/1.1 200 OK\r\n")
	sb.WriteString("Content-Type: text/html; charset=utf-8\r\n")
	sb.WriteString("Cache-Control: no-store\r\n")
	sb.WriteString("Content-Security-Policy: default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'\r\n")
	sb.WriteString(fmt.Sprintf("Content-Length: %d\r\n", len(html)))
	sb.WriteString("Connection: close\r\n\r\n")
	sb.WriteString(html)
	_, _ = io.WriteString(client, sb.String())
	_ = profileID
	return true
}

func (b *Bridge) serveSelfCheckReport(client net.Conn, req *http.Request) bool {
	nonce := strings.TrimSpace(req.URL.Query().Get("n"))
	if nonce == "" {
		nonce = strings.TrimSpace(req.Header.Get("X-Proxyctl-Self-Check"))
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, 4096))
	if err != nil {
		body = nil
	}

	b.mu.Lock()
	g := b.selfCheck
	if g == nil || g.reportNonce == "" || nonce == "" || nonce != g.reportNonce || g.reportDone {
		b.mu.Unlock()
		return false
	}
	var payload struct {
		Timezone string `json:"timezone"`
		Language string `json:"language"`
	}
	_ = json.Unmarshal(body, &payload)
	report := &SelfCheckReport{
		Timezone:   sanitizeSelfCheckField(payload.Timezone),
		Language:   sanitizeSelfCheckField(payload.Language),
		ProfileID:  g.profileID,
		ReceivedAt: time.Now().UTC(),
	}
	g.reportDone = true
	g.reportNonce = ""
	b.selfCheckReport = report
	b.mu.Unlock()

	resp := []byte(`{"ok":true}`)
	var sb strings.Builder
	sb.WriteString("HTTP/1.1 200 OK\r\n")
	sb.WriteString("Content-Type: application/json\r\n")
	sb.WriteString("Cache-Control: no-store\r\n")
	sb.WriteString(fmt.Sprintf("Content-Length: %d\r\n", len(resp)))
	sb.WriteString("Connection: close\r\n\r\n")
	sb.Write(resp)
	_, _ = io.WriteString(client, sb.String())
	return true
}

func selfCheckHTML(reportNonce string) string {
	// Strict CSP + inline-only script; no external resources (P8-DESIGN §8.2).
	return `<!DOCTYPE html><html><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; connect-src 'self'">
<title>proxyctl self-check</title></head><body>
<script>
(function(){
  var tz = "";
  try { tz = Intl.DateTimeFormat().resolvedOptions().timeZone || ""; } catch (e) {}
  var lang = (navigator.language || "").toString();
  var body = JSON.stringify({timezone: tz, language: lang});
  fetch("/report?n=` + reportNonce + `", {
    method: "POST",
    headers: {"Content-Type": "application/json", "X-Proxyctl-Self-Check": "` + reportNonce + `"},
    body: body,
    credentials: "omit",
    cache: "no-store"
  }).catch(function(){});
})();
</script>
</body></html>`
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
