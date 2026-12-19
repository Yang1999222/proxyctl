package api

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/browserlaunch"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/probe"
	"github.com/Yang1999222/proxyctl/internal/store"
)

const auditFakeMappedIP = "198.51.100.77"

func fakeSTUNResponse(ip string) []byte {
	b := make([]byte, 32)
	binary.BigEndian.PutUint16(b[0:2], 0x0101)
	binary.BigEndian.PutUint16(b[2:4], 12)
	binary.BigEndian.PutUint32(b[4:8], 0x2112A442)
	binary.BigEndian.PutUint16(b[20:22], 0x0020)
	binary.BigEndian.PutUint16(b[22:24], 8)
	b[25] = 0x01
	binary.BigEndian.PutUint16(b[26:28], 19302^0x2112)
	cookie := []byte{0x21, 0x12, 0xA4, 0x42}
	v4 := net.ParseIP(ip).To4()
	for i := 0; i < 4; i++ {
		b[28+i] = v4[i] ^ cookie[i]
	}
	return b
}

func fakeNegativeOpts(calls *atomic.Int32) probe.NegativeOptions {
	return probe.NegativeOptions{
		DialTCP: func(context.Context, string, string) (net.Conn, error) {
			calls.Add(1)
			return nil, errors.New("connect: connection refused")
		},
		WriteReadUDP: func(_ context.Context, _, _ string, payload []byte) ([]byte, error) {
			calls.Add(1)
			if len(payload) >= 2 && payload[0] == 0x12 && payload[1] == 0x34 {
				return []byte{0x12, 0x34, 0x81, 0x80, 0, 1, 0, 1, 0, 0, 0, 0}, nil
			}
			return fakeSTUNResponse(auditFakeMappedIP), nil
		},
		LocalIPs: func() ([]net.IP, error) {
			calls.Add(1)
			return []net.IP{net.ParseIP("192.168.77.5")}, nil
		},
	}
}

func createAuditTestProfile(t *testing.T, srv *Server, chainID string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"name":     "audit-target",
		"chain_id": chainID,
		"browser":  "auto",
		"apply":    false,
		"fingerprint": map[string]any{
			"timezone": "America/New_York",
		},
	})
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/profiles", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Profile struct {
			ID string `json:"id"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp.Profile.ID
}

func assertNoSecrets(t *testing.T, label, body string, secrets ...string) {
	t.Helper()
	for _, s := range secrets {
		if s != "" && strings.Contains(body, s) {
			t.Fatalf("%s leaked %q: %s", label, s, body)
		}
	}
	lower := strings.ToLower(body)
	for _, bad := range []string{"password", "socks5://", "proxy-authorization"} {
		if strings.Contains(lower, bad) {
			t.Fatalf("%s contains %q: %s", label, bad, body)
		}
	}
}

func TestProfileNegativeProbesAndAuditReportRedacted(t *testing.T) {
	cfgRoot, _, chainID := setupProfilesTestEnv(t)
	srv := NewServer(":0")
	var calls atomic.Int32
	srv.profiles.negativeOpts = fakeNegativeOpts(&calls)
	profID := createAuditTestProfile(t, srv, chainID)

	disk, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	diskProf, _, ok := disk.FindProfile(profID)
	if !ok || diskProf.Auth.Password == "" {
		t.Fatalf("profile %s missing on disk or without password", profID)
	}
	secrets := []string{diskProf.Auth.Password, diskProf.Auth.Username, "global_u", "global_secret_password", "node_secret_password", "203.0.113.10", auditFakeMappedIP, "192.168.77.5"}

	// Report before any probe run must not trigger probes.
	recPre := httptest.NewRecorder()
	srv.mux.ServeHTTP(recPre, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/audit-report", nil))
	if recPre.Code != http.StatusOK {
		t.Fatalf("report status=%d body=%s", recPre.Code, recPre.Body.String())
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("audit report must not run probes implicitly, got %d network calls", n)
	}
	if cc := recPre.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("report Cache-Control=%q want no-store", cc)
	}

	recNeg := httptest.NewRecorder()
	srv.mux.ServeHTTP(recNeg, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/negative-probes", nil))
	if recNeg.Code != http.StatusOK {
		t.Fatalf("negative-probes status=%d body=%s", recNeg.Code, recNeg.Body.String())
	}
	if cc := recNeg.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("negative-probes Cache-Control=%q want no-store", cc)
	}
	assertNoSecrets(t, "negative-probes", recNeg.Body.String(), secrets...)
	var negResp struct {
		ProfileID string                 `json:"profile_id"`
		Results   []probe.NegativeResult `json:"results"`
	}
	if err := json.Unmarshal(recNeg.Body.Bytes(), &negResp); err != nil {
		t.Fatal(err)
	}
	if negResp.ProfileID != profID || len(negResp.Results) != len(probe.AllNegativeIDs) {
		t.Fatalf("unexpected negative response: %+v", negResp)
	}
	got := map[probe.NegativeID]probe.NegativeStatus{}
	for _, r := range negResp.Results {
		got[r.ID] = r.Status
	}
	want := map[probe.NegativeID]probe.NegativeStatus{
		probe.NegIPv6DirectLeak:      probe.NegBlocked,
		probe.NegUDP53DNSDirect:      probe.NegExposed,
		probe.NegSTUNUDPDirect:       probe.NegExposed,
		probe.NegProxyAuthFailClosed: probe.NegUnknown,
		probe.NegNonLoopbackExposure: probe.NegBlocked,
	}
	for id, st := range want {
		if got[id] != st {
			t.Fatalf("probe %s status=%s want %s (all=%+v)", id, got[id], st, negResp.Results)
		}
	}
	if !strings.Contains(recNeg.Body.String(), "198.51.100.0/24") {
		t.Fatalf("expected masked STUN mapping in detail: %s", recNeg.Body.String())
	}

	recRep := httptest.NewRecorder()
	srv.mux.ServeHTTP(recRep, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/audit-report", nil))
	if recRep.Code != http.StatusOK {
		t.Fatalf("report status=%d body=%s", recRep.Code, recRep.Body.String())
	}
	assertNoSecrets(t, "audit-report", recRep.Body.String(), secrets...)
	var repResp struct {
		ProfileID string `json:"profile_id"`
		Score     int    `json:"score"`
		Filename  string `json:"filename"`
		Markdown  string `json:"markdown"`
	}
	if err := json.Unmarshal(recRep.Body.Bytes(), &repResp); err != nil {
		t.Fatal(err)
	}
	if repResp.ProfileID != profID || !strings.HasSuffix(repResp.Filename, ".md") {
		t.Fatalf("unexpected report response: %+v", repResp)
	}
	if !strings.Contains(repResp.Markdown, "`udp53_dns_direct` | `exposed`") {
		t.Fatalf("report missing probe table: %s", repResp.Markdown)
	}
	if repResp.Score >= 100 {
		t.Fatalf("exposed probes must lower score, got %d", repResp.Score)
	}
}

func postAuditReportMarkdown(t *testing.T, srv *Server, profID string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/audit-report", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("report status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Markdown string `json:"markdown"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp.Markdown
}

func TestProfileAuditReportIncludesSelfCheck(t *testing.T) {
	_, _, chainID := setupProfilesTestEnv(t)
	srv := NewServer(":0")
	profID := createAuditTestProfile(t, srv, chainID)

	if md := postAuditReportMarkdown(t, srv, profID); !strings.Contains(md, "## Self-check\n\n_not run_") {
		t.Fatalf("no running browser must report not run:\n%s", md)
	}

	var current *browserlaunch.SelfCheckReport
	var asked []string
	srv.profiles.selfCheckFn = func(id string) *browserlaunch.SelfCheckReport {
		asked = append(asked, id)
		if current == nil {
			return nil
		}
		cp := *current
		return &cp
	}
	current = &browserlaunch.SelfCheckReport{
		Timezone:   "Asia/Tokyo",
		Language:   "en-US",
		ProfileID:  profID,
		ReceivedAt: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC),
	}
	md := postAuditReportMarkdown(t, srv, profID)
	for _, want := range []string{
		"- result: **fail**",
		"- timezone: `Asia/Tokyo` (expected `America/New_York`, mismatch)",
		"- language: `en-US` (expected `en-US`, ok)",
		"- received_at: `2026-12-18T10:00:00Z`",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("missing %q:\n%s", want, md)
		}
	}
	if len(asked) != 1 || asked[0] != profID {
		t.Fatalf("self-check lookup ids=%v want [%s]", asked, profID)
	}

	current = nil
	if md := postAuditReportMarkdown(t, srv, profID); !strings.Contains(md, "_not run_") || strings.Contains(md, "Asia/Tokyo") {
		t.Fatalf("stopped run must not leave a stale self-check:\n%s", md)
	}
}

func TestProfileAuditEndpointsGETMethodNotAllowed(t *testing.T) {
	srv := NewInProcessServer()
	for _, path := range []string{
		"/api/profiles/prof_0123456789ab/negative-probes",
		"/api/profiles/prof_0123456789ab/audit-report",
	} {
		rec := httptest.NewRecorder()
		srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("GET %s status=%d body=%s", path, rec.Code, rec.Body.String())
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("GET %s Cache-Control=%q want no-store", path, cc)
		}
		if strings.Contains(rec.Body.String(), "markdown") || strings.Contains(rec.Body.String(), "results") {
			t.Fatalf("GET %s must not return payload: %s", path, rec.Body.String())
		}
	}
}

func TestProfileAuditEndpointsNotFoundAndBadID(t *testing.T) {
	setupProfilesTestEnv(t)
	srv := NewServer(":0")
	var calls atomic.Int32
	srv.profiles.negativeOpts = fakeNegativeOpts(&calls)
	for _, suffix := range []string{"negative-probes", "audit-report"} {
		rec := httptest.NewRecorder()
		srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/profiles/prof_0123456789ab/"+suffix, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s missing profile status=%d body=%s", suffix, rec.Code, rec.Body.String())
		}
		recBad := httptest.NewRecorder()
		srv.mux.ServeHTTP(recBad, httptest.NewRequest(http.MethodPost, "/api/profiles/bad_id/"+suffix, nil))
		if recBad.Code != http.StatusBadRequest {
			t.Fatalf("%s bad id status=%d body=%s", suffix, recBad.Code, recBad.Body.String())
		}
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("probes must not run for unknown profiles, got %d calls", n)
	}
}

func TestProfileAuditEndpointsServeAuth(t *testing.T) {
	setupProfilesTestEnv(t)
	srv := NewServer(":0")
	var calls atomic.Int32
	srv.profiles.negativeOpts = fakeNegativeOpts(&calls)
	h := NewServeAuth("tok", "127.0.0.1:8765").Wrap(srv.mux)
	for _, suffix := range []string{"negative-probes", "audit-report"} {
		path := "/api/profiles/prof_0123456789ab/" + suffix

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Host = "127.0.0.1:8765"
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s without token status=%d", suffix, rec.Code)
		}

		recOrigin := httptest.NewRecorder()
		reqOrigin := httptest.NewRequest(http.MethodPost, path, nil)
		reqOrigin.Host = "127.0.0.1:8765"
		reqOrigin.Header.Set("Authorization", "Bearer tok")
		reqOrigin.Header.Set("Origin", "http://evil.test")
		h.ServeHTTP(recOrigin, reqOrigin)
		if recOrigin.Code != http.StatusForbidden {
			t.Fatalf("%s bad Origin status=%d", suffix, recOrigin.Code)
		}
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("probes must not run for rejected requests, got %d calls", n)
	}
}
