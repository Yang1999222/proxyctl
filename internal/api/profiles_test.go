package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/exitgate"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
	"github.com/Yang1999222/proxyctl/internal/testsandbox"
)

func TestMain(m *testing.M) {
	if os.Getenv("PROXYCTL_TEST_FAKE_BROWSER") == "1" {
		time.Sleep(time.Hour)
		os.Exit(0)
	}
	testsandbox.Main(m)
}

func setupProfilesTestEnv(t *testing.T) (cfgRoot, stateRoot string, chainID string) {
	t.Helper()
	dir := t.TempDir()
	cfgRoot = filepath.Join(dir, "config")
	stateRoot = filepath.Join(dir, "state")
	dataRoot := filepath.Join(dir, "data")
	t.Setenv("PROXYCTL_HOME", cfgRoot)
	t.Setenv("PROXYCTL_STATE", stateRoot)
	t.Setenv("PROXYCTL_DATA", dataRoot)

	if err := paths.EnsureDirs(cfgRoot, stateRoot); err != nil {
		t.Fatal(err)
	}
	st := store.Store{
		Version:  store.Version,
		Revision: 0,
		Port:     store.DefaultPort,
		Auth:     store.Auth{Username: "global_u", Password: "global_secret_password"},
		Sources: []store.Source{
			{
				ID:   "src_1",
				Name: "test-src",
				Kind: store.SourceKindFile,
				Nodes: []store.Node{
					{
						ID:   "node_us_1",
						Name: "US-Exit",
						Type: "ss",
						Config: map[string]any{
							"server":   "203.0.113.10",
							"port":     443,
							"cipher":   "aes-256-gcm",
							"password": "node_secret_password",
						},
					},
				},
			},
		},
	}
	ch, err := st.UpsertChain("us-chain", []string{"node_us_1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), 0); err != nil {
		t.Fatal(err)
	}
	return cfgRoot, stateRoot, ch.ID
}

func TestProfilesCRUDAndRedactionReverse(t *testing.T) {
	cfgRoot, stateRoot, chainID := setupProfilesTestEnv(t)
	srv := NewServer(":0")

	// 1. Create profile with exit_policy omitted -> must default to Enabled: true, TimeoutSec: 10.
	createBody, _ := json.Marshal(map[string]any{
		"name":     "us-ops",
		"notes":    "primary account",
		"chain_id": chainID,
		"browser":  "auto",
		"apply":    false,
	})
	recCreate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/profiles", bytes.NewReader(createBody)))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", recCreate.Code, recCreate.Body.String())
	}

	var createResp struct {
		Profile struct {
			ID          string                `json:"id"`
			Name        string                `json:"name"`
			ChainID     string                `json:"chain_id"`
			ChainValid  bool                  `json:"chain_valid"`
			Listen      string                `json:"listen"`
			Port        int                   `json:"port"`
			ExitPolicy  store.ExitPolicy      `json:"exit_policy"`
			Fingerprint store.FingerprintSpec `json:"fingerprint"`
		} `json:"profile"`
		Reloaded bool `json:"reloaded"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	profID := createResp.Profile.ID
	if !store.ValidProfileID(profID) {
		t.Fatalf("invalid created profile id %q", profID)
	}
	if !createResp.Profile.ExitPolicy.Enabled || createResp.Profile.ExitPolicy.TimeoutSec != store.DefaultProbeTimeoutS {
		t.Fatalf("expected fail-closed default exit policy, got %+v", createResp.Profile.ExitPolicy)
	}
	if !createResp.Profile.ChainValid || createResp.Profile.Listen != "127.0.0.1" {
		t.Fatalf("unexpected created profile fields: %+v", createResp.Profile)
	}

	// Load on-disk store to get the generated plaintext password for reverse redaction checks.
	diskStore, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	diskProf, _, ok := diskStore.FindProfile(profID)
	if !ok {
		t.Fatalf("created profile %s not found on disk", profID)
	}
	secretPass := diskProf.Auth.Password
	secretUser := diskProf.Auth.Username
	if secretPass == "" {
		t.Fatal("expected non-empty generated auth password")
	}
	if secretUser == "" {
		t.Fatal("expected non-empty generated auth username")
	}

	// Reverse security check: Create response must NEVER contain Auth.Password or Auth.Username.
	if strings.Contains(recCreate.Body.String(), secretPass) {
		t.Fatalf("security violation: POST /api/profiles leaked password")
	}
	if strings.Contains(recCreate.Body.String(), secretUser) {
		t.Fatalf("security violation: POST /api/profiles leaked username")
	}

	// 2. List profiles -> must NEVER contain Auth.Password or Auth.Username.
	recList := httptest.NewRecorder()
	srv.mux.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/api/profiles", nil))
	if recList.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", recList.Code, recList.Body.String())
	}
	if strings.Contains(recList.Body.String(), secretPass) {
		t.Fatalf("security violation: GET /api/profiles leaked password")
	}
	if strings.Contains(recList.Body.String(), secretUser) {
		t.Fatalf("security violation: GET /api/profiles leaked username")
	}
	var listResp struct {
		Profiles  []json.RawMessage `json:"profiles"`
		Browsers  []json.RawMessage `json:"browsers"`
		CoreAlive bool              `json:"core_alive"`
	}
	if err := json.Unmarshal(recList.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if len(listResp.Profiles) != 1 {
		t.Fatalf("expected 1 profile, got %d", len(listResp.Profiles))
	}

	// 3. Update profile -> must NEVER contain Auth.Password.
	updateBody, _ := json.Marshal(map[string]any{
		"name":     "us-ops-renamed",
		"notes":    "updated",
		"chain_id": chainID,
		"browser":  "chrome",
		"exit_policy": map[string]any{
			"enabled":           true,
			"allowed_countries": []string{"us"},
			"timeout_sec":       12,
		},
		"apply": false,
	})
	recUpd := httptest.NewRecorder()
	srv.mux.ServeHTTP(recUpd, httptest.NewRequest(http.MethodPut, "/api/profiles/"+profID, bytes.NewReader(updateBody)))
	if recUpd.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", recUpd.Code, recUpd.Body.String())
	}
	if strings.Contains(recUpd.Body.String(), secretPass) {
		t.Fatalf("security violation: PUT /api/profiles/{id} leaked password")
	}
	if strings.Contains(recUpd.Body.String(), secretUser) {
		t.Fatalf("security violation: PUT /api/profiles/{id} leaked username")
	}

	// 4. Explicit /proxy-url endpoint MUST return plaintext proxy_url and http_proxy_url.
	recProxy := httptest.NewRecorder()
	srv.mux.ServeHTTP(recProxy, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/proxy-url", nil))
	if recProxy.Code != http.StatusOK {
		t.Fatalf("proxy-url status=%d body=%s", recProxy.Code, recProxy.Body.String())
	}
	var proxyResp struct {
		ProxyURL     string `json:"proxy_url"`
		HTTPProxyURL string `json:"http_proxy_url"`
	}
	if err := json.Unmarshal(recProxy.Body.Bytes(), &proxyResp); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(proxyResp.ProxyURL, "socks5h://") || !strings.Contains(proxyResp.ProxyURL, secretPass) {
		t.Fatalf("unexpected proxy_url: %q", proxyResp.ProxyURL)
	}
	if !strings.HasPrefix(proxyResp.HTTPProxyURL, "http://") || !strings.Contains(proxyResp.HTTPProxyURL, secretPass) {
		t.Fatalf("unexpected http_proxy_url: %q", proxyResp.HTTPProxyURL)
	}

	// 5. Reset browser data directory when stopped.
	browserDir := paths.ProfileBrowserDir(stateRoot, profID)
	if err := os.MkdirAll(browserDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(browserDir, "state.dat"), []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	recReset := httptest.NewRecorder()
	srv.mux.ServeHTTP(recReset, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/reset", bytes.NewReader([]byte("{}"))))
	if recReset.Code != http.StatusOK {
		t.Fatalf("reset status=%d body=%s", recReset.Code, recReset.Body.String())
	}
	if strings.Contains(recReset.Body.String(), secretPass) {
		t.Fatalf("security violation: POST /reset leaked password")
	}
	if strings.Contains(recReset.Body.String(), secretUser) {
		t.Fatalf("security violation: POST /reset leaked username")
	}
	if _, err := os.Stat(browserDir); !os.IsNotExist(err) {
		t.Fatalf("expected browserDir removed after reset, err=%v", err)
	}

	// 6. Delete profile.
	recDel := httptest.NewRecorder()
	srv.mux.ServeHTTP(recDel, httptest.NewRequest(http.MethodDelete, "/api/profiles/"+profID, nil))
	if recDel.Code != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", recDel.Code, recDel.Body.String())
	}
}

func TestProfileLaunchFailClosedDenied(t *testing.T) {
	cfgRoot, _, chainID := setupProfilesTestEnv(t)

	// Start a mock probe server returning country "DE".
	probeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ip":"198.51.100.77","country":"DE"}`)
	}))
	defer probeSrv.Close()

	// Start a mock authenticated HTTP proxy forwarding to probeSrv.
	var expectedAuth atomic.Value
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want, _ := expectedAuth.Load().(string)
		if want == "" || r.Header.Get("Proxy-Authorization") != want {
			http.Error(w, "auth required", http.StatusProxyAuthRequired)
			return
		}
		resp, err := probeSrv.Client().Get(probeSrv.URL)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer proxySrv.Close()

	proxyURL, err := url.Parse(proxySrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxyPort, err := strconv.Atoi(proxyURL.Port())
	if err != nil {
		t.Fatal(err)
	}

	srv := NewServer(":0")

	// Create profile bound to proxyPort with strict allowed_countries = ["US"].
	createBody, _ := json.Marshal(map[string]any{
		"name":     "strict-us",
		"chain_id": chainID,
		"port":     proxyPort,
		"exit_policy": map[string]any{
			"enabled":           true,
			"allowed_countries": []string{"US"},
			"timeout_sec":       5,
		},
		"apply": false,
	})
	recCreate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/profiles", bytes.NewReader(createBody)))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create failed: %d %s", recCreate.Code, recCreate.Body.String())
	}
	var created struct {
		Profile struct {
			ID string `json:"id"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	profID := created.Profile.ID

	diskStore, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	prof, _, ok := diskStore.FindProfile(profID)
	if !ok {
		t.Fatal("profile not found in store")
	}
	expectedAuth.Store("Basic " + base64.StdEncoding.EncodeToString([]byte(prof.Auth.Username+":"+prof.Auth.Password)))

	// Case 1: Core down -> fail-closed 400.
	recDown := httptest.NewRecorder()
	srv.mux.ServeHTTP(recDown, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/launch", bytes.NewReader([]byte("{}"))))
	if recDown.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when core down, got %d body=%s", recDown.Code, recDown.Body.String())
	}

	// Case 2: Core alive, exit probe returns DE while policy requires US -> fail-closed 403 with gate payload.
	srv.profiles.coreAliveCheck = func(env) bool { return true }
	srv.profiles.probeOpts = exitgate.ProbeOptions{
		Endpoints:        []exitgate.ProbeEndpoint{{URL: probeSrv.URL, Kind: "country_is"}},
		Timeout:          5 * time.Second,
		AllowHTTPForTest: true,
	}

	recDeny := httptest.NewRecorder()
	srv.mux.ServeHTTP(recDeny, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/launch", bytes.NewReader([]byte("{}"))))
	if recDeny.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden on country mismatch, got %d body=%s", recDeny.Code, recDeny.Body.String())
	}
	if strings.Contains(recDeny.Body.String(), prof.Auth.Password) {
		t.Fatal("security violation: 403 launch denial leaked password")
	}
	if strings.Contains(recDeny.Body.String(), prof.Auth.Username) {
		t.Fatal("security violation: 403 launch denial leaked username")
	}

	var denyResp struct {
		Error string              `json:"error"`
		Gate  exitgate.GateResult `json:"gate"`
	}
	if err := json.Unmarshal(recDeny.Body.Bytes(), &denyResp); err != nil {
		t.Fatalf("decode 403 response: %v", err)
	}
	if denyResp.Error == "" || denyResp.Gate.Allowed || !denyResp.Gate.Enforced {
		t.Fatalf("unexpected 403 gate response: %+v", denyResp)
	}
	if denyResp.Gate.Probe.Country != "DE" || denyResp.Gate.Probe.EgressIP != "198.51.100.77" {
		t.Fatalf("unexpected probe details: %+v", denyResp.Gate.Probe)
	}

	// Preflight returns 200 with gate result and populates last_gate on GET /api/profiles.
	recPre := httptest.NewRecorder()
	srv.mux.ServeHTTP(recPre, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/preflight", bytes.NewReader([]byte("{}"))))
	if recPre.Code != http.StatusOK {
		t.Fatalf("preflight status=%d body=%s", recPre.Code, recPre.Body.String())
	}
	if strings.Contains(recPre.Body.String(), prof.Auth.Password) {
		t.Fatal("security violation: preflight response leaked password")
	}
	if strings.Contains(recPre.Body.String(), prof.Auth.Username) {
		t.Fatal("security violation: preflight response leaked username")
	}
}

func TestProfileLaunchBlockedWhenCircuitBroken(t *testing.T) {
	_, stateRoot, chainID := setupProfilesTestEnv(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	srv := NewServer(":0")
	createBody, _ := json.Marshal(map[string]any{
		"name":     "broken-env",
		"chain_id": chainID,
		"port":     port,
		"exit_policy": map[string]any{
			"enabled": false,
		},
		"apply": false,
	})
	recCreate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/profiles", bytes.NewReader(createBody)))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create failed: %d %s", recCreate.Code, recCreate.Body.String())
	}
	var created struct {
		Profile struct {
			ID string `json:"id"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	profID := created.Profile.ID
	if err := store.SaveCircuitBreak(stateRoot, profID, store.CircuitBreakState{
		Active: true, TriggeredAt: time.Now().UTC(), Violation: "country_drift",
	}); err != nil {
		t.Fatal(err)
	}

	srv.profiles.coreAliveCheck = func(env) bool { return true }

	recLaunch := httptest.NewRecorder()
	srv.mux.ServeHTTP(recLaunch, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/launch", bytes.NewReader([]byte("{}"))))
	if recLaunch.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when circuit broken, got %d body=%s", recLaunch.Code, recLaunch.Body.String())
	}
	if !strings.Contains(recLaunch.Body.String(), "熔断") {
		t.Fatalf("unexpected body: %s", recLaunch.Body.String())
	}

	recPre := httptest.NewRecorder()
	srv.mux.ServeHTTP(recPre, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/preflight", bytes.NewReader([]byte("{}"))))
	if recPre.Code != http.StatusForbidden {
		t.Fatalf("expected 403 preflight when circuit broken, got %d body=%s", recPre.Code, recPre.Body.String())
	}
}

func TestProfileInvalidIDRejected(t *testing.T) {
	setupProfilesTestEnv(t)
	srv := NewServer(":0")

	routes := []struct {
		method string
		path   string
	}{
		{http.MethodPut, "/api/profiles/bad_id"},
		{http.MethodDelete, "/api/profiles/bad_id"},
		{http.MethodPost, "/api/profiles/bad_id/proxy-url"},
		{http.MethodPost, "/api/profiles/bad_id/preflight"},
		{http.MethodPost, "/api/profiles/bad_id/launch"},
		{http.MethodPost, "/api/profiles/bad_id/stop"},
		{http.MethodPost, "/api/profiles/bad_id/reset"},
	}
	for _, rt := range routes {
		rec := httptest.NewRecorder()
		srv.mux.ServeHTTP(rec, httptest.NewRequest(rt.method, rt.path, bytes.NewReader([]byte("{}"))))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s status=%d, want 400 (body=%s)", rt.method, rt.path, rec.Code, rec.Body.String())
		}
	}
}

func TestServerShutdownStopsProfiles(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROXYCTL_TEST_FAKE_BROWSER", "1")
	t.Setenv("PROXYCTL_BROWSER_PATH", exe)

	cfgRoot, stateRoot, chainID := setupProfilesTestEnv(t)

	probeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ip":"198.51.100.88","country":"US"}`)
	}))
	defer probeSrv.Close()

	var expectedAuth atomic.Value
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want, _ := expectedAuth.Load().(string)
		if want == "" || r.Header.Get("Proxy-Authorization") != want {
			http.Error(w, "auth required", http.StatusProxyAuthRequired)
			return
		}
		resp, err := probeSrv.Client().Get(probeSrv.URL)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer proxySrv.Close()

	proxyURL, err := url.Parse(proxySrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxyPort, err := strconv.Atoi(proxyURL.Port())
	if err != nil {
		t.Fatal(err)
	}

	srv := NewInProcessServer()
	t.Cleanup(srv.Shutdown)

	createBody, _ := json.Marshal(map[string]any{
		"name":     "shutdown-us",
		"chain_id": chainID,
		"port":     proxyPort,
		"browser":  "auto",
		"exit_policy": map[string]any{
			"enabled":           true,
			"allowed_countries": []string{"US"},
			"timeout_sec":       5,
		},
		"apply": false,
	})
	recCreate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/profiles", bytes.NewReader(createBody)))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create failed: %d %s", recCreate.Code, recCreate.Body.String())
	}
	var created struct {
		Profile struct {
			ID string `json:"id"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	profID := created.Profile.ID

	diskStore, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	prof, _, ok := diskStore.FindProfile(profID)
	if !ok {
		t.Fatal("profile not found")
	}
	expectedAuth.Store("Basic " + base64.StdEncoding.EncodeToString([]byte(prof.Auth.Username+":"+prof.Auth.Password)))

	srv.profiles.coreAliveCheck = func(env) bool { return true }
	srv.profiles.probeOpts = exitgate.ProbeOptions{
		Endpoints:        []exitgate.ProbeEndpoint{{URL: probeSrv.URL, Kind: "country_is"}},
		Timeout:          5 * time.Second,
		AllowHTTPForTest: true,
	}

	recLaunch := httptest.NewRecorder()
	srv.mux.ServeHTTP(recLaunch, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/launch", bytes.NewReader([]byte("{}"))))
	if recLaunch.Code != http.StatusOK {
		t.Fatalf("launch failed: %d %s", recLaunch.Code, recLaunch.Body.String())
	}
	var launched struct {
		Runtime struct {
			Running    bool   `json:"running"`
			BridgeAddr string `json:"bridge_addr"`
		} `json:"runtime"`
	}
	if err := json.Unmarshal(recLaunch.Body.Bytes(), &launched); err != nil {
		t.Fatal(err)
	}
	if !launched.Runtime.Running || launched.Runtime.BridgeAddr == "" {
		t.Fatalf("expected running profile with bridge_addr, got %+v", launched.Runtime)
	}

	// Verify browser directory was created and fake browser stays alive before Shutdown.
	if _, err := os.Stat(paths.ProfileBrowserDir(stateRoot, profID)); err != nil {
		t.Fatalf("expected browser dir: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	if !srv.profiles.mgr.IsRunning(profID) {
		t.Fatal("expected manager to report profile running before Shutdown")
	}
	st := srv.profiles.mgr.Status(profID)
	if !st.Running || st.PID <= 0 || st.BridgeAddr == "" {
		t.Fatalf("expected running profile status with PID > 0 and non-empty BridgeAddr before Shutdown, got %+v", st)
	}
	conn, err := net.DialTimeout("tcp", st.BridgeAddr, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("expected bridge listener %s to accept connections before Shutdown: %v", st.BridgeAddr, err)
	}
	_ = conn.Close()

	// Shutdown must stop all running profiles and close their bridges cleanly.
	srv.Shutdown()
	if srv.profiles.mgr.IsRunning(profID) {
		t.Fatal("expected profile to be stopped after Server.Shutdown")
	}
	if after := srv.profiles.mgr.Status(profID); after.Running {
		t.Fatalf("expected Running=false after Server.Shutdown, got %+v", after)
	}
	if connAfter, err := net.DialTimeout("tcp", st.BridgeAddr, 200*time.Millisecond); err == nil {
		_ = connAfter.Close()
		t.Fatalf("expected bridge listener %s to be closed after Server.Shutdown", st.BridgeAddr)
	}

	// Idempotent and nil-safe.
	srv.Shutdown()
	var nilSrv *Server
	nilSrv.Shutdown()
}

func TestProfileResetSnapshotsPreResetAndKeepsHistory(t *testing.T) {
	_, stateRoot, chainID := setupProfilesTestEnv(t)
	srv := NewInProcessServer()

	createBody, _ := json.Marshal(map[string]any{
		"name":     "hist-profile",
		"chain_id": chainID,
		"apply":    false,
	})
	recCreate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/profiles", bytes.NewReader(createBody)))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", recCreate.Code, recCreate.Body.String())
	}
	var createResp struct {
		Profile struct {
			ID string `json:"id"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &createResp); err != nil {
		t.Fatal(err)
	}
	profID := createResp.Profile.ID

	if _, err := store.RecordExitEvent(stateRoot, profID, "203.0.113.55", "US", store.AnchorModeAny, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	histPath := store.ExitHistoryPathForTest(stateRoot, profID)
	before, err := os.ReadFile(histPath)
	if err != nil {
		t.Fatal(err)
	}

	browserDir := paths.ProfileBrowserDir(stateRoot, profID)
	if err := os.MkdirAll(browserDir, 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(browserDir, "Preferences"), []byte("{}"), 0o600)

	recReset := httptest.NewRecorder()
	srv.mux.ServeHTTP(recReset, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/reset", bytes.NewReader([]byte("{}"))))
	if recReset.Code != http.StatusOK {
		t.Fatalf("reset status=%d body=%s", recReset.Code, recReset.Body.String())
	}
	after, err := os.ReadFile(histPath)
	if err != nil {
		t.Fatalf("history must survive reset: %v", err)
	}
	if string(before) != string(after) {
		t.Fatal("exit-history.json changed across reset")
	}
	if _, err := os.Stat(store.PreResetExitsPathForTest(stateRoot, profID)); err != nil {
		t.Fatalf("pre-reset-exits missing: %v", err)
	}
	if _, err := os.Stat(browserDir); !os.IsNotExist(err) {
		t.Fatalf("browser dir should be removed, err=%v", err)
	}
}

func TestProfileUpdateDoesNotClearCircuitBreak(t *testing.T) {
	_, stateRoot, chainID := setupProfilesTestEnv(t)
	srv := NewInProcessServer()

	createBody, _ := json.Marshal(map[string]any{
		"name":     "cb-profile",
		"chain_id": chainID,
		"apply":    false,
	})
	recCreate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/profiles", bytes.NewReader(createBody)))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", recCreate.Code, recCreate.Body.String())
	}
	var createResp struct {
		Profile struct {
			ID string `json:"id"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &createResp); err != nil {
		t.Fatal(err)
	}
	profID := createResp.Profile.ID

	if err := store.SaveCircuitBreak(stateRoot, profID, store.CircuitBreakState{
		Active:    true,
		Violation: "country_drift",
		Reason:    "api-test",
	}); err != nil {
		t.Fatal(err)
	}

	updBody, _ := json.Marshal(map[string]any{
		"name":     "cb-profile-renamed",
		"notes":    "edited",
		"chain_id": chainID,
		"exit_policy": map[string]any{
			"enabled":     true,
			"anchor_mode": "country",
		},
		"apply": false,
	})
	recUpd := httptest.NewRecorder()
	srv.mux.ServeHTTP(recUpd, httptest.NewRequest(http.MethodPut, "/api/profiles/"+profID, bytes.NewReader(updBody)))
	if recUpd.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", recUpd.Code, recUpd.Body.String())
	}
	var updResp struct {
		Profile struct {
			CircuitBreak *store.CircuitBreakState `json:"circuit_break"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(recUpd.Body.Bytes(), &updResp); err != nil {
		t.Fatal(err)
	}
	if updResp.Profile.CircuitBreak == nil || !updResp.Profile.CircuitBreak.Active {
		t.Fatalf("PUT cleared circuit_break: %+v body=%s", updResp.Profile.CircuitBreak, recUpd.Body.String())
	}
	if updResp.Profile.CircuitBreak.Violation != "country_drift" {
		t.Fatalf("violation=%q", updResp.Profile.CircuitBreak.Violation)
	}

	// Sidecar still on disk after edit.
	loaded, err := store.LoadCircuitBreak(stateRoot, profID)
	if err != nil || loaded == nil || !loaded.Active {
		t.Fatalf("sidecar after PUT: %+v err=%v", loaded, err)
	}
}

func TestProfileGETDoesNotClearCircuitBreak(t *testing.T) {
	_, stateRoot, chainID := setupProfilesTestEnv(t)
	srv := NewInProcessServer()

	profID := createTestProfile(t, srv, chainID, "cb-get")
	if err := store.SaveCircuitBreak(stateRoot, profID, store.CircuitBreakState{
		Active:    true,
		Violation: "probe_unknown",
	}); err != nil {
		t.Fatal(err)
	}

	recList := httptest.NewRecorder()
	srv.mux.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/api/profiles", nil))
	if recList.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", recList.Code, recList.Body.String())
	}
	var listResp struct {
		Profiles []struct {
			ID           string                   `json:"id"`
			CircuitBreak *store.CircuitBreakState `json:"circuit_break"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(recList.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, p := range listResp.Profiles {
		if p.ID != profID {
			continue
		}
		found = true
		if p.CircuitBreak == nil || !p.CircuitBreak.Active {
			t.Fatalf("GET list cleared circuit_break: %+v", p.CircuitBreak)
		}
	}
	if !found {
		t.Fatal("profile missing from list")
	}

	loaded, err := store.LoadCircuitBreak(stateRoot, profID)
	if err != nil || loaded == nil || !loaded.Active {
		t.Fatalf("sidecar after GET: %+v err=%v", loaded, err)
	}
}

func TestProfileConfirmAnchorClearsCircuitBreak(t *testing.T) {
	cfgRoot, stateRoot, chainID := setupProfilesTestEnv(t)
	srv := NewInProcessServer()

	profID := createTestProfile(t, srv, chainID, "cb-confirm")
	if err := store.SaveCircuitBreak(stateRoot, profID, store.CircuitBreakState{
		Active:    true,
		Violation: "country_drift",
		Reason:    "confirm-test",
	}); err != nil {
		t.Fatal(err)
	}

	st, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	p, _, ok := st.FindProfile(profID)
	if !ok {
		t.Fatal("profile missing")
	}
	secretPass := p.Auth.Password
	if secretPass == "" {
		t.Fatal("expected profile auth password on disk")
	}

	confirmBody, _ := json.Marshal(map[string]any{
		"anchor": map[string]any{
			"ip":           "203.0.113.77",
			"country_code": "US",
		},
	})
	recConfirm := httptest.NewRecorder()
	srv.mux.ServeHTTP(recConfirm, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/confirm-anchor", bytes.NewReader(confirmBody)))
	if recConfirm.Code != http.StatusOK {
		t.Fatalf("confirm status=%d body=%s", recConfirm.Code, recConfirm.Body.String())
	}
	if strings.Contains(recConfirm.Body.String(), secretPass) {
		t.Fatalf("confirm-anchor leaked profile password")
	}
	if strings.Contains(recConfirm.Body.String(), `"password"`) {
		t.Fatalf("confirm-anchor response must not include password field: %s", recConfirm.Body.String())
	}

	var confirmResp struct {
		Profile struct {
			CircuitBreak *store.CircuitBreakState `json:"circuit_break"`
			ExitPolicy   struct {
				Anchor *store.ExitAnchor `json:"anchor"`
			} `json:"exit_policy"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(recConfirm.Body.Bytes(), &confirmResp); err != nil {
		t.Fatal(err)
	}
	if confirmResp.Profile.CircuitBreak != nil {
		t.Fatalf("expected no active circuit_break in response, got %+v", confirmResp.Profile.CircuitBreak)
	}
	if confirmResp.Profile.ExitPolicy.Anchor == nil || confirmResp.Profile.ExitPolicy.Anchor.IP != "203.0.113.77" {
		t.Fatalf("anchor not persisted: %+v", confirmResp.Profile.ExitPolicy.Anchor)
	}

	loaded, err := store.LoadCircuitBreak(stateRoot, profID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded != nil && loaded.Active {
		t.Fatalf("sidecar still active after confirm: %+v", loaded)
	}
	if store.CircuitBreakFileExists(stateRoot, profID) {
		t.Fatal("circuit-break sidecar file should be removed")
	}
}

func createTestProfile(t *testing.T, srv *Server, chainID, name string) string {
	t.Helper()
	createBody, _ := json.Marshal(map[string]any{
		"name":     name,
		"chain_id": chainID,
		"apply":    false,
	})
	recCreate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/profiles", bytes.NewReader(createBody)))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", recCreate.Code, recCreate.Body.String())
	}
	var createResp struct {
		Profile struct {
			ID string `json:"id"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &createResp); err != nil {
		t.Fatal(err)
	}
	return createResp.Profile.ID
}

func TestProfileBoundIPMismatchOmitsFullIPsFromReasons(t *testing.T) {
	cfgRoot, _, chainID := setupProfilesTestEnv(t)

	const probeIP = "198.51.100.77"
	const boundIP = "203.0.113.10"
	probeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ip":"`+probeIP+`","country":"US"}`)
	}))
	defer probeSrv.Close()

	var expectedAuth atomic.Value
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want, _ := expectedAuth.Load().(string)
		if want == "" || r.Header.Get("Proxy-Authorization") != want {
			http.Error(w, "auth required", http.StatusProxyAuthRequired)
			return
		}
		resp, err := probeSrv.Client().Get(probeSrv.URL)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer proxySrv.Close()

	proxyURL, err := url.Parse(proxySrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxyPort, err := strconv.Atoi(proxyURL.Port())
	if err != nil {
		t.Fatal(err)
	}

	srv := NewInProcessServer()
	t.Cleanup(srv.Shutdown)
	createBody, _ := json.Marshal(map[string]any{
		"name":     "bound-ip-env",
		"chain_id": chainID,
		"port":     proxyPort,
		"exit_policy": map[string]any{
			"enabled": true, "bound_ipv4": boundIP, "allowed_countries": []string{"US"}, "timeout_sec": 5,
		},
		"apply": false,
	})
	recCreate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/profiles", bytes.NewReader(createBody)))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create: %d %s", recCreate.Code, recCreate.Body.String())
	}
	var created struct {
		Profile struct {
			ID string `json:"id"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	profID := created.Profile.ID

	disk, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	prof, _, ok := disk.FindProfile(profID)
	if !ok {
		t.Fatal("profile missing")
	}
	expectedAuth.Store("Basic " + base64.StdEncoding.EncodeToString([]byte(prof.Auth.Username+":"+prof.Auth.Password)))

	srv.profiles.coreAliveCheck = func(env) bool { return true }
	srv.profiles.probeOpts = exitgate.ProbeOptions{
		Endpoints:        []exitgate.ProbeEndpoint{{URL: probeSrv.URL, Kind: "country_is"}},
		Timeout:          5 * time.Second,
		AllowHTTPForTest: true,
	}

	assertReasonOmitsFullIPs := func(label, text string) {
		t.Helper()
		for _, ip := range []string{probeIP, boundIP} {
			if strings.Contains(text, ip) {
				t.Fatalf("security violation: %s leaked full IP %s: %s", label, ip, text)
			}
		}
		if strings.Contains(text, prof.Auth.Password) || strings.Contains(text, prof.Auth.Username) {
			t.Fatalf("security violation: %s leaked proxy credentials: %s", label, text)
		}
	}

	recPre := httptest.NewRecorder()
	srv.mux.ServeHTTP(recPre, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/preflight", bytes.NewReader([]byte("{}"))))
	if recPre.Code != http.StatusOK {
		t.Fatalf("preflight: %d %s", recPre.Code, recPre.Body.String())
	}
	var pre struct {
		Gate exitgate.GateResult `json:"gate"`
	}
	if err := json.Unmarshal(recPre.Body.Bytes(), &pre); err != nil {
		t.Fatal(err)
	}
	if pre.Gate.Allowed {
		t.Fatalf("expected bound IP mismatch to deny preflight: %+v", pre.Gate)
	}
	assertReasonOmitsFullIPs("preflight reason", pre.Gate.Reason)
	assertReasonOmitsFullIPs("preflight error", pre.Gate.Probe.Error)

	recLaunch := httptest.NewRecorder()
	srv.mux.ServeHTTP(recLaunch, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/launch", bytes.NewReader([]byte("{}"))))
	if recLaunch.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on bound IP mismatch, got %d %s", recLaunch.Code, recLaunch.Body.String())
	}
	var deny struct {
		Error string              `json:"error"`
		Gate  exitgate.GateResult `json:"gate"`
	}
	if err := json.Unmarshal(recLaunch.Body.Bytes(), &deny); err != nil {
		t.Fatal(err)
	}
	assertReasonOmitsFullIPs("launch error", deny.Error)
	assertReasonOmitsFullIPs("launch reason", deny.Gate.Reason)
	assertReasonOmitsFullIPs("launch probe error", deny.Gate.Probe.Error)

	recList := httptest.NewRecorder()
	srv.mux.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/api/profiles", nil))
	if recList.Code != http.StatusOK {
		t.Fatalf("list: %d %s", recList.Code, recList.Body.String())
	}
	var listed struct {
		Profiles []struct {
			ID       string               `json:"id"`
			LastGate *exitgate.GateResult `json:"last_gate"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(recList.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range listed.Profiles {
		if p.ID != profID || p.LastGate == nil {
			continue
		}
		found = true
		assertReasonOmitsFullIPs("list last_gate reason", p.LastGate.Reason)
		assertReasonOmitsFullIPs("list last_gate probe error", p.LastGate.Probe.Error)
	}
	if !found {
		t.Fatal("listed profile missing last_gate after mismatch")
	}

	recAudit := httptest.NewRecorder()
	srv.mux.ServeHTTP(recAudit, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/audit-report", bytes.NewReader([]byte("{}"))))
	if recAudit.Code != http.StatusOK {
		t.Fatalf("audit-report: %d %s", recAudit.Code, recAudit.Body.String())
	}
	assertReasonOmitsFullIPs("audit report", recAudit.Body.String())
}
