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
)

func createAITestProfile(t *testing.T, srv *Server, chainID string, port int, policy map[string]any) string {
	t.Helper()
	body := map[string]any{
		"name":     "ai-env",
		"chain_id": chainID,
		"apply":    false,
	}
	if port > 0 {
		body["port"] = port
	}
	if policy != nil {
		body["exit_policy"] = policy
	}
	raw, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/profiles", bytes.NewReader(raw)))
	if rec.Code != http.StatusOK {
		t.Fatalf("create profile: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Profile struct {
			ID string `json:"id"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	return created.Profile.ID
}

func TestAIAccountsCRUDRedactionAndCredentialReject(t *testing.T) {
	cfgRoot, _, chainID := setupProfilesTestEnv(t)
	srv := NewServer(":0")
	profID := createAITestProfile(t, srv, chainID, 0, map[string]any{"enabled": true, "timeout_sec": 10})

	disk, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	prof, _, ok := disk.FindProfile(profID)
	if !ok {
		t.Fatal("profile missing")
	}
	secret := prof.Auth.Password

	createBody, _ := json.Marshal(map[string]any{
		"name": "工作主账号", "platform": "claude", "plan": "Max",
		"profile_id": profID, "launch_method": "browser",
	})
	recCreate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", bytes.NewReader(createBody)))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create account: %d %s", recCreate.Code, recCreate.Body.String())
	}
	if strings.Contains(recCreate.Body.String(), secret) {
		t.Fatal("security violation: POST /api/ai-accounts leaked profile password")
	}
	var created struct {
		Account struct {
			ID           string `json:"id"`
			ProfileBound bool   `json:"profile_bound"`
			LaunchReady  bool   `json:"launch_ready"`
		} `json:"account"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !store.ValidAIAccountID(created.Account.ID) || !created.Account.ProfileBound || !created.Account.LaunchReady {
		t.Fatalf("unexpected account: %+v", created.Account)
	}

	recList := httptest.NewRecorder()
	srv.mux.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/api/ai-accounts", nil))
	if recList.Code != http.StatusOK {
		t.Fatalf("list: %d %s", recList.Code, recList.Body.String())
	}
	if strings.Contains(recList.Body.String(), secret) {
		t.Fatal("security violation: GET /api/ai-accounts leaked profile password")
	}
	if strings.Contains(recList.Body.String(), prof.Auth.Username) {
		t.Fatal("security violation: GET /api/ai-accounts leaked profile username")
	}
	if strings.Contains(recList.Body.String(), "proxy_url") || strings.Contains(recList.Body.String(), `"password"`) {
		t.Fatal("security violation: account list exposed credential fields")
	}

	for _, leak := range []map[string]any{
		{"name": "leak", "platform": "claude", "password": "should-not-store"},
		{"name": "leak2", "platform": "claude", "token": "tok"},
		{"name": "leak3", "platform": "claude", "email": "user@example.com"},
	} {
		raw, _ := json.Marshal(leak)
		rec := httptest.NewRecorder()
		srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", bytes.NewReader(raw)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for credential field, got %d %s", rec.Code, rec.Body.String())
		}
	}

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec := httptest.NewRecorder()
		srv.mux.ServeHTTP(rec, httptest.NewRequest(method, "/api/ai-accounts/"+created.Account.ID+"/proxy-url", bytes.NewReader([]byte("{}"))))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("account proxy-url %s status=%d body=%s", method, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), secret) {
			t.Fatal("security violation: account proxy-url leaked password")
		}
	}

	recProxy := httptest.NewRecorder()
	srv.mux.ServeHTTP(recProxy, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/proxy-url", nil))
	if recProxy.Code != http.StatusOK || !strings.Contains(recProxy.Body.String(), secret) {
		t.Fatalf("explicit profile copy-proxy must remain the plaintext path: %d %s", recProxy.Code, recProxy.Body.String())
	}

	delBody := httptest.NewRecorder()
	srv.mux.ServeHTTP(delBody, httptest.NewRequest(http.MethodDelete, "/api/profiles/"+profID, nil))
	if delBody.Code != http.StatusOK {
		t.Fatalf("delete profile: %d %s", delBody.Code, delBody.Body.String())
	}
	recAfter := httptest.NewRecorder()
	srv.mux.ServeHTTP(recAfter, httptest.NewRequest(http.MethodGet, "/api/ai-accounts", nil))
	if recAfter.Code != http.StatusOK {
		t.Fatalf("list after profile delete: %d %s", recAfter.Code, recAfter.Body.String())
	}
	var listed struct {
		Accounts []struct {
			ID           string `json:"id"`
			ProfileBound bool   `json:"profile_bound"`
			Status       string `json:"status"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(recAfter.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Accounts) != 1 || listed.Accounts[0].ProfileBound || listed.Accounts[0].Status != "unbound" {
		t.Fatalf("expected unbound account after profile delete, got %+v", listed.Accounts)
	}
}

func TestAIAccountLaunchFailClosed(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROXYCTL_TEST_FAKE_BROWSER", "1")
	t.Setenv("PROXYCTL_BROWSER_PATH", exe)

	cfgRoot, _, chainID := setupProfilesTestEnv(t)

	var probeCountry atomic.Value
	probeCountry.Store("DE")
	probeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		cc, _ := probeCountry.Load().(string)
		_, _ = io.WriteString(w, `{"ip":"198.51.100.77","country":"`+cc+`"}`)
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
	profID := createAITestProfile(t, srv, chainID, proxyPort, map[string]any{
		"enabled": true, "allowed_countries": []string{"US"}, "timeout_sec": 5,
	})
	disk, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	prof, _, ok := disk.FindProfile(profID)
	if !ok {
		t.Fatal("profile missing")
	}
	expectedAuth.Store("Basic " + base64.StdEncoding.EncodeToString([]byte(prof.Auth.Username+":"+prof.Auth.Password)))

	createBody, _ := json.Marshal(map[string]any{
		"name": "产品研究", "platform": "claude", "profile_id": profID, "launch_method": "browser",
	})
	recCreate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", bytes.NewReader(createBody)))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create: %d %s", recCreate.Code, recCreate.Body.String())
	}
	var created struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	acctID := created.Account.ID

	unboundBody, _ := json.Marshal(map[string]any{"name": "未绑定", "platform": "chatgpt"})
	recUnbound := httptest.NewRecorder()
	srv.mux.ServeHTTP(recUnbound, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", bytes.NewReader(unboundBody)))
	if recUnbound.Code != http.StatusOK {
		t.Fatalf("create unbound: %d %s", recUnbound.Code, recUnbound.Body.String())
	}
	var unbound struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	if err := json.Unmarshal(recUnbound.Body.Bytes(), &unbound); err != nil {
		t.Fatal(err)
	}
	recLaunchUnbound := httptest.NewRecorder()
	srv.mux.ServeHTTP(recLaunchUnbound, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+unbound.Account.ID+"/launch", bytes.NewReader([]byte("{}"))))
	if recLaunchUnbound.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 unbound launch, got %d %s", recLaunchUnbound.Code, recLaunchUnbound.Body.String())
	}

	desktopBody, _ := json.Marshal(map[string]any{
		"name": "桌面客户端", "platform": "claude", "profile_id": profID, "launch_method": "claude_desktop",
	})
	recDesktop := httptest.NewRecorder()
	srv.mux.ServeHTTP(recDesktop, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", bytes.NewReader(desktopBody)))
	if recDesktop.Code != http.StatusOK {
		t.Fatalf("create desktop account: %d %s", recDesktop.Code, recDesktop.Body.String())
	}
	var desktop struct {
		Account struct {
			ID          string `json:"id"`
			LaunchReady bool   `json:"launch_ready"`
		} `json:"account"`
	}
	if err := json.Unmarshal(recDesktop.Body.Bytes(), &desktop); err != nil {
		t.Fatal(err)
	}
	if desktop.Account.LaunchReady {
		t.Fatal("claude desktop must not be launch ready")
	}
	srv.profiles.coreAliveCheck = func(env) bool { return true }
	recDesktopLaunch := httptest.NewRecorder()
	srv.mux.ServeHTTP(recDesktopLaunch, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+desktop.Account.ID+"/launch", bytes.NewReader([]byte("{}"))))
	if recDesktopLaunch.Code != http.StatusConflict {
		t.Fatalf("expected 409 for unverified client launch, got %d %s", recDesktopLaunch.Code, recDesktopLaunch.Body.String())
	}

	recDown := httptest.NewRecorder()
	srv.profiles.coreAliveCheck = func(env) bool { return false }
	srv.mux.ServeHTTP(recDown, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+acctID+"/launch", bytes.NewReader([]byte("{}"))))
	if recDown.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when core down, got %d %s", recDown.Code, recDown.Body.String())
	}

	srv.profiles.coreAliveCheck = func(env) bool { return true }
	srv.profiles.probeOpts = exitgate.ProbeOptions{
		Endpoints:        []exitgate.ProbeEndpoint{{URL: probeSrv.URL, Kind: "country_is"}},
		Timeout:          5 * time.Second,
		AllowHTTPForTest: true,
	}
	recDeny := httptest.NewRecorder()
	srv.mux.ServeHTTP(recDeny, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+acctID+"/launch", bytes.NewReader([]byte("{}"))))
	if recDeny.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on exit mismatch, got %d %s", recDeny.Code, recDeny.Body.String())
	}
	if strings.Contains(recDeny.Body.String(), prof.Auth.Password) {
		t.Fatal("security violation: launch denial leaked password")
	}
	if !strings.Contains(recDeny.Body.String(), `"steps"`) {
		t.Fatal("blocked launch must return stepwise results")
	}
	if srv.profiles.mgr.IsRunning(profID) {
		t.Fatal("browser must not start when precheck fails")
	}

	probeCountry.Store("US")
	recLaunch := httptest.NewRecorder()
	srv.mux.ServeHTTP(recLaunch, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+acctID+"/launch", bytes.NewReader([]byte("{}"))))
	if recLaunch.Code != http.StatusOK {
		t.Fatalf("launch failed: %d %s", recLaunch.Code, recLaunch.Body.String())
	}
	if strings.Contains(recLaunch.Body.String(), prof.Auth.Password) {
		t.Fatal("security violation: launch response leaked password")
	}
	recStop := httptest.NewRecorder()
	srv.mux.ServeHTTP(recStop, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+acctID+"/stop", bytes.NewReader([]byte("{}"))))
	if recStop.Code != http.StatusOK {
		t.Fatalf("stop failed: %d %s", recStop.Code, recStop.Body.String())
	}
}

func TestAIAccountLaunchProbesWhenExitPolicyDisabled(t *testing.T) {
	cfgRoot, _, chainID := setupProfilesTestEnv(t)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	probeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "probe down", http.StatusBadGateway)
	}))
	defer probeSrv.Close()

	srv := NewServer(":0")
	profID := createAITestProfile(t, srv, chainID, port, map[string]any{"enabled": false})
	disk, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	prof, _, ok := disk.FindProfile(profID)
	if !ok {
		t.Fatal("missing profile")
	}
	if prof.ExitPolicy.Enabled {
		t.Fatal("expected exit policy disabled")
	}

	createBody, _ := json.Marshal(map[string]any{
		"name": "日常助理", "platform": "chatgpt", "profile_id": profID, "launch_method": "browser",
	})
	recCreate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", bytes.NewReader(createBody)))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create: %d %s", recCreate.Code, recCreate.Body.String())
	}
	var created struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	srv.profiles.coreAliveCheck = func(env) bool { return true }
	srv.profiles.probeOpts = exitgate.ProbeOptions{
		Endpoints:        []exitgate.ProbeEndpoint{{URL: probeSrv.URL, Kind: "country_is"}},
		Timeout:          2 * time.Second,
		AllowHTTPForTest: true,
	}

	recLaunch := httptest.NewRecorder()
	srv.mux.ServeHTTP(recLaunch, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+created.Account.ID+"/launch", bytes.NewReader([]byte("{}"))))
	if recLaunch.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when policy disabled but network probe fails, got %d %s", recLaunch.Code, recLaunch.Body.String())
	}
	if strings.Contains(recLaunch.Body.String(), prof.Auth.Password) {
		t.Fatal("security violation: disabled-policy launch leaked password")
	}
	if srv.profiles.mgr.IsRunning(profID) {
		t.Fatal("must not launch when network precheck fails")
	}
}

func assertAIAccountAPINoSecretsOrPaths(t *testing.T, body, cfgRoot, stateRoot, password, username string) {
	t.Helper()
	assertAIAccountAPINoSecretsOrPathsMode(t, body, cfgRoot, stateRoot, password, username, true)
}

func assertAIAccountAPINoSecretsOrPathsMode(t *testing.T, body, cfgRoot, stateRoot, password, username string, scanFieldNames bool) {
	t.Helper()
	lower := strings.ToLower(body)
	for _, leak := range []string{password, username, "global_secret_password", "node_secret_password"} {
		if leak != "" && strings.Contains(body, leak) {
			t.Fatalf("security violation: AI account API leaked secret %q in %s", leak, body)
		}
	}
	if scanFieldNames {
		for _, key := range []string{`"password"`, `"token"`, `"email"`, `"api_key"`, `"proxy_url"`, `"browser_dir"`, `"user_data_dir"`, `"profile_path"`} {
			if strings.Contains(lower, key) {
				t.Fatalf("security violation: AI account API exposed forbidden field %s in %s", key, body)
			}
		}
	}
	browserDir := paths.ProfileBrowserDir(stateRoot, "prof_placeholder")
	pathNeedles := []string{
		cfgRoot,
		stateRoot,
		filepath.Dir(cfgRoot),
		filepath.ToSlash(cfgRoot),
		filepath.ToSlash(stateRoot),
		filepath.Dir(browserDir),
		"user-data-dir",
	}
	for _, needle := range pathNeedles {
		if needle != "" && strings.Contains(body, needle) {
			t.Fatalf("security violation: AI account API leaked local path %q in %s", needle, body)
		}
	}
}

func TestAIAccountAPIOmitsSecretsAndLocalPaths(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROXYCTL_TEST_FAKE_BROWSER", "1")
	t.Setenv("PROXYCTL_BROWSER_PATH", exe)

	cfgRoot, stateRoot, chainID := setupProfilesTestEnv(t)

	probeCountry := "US"
	probeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ip":"198.51.100.77","country":"`+probeCountry+`"}`)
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
	profID := createAITestProfile(t, srv, chainID, proxyPort, map[string]any{
		"enabled": true, "allowed_countries": []string{"US"}, "timeout_sec": 5,
	})
	disk, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	prof, _, ok := disk.FindProfile(profID)
	if !ok {
		t.Fatal("profile missing")
	}
	expectedAuth.Store("Basic " + base64.StdEncoding.EncodeToString([]byte(prof.Auth.Username+":"+prof.Auth.Password)))
	browserDir := paths.ProfileBrowserDir(stateRoot, profID)

	createBody, _ := json.Marshal(map[string]any{
		"name": "工作主账号", "platform": "claude", "plan": "Max",
		"profile_id": profID, "launch_method": "browser",
	})
	recCreate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", bytes.NewReader(createBody)))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create: %d %s", recCreate.Code, recCreate.Body.String())
	}
	assertAIAccountAPINoSecretsOrPaths(t, recCreate.Body.String(), cfgRoot, stateRoot, prof.Auth.Password, prof.Auth.Username)
	if strings.Contains(recCreate.Body.String(), browserDir) {
		t.Fatal("security violation: create leaked profile browser directory")
	}
	var created struct {
		Account struct {
			ID          string `json:"id"`
			ChainID     string `json:"chain_id"`
			ChainName   string `json:"chain_name"`
			ChainValid  bool   `json:"chain_valid"`
			LoginStatus string `json:"login_status"`
		} `json:"account"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Account.LoginStatus != store.AIAccountLoginStatusClientConfirm {
		t.Fatalf("login_status=%q", created.Account.LoginStatus)
	}
	if created.Account.ChainID != chainID || created.Account.ChainName != "us-chain" || !created.Account.ChainValid {
		t.Fatalf("expected bound chain on create, got %+v", created.Account)
	}

	for _, leak := range []map[string]any{
		{"name": "path-leak", "platform": "claude", "browser_dir": browserDir},
		{"name": "path-leak2", "platform": "claude", "profile_path": cfgRoot},
		{"name": "mail", "platform": "claude", "email": "user@example.com"},
		{"name": "tok", "platform": "claude", "token": "secret-token"},
	} {
		raw, _ := json.Marshal(leak)
		rec := httptest.NewRecorder()
		srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", bytes.NewReader(raw)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for forbidden field, got %d %s", rec.Code, rec.Body.String())
		}
		assertAIAccountAPINoSecretsOrPathsMode(t, rec.Body.String(), cfgRoot, stateRoot, prof.Auth.Password, prof.Auth.Username, false)
	}

	updateBody, _ := json.Marshal(map[string]any{
		"name": "工作主账号", "platform": "claude", "plan": "Pro",
		"profile_id": profID, "launch_method": "browser",
	})
	recUpdate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recUpdate, httptest.NewRequest(http.MethodPut, "/api/ai-accounts/"+created.Account.ID, bytes.NewReader(updateBody)))
	if recUpdate.Code != http.StatusOK {
		t.Fatalf("update: %d %s", recUpdate.Code, recUpdate.Body.String())
	}
	assertAIAccountAPINoSecretsOrPaths(t, recUpdate.Body.String(), cfgRoot, stateRoot, prof.Auth.Password, prof.Auth.Username)

	srv.profiles.coreAliveCheck = func(env) bool { return true }
	srv.profiles.probeOpts = exitgate.ProbeOptions{
		Endpoints:        []exitgate.ProbeEndpoint{{URL: probeSrv.URL, Kind: "country_is"}},
		Timeout:          5 * time.Second,
		AllowHTTPForTest: true,
	}

	recPreflight := httptest.NewRecorder()
	srv.mux.ServeHTTP(recPreflight, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+created.Account.ID+"/preflight", bytes.NewReader([]byte("{}"))))
	if recPreflight.Code != http.StatusOK {
		t.Fatalf("preflight: %d %s", recPreflight.Code, recPreflight.Body.String())
	}
	assertAIAccountAPINoSecretsOrPaths(t, recPreflight.Body.String(), cfgRoot, stateRoot, prof.Auth.Password, prof.Auth.Username)
	if strings.Contains(recPreflight.Body.String(), "198.51.100.77") {
		t.Fatal("AI account preflight must not return a full egress IP")
	}

	codeBody, _ := json.Marshal(map[string]any{
		"name": "编程助手", "platform": "claude", "profile_id": profID, "launch_method": "claude_code",
	})
	recCode := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCode, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", bytes.NewReader(codeBody)))
	if recCode.Code != http.StatusOK {
		t.Fatalf("create claude code account: %d %s", recCode.Code, recCode.Body.String())
	}
	var codeAcct struct {
		Account struct {
			ID          string `json:"id"`
			LaunchReady bool   `json:"launch_ready"`
		} `json:"account"`
	}
	if err := json.Unmarshal(recCode.Body.Bytes(), &codeAcct); err != nil {
		t.Fatal(err)
	}
	if codeAcct.Account.LaunchReady {
		t.Fatal("claude code must not be launch ready")
	}
	recCodeLaunch := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCodeLaunch, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+codeAcct.Account.ID+"/launch", bytes.NewReader([]byte("{}"))))
	if recCodeLaunch.Code != http.StatusConflict {
		t.Fatalf("expected 409 for claude code launch, got %d %s", recCodeLaunch.Code, recCodeLaunch.Body.String())
	}
	if !strings.Contains(recCodeLaunch.Body.String(), `"steps"`) {
		t.Fatal("refused claude code launch must return stepwise results")
	}
	assertAIAccountAPINoSecretsOrPaths(t, recCodeLaunch.Body.String(), cfgRoot, stateRoot, prof.Auth.Password, prof.Auth.Username)

	recLaunch := httptest.NewRecorder()
	srv.mux.ServeHTTP(recLaunch, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+created.Account.ID+"/launch", bytes.NewReader([]byte("{}"))))
	if recLaunch.Code != http.StatusOK {
		t.Fatalf("launch: %d %s", recLaunch.Code, recLaunch.Body.String())
	}
	assertAIAccountAPINoSecretsOrPaths(t, recLaunch.Body.String(), cfgRoot, stateRoot, prof.Auth.Password, prof.Auth.Username)
	if strings.Contains(recLaunch.Body.String(), browserDir) || strings.Contains(recLaunch.Body.String(), "198.51.100.77") {
		t.Fatal("security violation: launch leaked local path or full egress IP")
	}

	recList := httptest.NewRecorder()
	srv.mux.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/api/ai-accounts", nil))
	if recList.Code != http.StatusOK {
		t.Fatalf("list: %d %s", recList.Code, recList.Body.String())
	}
	assertAIAccountAPINoSecretsOrPaths(t, recList.Body.String(), cfgRoot, stateRoot, prof.Auth.Password, prof.Auth.Username)
	if strings.Contains(recList.Body.String(), browserDir) || strings.Contains(recList.Body.String(), "198.51.100.77") {
		t.Fatal("security violation: list leaked local path or full egress IP")
	}

	recStop := httptest.NewRecorder()
	srv.mux.ServeHTTP(recStop, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+created.Account.ID+"/stop", bytes.NewReader([]byte("{}"))))
	if recStop.Code != http.StatusOK {
		t.Fatalf("stop: %d %s", recStop.Code, recStop.Body.String())
	}
	assertAIAccountAPINoSecretsOrPaths(t, recStop.Body.String(), cfgRoot, stateRoot, prof.Auth.Password, prof.Auth.Username)
}

func TestAIAccountBoundIPMismatchOmitsFullIPs(t *testing.T) {
	cfgRoot, stateRoot, chainID := setupProfilesTestEnv(t)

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
	profID := createAITestProfile(t, srv, chainID, proxyPort, map[string]any{
		"enabled": true, "bound_ipv4": boundIP, "allowed_countries": []string{"US"}, "timeout_sec": 5,
	})
	disk, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	prof, _, ok := disk.FindProfile(profID)
	if !ok {
		t.Fatal("profile missing")
	}
	expectedAuth.Store("Basic " + base64.StdEncoding.EncodeToString([]byte(prof.Auth.Username+":"+prof.Auth.Password)))

	createBody, _ := json.Marshal(map[string]any{
		"name": "绑定出口账号", "platform": "claude", "profile_id": profID, "launch_method": "browser",
	})
	recCreate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", bytes.NewReader(createBody)))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create: %d %s", recCreate.Code, recCreate.Body.String())
	}
	var created struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	srv.profiles.coreAliveCheck = func(env) bool { return true }
	srv.profiles.probeOpts = exitgate.ProbeOptions{
		Endpoints:        []exitgate.ProbeEndpoint{{URL: probeSrv.URL, Kind: "country_is"}},
		Timeout:          5 * time.Second,
		AllowHTTPForTest: true,
	}

	assertNoFullExitIPs := func(label, body string) {
		t.Helper()
		assertAIAccountAPINoSecretsOrPaths(t, body, cfgRoot, stateRoot, prof.Auth.Password, prof.Auth.Username)
		for _, ip := range []string{probeIP, boundIP} {
			if strings.Contains(body, ip) {
				t.Fatalf("security violation: %s leaked full IP %s: %s", label, ip, body)
			}
		}
	}

	recPreflight := httptest.NewRecorder()
	srv.mux.ServeHTTP(recPreflight, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+created.Account.ID+"/preflight", bytes.NewReader([]byte("{}"))))
	if recPreflight.Code != http.StatusOK {
		t.Fatalf("preflight: %d %s", recPreflight.Code, recPreflight.Body.String())
	}
	assertNoFullExitIPs("preflight", recPreflight.Body.String())

	recLaunch := httptest.NewRecorder()
	srv.mux.ServeHTTP(recLaunch, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+created.Account.ID+"/launch", bytes.NewReader([]byte("{}"))))
	if recLaunch.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on bound IP mismatch, got %d %s", recLaunch.Code, recLaunch.Body.String())
	}
	assertNoFullExitIPs("launch denial", recLaunch.Body.String())

	recList := httptest.NewRecorder()
	srv.mux.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/api/ai-accounts", nil))
	if recList.Code != http.StatusOK {
		t.Fatalf("list: %d %s", recList.Code, recList.Body.String())
	}
	assertNoFullExitIPs("list", recList.Body.String())
}

func TestAIAccountWorkbenchRecordsStayRedacted(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROXYCTL_TEST_FAKE_BROWSER", "1")
	t.Setenv("PROXYCTL_BROWSER_PATH", exe)

	cfgRoot, stateRoot, chainID := setupProfilesTestEnv(t)

	var probeCountry atomic.Value
	probeCountry.Store("DE")
	probeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		cc, _ := probeCountry.Load().(string)
		_, _ = io.WriteString(w, `{"ip":"198.51.100.77","country":"`+cc+`"}`)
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
	profID := createAITestProfile(t, srv, chainID, proxyPort, map[string]any{
		"enabled": true, "allowed_countries": []string{"US"}, "timeout_sec": 5,
	})
	disk, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	prof, _, ok := disk.FindProfile(profID)
	if !ok {
		t.Fatal("profile missing")
	}
	expectedAuth.Store("Basic " + base64.StdEncoding.EncodeToString([]byte(prof.Auth.Username+":"+prof.Auth.Password)))

	createBody, _ := json.Marshal(map[string]any{
		"name": "工作主账号", "platform": "claude", "profile_id": profID, "launch_method": "browser",
	})
	recCreate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", bytes.NewReader(createBody)))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create: %d %s", recCreate.Code, recCreate.Body.String())
	}
	var created struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	unboundBody, _ := json.Marshal(map[string]any{"name": "未绑定", "platform": "chatgpt"})
	recUnbound := httptest.NewRecorder()
	srv.mux.ServeHTTP(recUnbound, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", bytes.NewReader(unboundBody)))
	if recUnbound.Code != http.StatusOK {
		t.Fatalf("create unbound: %d %s", recUnbound.Code, recUnbound.Body.String())
	}
	var unbound struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	if err := json.Unmarshal(recUnbound.Body.Bytes(), &unbound); err != nil {
		t.Fatal(err)
	}
	recUnboundPre := httptest.NewRecorder()
	srv.mux.ServeHTTP(recUnboundPre, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+unbound.Account.ID+"/preflight", bytes.NewReader([]byte("{}"))))
	if recUnboundPre.Code != http.StatusBadRequest {
		t.Fatalf("unbound preflight: %d %s", recUnboundPre.Code, recUnboundPre.Body.String())
	}

	codeBody, _ := json.Marshal(map[string]any{
		"name": "编程助手", "platform": "claude", "profile_id": profID, "launch_method": "claude_code",
	})
	recCode := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCode, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", bytes.NewReader(codeBody)))
	if recCode.Code != http.StatusOK {
		t.Fatalf("create claude code: %d %s", recCode.Code, recCode.Body.String())
	}
	var codeAcct struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	if err := json.Unmarshal(recCode.Body.Bytes(), &codeAcct); err != nil {
		t.Fatal(err)
	}

	srv.profiles.coreAliveCheck = func(env) bool { return true }
	srv.profiles.probeOpts = exitgate.ProbeOptions{
		Endpoints:        []exitgate.ProbeEndpoint{{URL: probeSrv.URL, Kind: "country_is"}},
		Timeout:          5 * time.Second,
		AllowHTTPForTest: true,
	}

	recCodeLaunch := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCodeLaunch, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+codeAcct.Account.ID+"/launch", bytes.NewReader([]byte("{}"))))
	if recCodeLaunch.Code != http.StatusConflict {
		t.Fatalf("claude code launch must stay refused: %d %s", recCodeLaunch.Code, recCodeLaunch.Body.String())
	}

	recDeny := httptest.NewRecorder()
	srv.mux.ServeHTTP(recDeny, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+created.Account.ID+"/launch", bytes.NewReader([]byte("{}"))))
	if recDeny.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on exit mismatch, got %d %s", recDeny.Code, recDeny.Body.String())
	}

	probeCountry.Store("US")
	recPre := httptest.NewRecorder()
	srv.mux.ServeHTTP(recPre, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+created.Account.ID+"/preflight", bytes.NewReader([]byte("{}"))))
	if recPre.Code != http.StatusOK {
		t.Fatalf("preflight: %d %s", recPre.Code, recPre.Body.String())
	}

	recLaunch := httptest.NewRecorder()
	srv.mux.ServeHTTP(recLaunch, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+created.Account.ID+"/launch", bytes.NewReader([]byte("{}"))))
	if recLaunch.Code != http.StatusOK {
		t.Fatalf("launch: %d %s", recLaunch.Code, recLaunch.Body.String())
	}
	t.Cleanup(func() {
		recStop := httptest.NewRecorder()
		srv.mux.ServeHTTP(recStop, httptest.NewRequest(http.MethodPost, "/api/ai-accounts/"+created.Account.ID+"/stop", bytes.NewReader([]byte("{}"))))
	})

	recWB := httptest.NewRecorder()
	srv.mux.ServeHTTP(recWB, httptest.NewRequest(http.MethodGet, "/api/ai-accounts/workbench", nil))
	if recWB.Code != http.StatusOK {
		t.Fatalf("workbench: %d %s", recWB.Code, recWB.Body.String())
	}
	body := recWB.Body.String()
	assertAIAccountAPINoSecretsOrPaths(t, body, cfgRoot, stateRoot, prof.Auth.Password, prof.Auth.Username)
	if strings.Contains(body, "198.51.100.77") {
		t.Fatal("workbench must not return a full egress IP")
	}
	if strings.Contains(strings.ToLower(body), "user@example.com") {
		t.Fatal("workbench must not return email")
	}

	var wb struct {
		AccountCount int `json:"account_count"`
		ProfileCount int `json:"profile_count"`
		Records      []struct {
			Kind   string `json:"kind"`
			Status string `json:"status"`
			Title  string `json:"title"`
			Reason string `json:"reason"`
		} `json:"records"`
	}
	if err := json.Unmarshal(recWB.Body.Bytes(), &wb); err != nil {
		t.Fatal(err)
	}
	if wb.AccountCount < 3 || wb.ProfileCount < 1 {
		t.Fatalf("workbench summary incomplete: %+v", wb)
	}
	kinds := map[string]bool{}
	for _, rec := range wb.Records {
		kinds[rec.Kind] = true
		if strings.Contains(rec.Reason, "198.51.100.77") {
			t.Fatal("run record leaked a full IP")
		}
	}
	for _, kind := range []string{"preflight", "blocked_launch", "start"} {
		if !kinds[kind] {
			t.Fatalf("workbench missing %s records: %+v", kind, wb.Records)
		}
	}
}
