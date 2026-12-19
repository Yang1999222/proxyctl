package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/exitgate"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func doProfileJSON(t *testing.T, srv *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(method, target, bytes.NewReader(b)))
	return rec
}

type presetProfileResp struct {
	Profile struct {
		ID         string `json:"id"`
		Preset     string `json:"preset"`
		ExitPolicy struct {
			Enabled              bool  `json:"enabled"`
			RequireSupportedArea *bool `json:"require_supported_area"`
		} `json:"exit_policy"`
	} `json:"profile"`
}

func decodePresetProfile(t *testing.T, rec *httptest.ResponseRecorder) presetProfileResp {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out presetProfileResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func storedProfile(t *testing.T, cfgRoot, id string) store.BrowserProfile {
	t.Helper()
	st, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	p, _, ok := st.FindProfile(id)
	if !ok {
		t.Fatalf("profile %s not found in store", id)
	}
	return p
}

func assertNoProfileSecret(t *testing.T, rec *httptest.ResponseRecorder, p store.BrowserProfile) {
	t.Helper()
	if p.Auth.Password == "" || strings.Contains(rec.Body.String(), p.Auth.Password) {
		t.Fatal("security violation: profile response leaked password")
	}
	if p.Auth.Username == "" || strings.Contains(rec.Body.String(), p.Auth.Username) {
		t.Fatal("security violation: profile response leaked username")
	}
	if strings.Contains(rec.Body.String(), "node_secret_password") || strings.Contains(rec.Body.String(), "global_secret_password") {
		t.Fatal("security violation: profile response leaked node/global credentials")
	}
}

func TestProfileAIPresetDefaultsRequireSupportedArea(t *testing.T) {
	cfgRoot, _, chainID := setupProfilesTestEnv(t)
	srv := NewServer(":0")

	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{name: "ai-no-policy", body: map[string]any{"preset": "ai"}},
		{name: "ai-policy-without-flag", body: map[string]any{
			"preset":      " AI ",
			"exit_policy": map[string]any{"enabled": true, "allowed_countries": []string{"US"}, "timeout_sec": 5},
		}},
	} {
		tc.body["name"] = tc.name
		tc.body["chain_id"] = chainID
		tc.body["apply"] = false
		rec := doProfileJSON(t, srv, http.MethodPost, "/api/profiles", tc.body)
		out := decodePresetProfile(t, rec)
		if out.Profile.Preset != store.ProfilePresetAI {
			t.Fatalf("%s: preset=%q", tc.name, out.Profile.Preset)
		}
		if rsa := out.Profile.ExitPolicy.RequireSupportedArea; rsa == nil || !*rsa || !out.Profile.ExitPolicy.Enabled {
			t.Fatalf("%s: response exit_policy must enable require_supported_area: %s", tc.name, rec.Body.String())
		}
		p := storedProfile(t, cfgRoot, out.Profile.ID)
		if p.Preset != store.ProfilePresetAI || !store.RequireSupportedAreaEnabled(p.ExitPolicy) {
			t.Fatalf("%s: stored preset=%q policy=%+v", tc.name, p.Preset, p.ExitPolicy)
		}
		assertNoProfileSecret(t, rec, p)
	}

	recList := httptest.NewRecorder()
	srv.mux.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/api/profiles", nil))
	if recList.Code != http.StatusOK || !strings.Contains(recList.Body.String(), `"preset":"ai"`) {
		t.Fatalf("list must project preset: %d %s", recList.Code, recList.Body.String())
	}
	st, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range st.Profiles {
		if strings.Contains(recList.Body.String(), p.Auth.Password) {
			t.Fatal("security violation: list leaked profile password")
		}
	}
}

func TestProfileWithoutPresetKeepsSupportedAreaOff(t *testing.T) {
	cfgRoot, _, chainID := setupProfilesTestEnv(t)
	srv := NewServer(":0")

	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{name: "no-preset-default-policy", body: map[string]any{}},
		{name: "no-preset-explicit-policy", body: map[string]any{"exit_policy": map[string]any{"enabled": true, "timeout_sec": 5}}},
		{name: "empty-preset", body: map[string]any{"preset": ""}},
	} {
		tc.body["name"] = tc.name
		tc.body["chain_id"] = chainID
		tc.body["apply"] = false
		rec := doProfileJSON(t, srv, http.MethodPost, "/api/profiles", tc.body)
		out := decodePresetProfile(t, rec)
		if out.Profile.Preset != "" || out.Profile.ExitPolicy.RequireSupportedArea != nil {
			t.Fatalf("%s: non-AI profile must not gain preset defaults: %s", tc.name, rec.Body.String())
		}
		p := storedProfile(t, cfgRoot, out.Profile.ID)
		if p.Preset != "" || p.ExitPolicy.RequireSupportedArea != nil {
			t.Fatalf("%s: stored preset=%q require=%v", tc.name, p.Preset, p.ExitPolicy.RequireSupportedArea)
		}
		assertNoProfileSecret(t, rec, p)
	}
}

func TestProfileAIPresetExplicitOptOutPersists(t *testing.T) {
	cfgRoot, _, chainID := setupProfilesTestEnv(t)
	srv := NewServer(":0")

	rec := doProfileJSON(t, srv, http.MethodPost, "/api/profiles", map[string]any{
		"name": "ai-opt-out", "chain_id": chainID, "preset": "ai", "apply": false,
		"exit_policy": map[string]any{"enabled": true, "require_supported_area": false},
	})
	out := decodePresetProfile(t, rec)
	if rsa := out.Profile.ExitPolicy.RequireSupportedArea; rsa == nil || *rsa {
		t.Fatalf("explicit opt-out at creation must be kept: %s", rec.Body.String())
	}
	optOutID := out.Profile.ID

	// An edit that omits the flag (older clients) must neither re-enable nor clear it.
	rec = doProfileJSON(t, srv, http.MethodPut, "/api/profiles/"+optOutID, map[string]any{
		"name": "ai-opt-out", "chain_id": chainID, "apply": false,
		"exit_policy": map[string]any{"enabled": true, "timeout_sec": 7},
	})
	decodePresetProfile(t, rec)
	p := storedProfile(t, cfgRoot, optOutID)
	if p.ExitPolicy.RequireSupportedArea == nil || *p.ExitPolicy.RequireSupportedArea || p.Preset != store.ProfilePresetAI {
		t.Fatalf("opt-out must persist across edits: preset=%q require=%v", p.Preset, p.ExitPolicy.RequireSupportedArea)
	}

	rec = doProfileJSON(t, srv, http.MethodPost, "/api/profiles", map[string]any{
		"name": "ai-on", "chain_id": chainID, "preset": "ai", "apply": false,
	})
	onID := decodePresetProfile(t, rec).Profile.ID

	rec = doProfileJSON(t, srv, http.MethodPut, "/api/profiles/"+onID, map[string]any{
		"name": "ai-on", "chain_id": chainID, "apply": false,
		"exit_policy": map[string]any{"enabled": true, "timeout_sec": 7},
	})
	decodePresetProfile(t, rec)
	if p := storedProfile(t, cfgRoot, onID); !store.RequireSupportedAreaEnabled(p.ExitPolicy) {
		t.Fatal("omitting require_supported_area on edit must not silently turn the check off")
	}

	rec = doProfileJSON(t, srv, http.MethodPut, "/api/profiles/"+onID, map[string]any{
		"name": "ai-on", "chain_id": chainID, "apply": false,
		"exit_policy": map[string]any{"enabled": true, "require_supported_area": false},
	})
	if out := decodePresetProfile(t, rec); out.Profile.ExitPolicy.RequireSupportedArea == nil || *out.Profile.ExitPolicy.RequireSupportedArea {
		t.Fatalf("explicit opt-out on edit must be honored: %s", rec.Body.String())
	}
	p = storedProfile(t, cfgRoot, onID)
	if p.ExitPolicy.RequireSupportedArea == nil || *p.ExitPolicy.RequireSupportedArea {
		t.Fatal("explicit opt-out on edit was not persisted")
	}
	assertNoProfileSecret(t, rec, p)
}

func TestProfileAIPresetRejectsBypass(t *testing.T) {
	_, _, chainID := setupProfilesTestEnv(t)
	srv := NewServer(":0")

	rec := doProfileJSON(t, srv, http.MethodPost, "/api/profiles", map[string]any{
		"name": "bogus", "chain_id": chainID, "preset": "residential", "apply": false,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown preset must be rejected, got %d %s", rec.Code, rec.Body.String())
	}

	rec = doProfileJSON(t, srv, http.MethodPost, "/api/profiles", map[string]any{
		"name": "ai-disabled", "chain_id": chainID, "preset": "ai", "apply": false,
		"exit_policy": map[string]any{"enabled": false},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("AI preset with disabled exit policy must be rejected, got %d %s", rec.Code, rec.Body.String())
	}

	rec = doProfileJSON(t, srv, http.MethodPost, "/api/profiles", map[string]any{
		"name": "plain", "chain_id": chainID, "apply": false,
	})
	plainID := decodePresetProfile(t, rec).Profile.ID
	rec = doProfileJSON(t, srv, http.MethodPut, "/api/profiles/"+plainID, map[string]any{
		"name": "plain", "chain_id": chainID, "preset": "ai", "apply": false,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("preset must be fixed at creation, got %d %s", rec.Code, rec.Body.String())
	}

	rec = doProfileJSON(t, srv, http.MethodPost, "/api/profiles", map[string]any{
		"name": "ai", "chain_id": chainID, "preset": "ai", "apply": false,
	})
	aiID := decodePresetProfile(t, rec).Profile.ID
	rec = doProfileJSON(t, srv, http.MethodPut, "/api/profiles/"+aiID, map[string]any{
		"name": "ai", "chain_id": chainID, "apply": false,
		"exit_policy": map[string]any{"enabled": false},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("disabling the exit policy must not bypass the AI supported-area check, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestProfileAIPresetLaunchRefusedOutsideSupportedArea(t *testing.T) {
	cfgRoot, _, chainID := setupProfilesTestEnv(t)

	const egressIP = "198.51.100.88"
	var probeCountry atomic.Value
	probeCountry.Store("CN")
	var ipinfoHits atomic.Int32
	probeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		cc, _ := probeCountry.Load().(string)
		body, _ := json.Marshal(map[string]string{"ip": egressIP, "country": cc})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	defer probeSrv.Close()
	ipinfoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		ipinfoHits.Add(1)
		http.Error(w, "unexpected", http.StatusInternalServerError)
	}))
	defer ipinfoSrv.Close()

	var expectedAuth atomic.Value
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want, _ := expectedAuth.Load().(string)
		if want == "" || r.Header.Get("Proxy-Authorization") != want {
			http.Error(w, "auth required", http.StatusProxyAuthRequired)
			return
		}
		resp, err := probeSrv.Client().Get(r.URL.String())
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
	rec := doProfileJSON(t, srv, http.MethodPost, "/api/profiles", map[string]any{
		"name": "ai-launch", "chain_id": chainID, "port": proxyPort, "preset": "ai", "apply": false,
		"exit_policy": map[string]any{"enabled": true, "timeout_sec": 5},
	})
	profID := decodePresetProfile(t, rec).Profile.ID
	prof := storedProfile(t, cfgRoot, profID)
	if !store.RequireSupportedAreaEnabled(prof.ExitPolicy) {
		t.Fatal("AI preset profile must store require_supported_area=true")
	}
	expectedAuth.Store("Basic " + base64.StdEncoding.EncodeToString([]byte(prof.Auth.Username+":"+prof.Auth.Password)))

	srv.profiles.coreAliveCheck = func(env) bool { return true }
	srv.profiles.probeOpts = exitgate.ProbeOptions{
		Endpoints: []exitgate.ProbeEndpoint{
			{URL: probeSrv.URL, Kind: exitgate.KindCountryIs},
			{URL: ipinfoSrv.URL, Kind: exitgate.KindIPInfo},
		},
		Timeout:          5 * time.Second,
		AllowHTTPForTest: true,
	}

	type gateResp struct {
		Error string              `json:"error"`
		Gate  exitgate.GateResult `json:"gate"`
	}
	post := func(action string) (*httptest.ResponseRecorder, gateResp) {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/profiles/"+profID+"/"+action, bytes.NewReader([]byte("{}"))))
		var out gateResp
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s decode: %v body=%s", action, err, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), prof.Auth.Password) {
			t.Fatalf("security violation: %s response leaked password", action)
		}
		if strings.Contains(rec.Body.String(), prof.Auth.Username) {
			t.Fatalf("security violation: %s response leaked username", action)
		}
		return rec, out
	}

	for _, tc := range []struct {
		name, country, reasonStart string
		unknown                    bool
	}{
		{name: "cn", country: "CN", reasonStart: exitgate.ReasonUnsupportedRegion + ":"},
		{name: "non-listed", country: "XX", reasonStart: exitgate.ReasonUnsupportedRegion + ":"},
		{name: "unknown", country: "", reasonStart: exitgate.ReasonSupportedAreaUnknown + ":", unknown: true},
	} {
		probeCountry.Store(tc.country)

		recPre, pre := post("preflight")
		if recPre.Code != http.StatusOK || pre.Gate.Allowed || pre.Gate.Unknown != tc.unknown || !strings.HasPrefix(pre.Gate.Reason, tc.reasonStart) {
			t.Fatalf("%s: unexpected preflight: %d %+v", tc.name, recPre.Code, pre.Gate)
		}
		recLaunch, launch := post("launch")
		if recLaunch.Code != http.StatusForbidden || launch.Gate.Allowed || !strings.HasPrefix(launch.Error, tc.reasonStart) {
			t.Fatalf("%s: launch must be refused: %d %+v", tc.name, recLaunch.Code, launch)
		}
		if srv.profiles.mgr.IsRunning(profID) {
			t.Fatalf("%s: browser must not be running after denial", tc.name)
		}
	}

	probeCountry.Store("US")
	if recPre, pre := post("preflight"); recPre.Code != http.StatusOK || !pre.Gate.Allowed {
		t.Fatalf("supported country must pass: %d %+v", recPre.Code, pre.Gate)
	}
	if n := ipinfoHits.Load(); n != 0 {
		t.Fatalf("non-UA exits must not query ipinfo, got %d hits", n)
	}
}

func TestExitSupervisorBreaksAIPresetProfileOutsideSupportedArea(t *testing.T) {
	e := newSupervisedEnv(t)
	rec := doProfileJSON(t, e.srv, http.MethodPost, "/api/profiles", map[string]any{
		"name": "ai-supervised", "chain_id": e.chainID, "browser": "auto", "preset": "ai", "apply": false,
		"exit_policy": map[string]any{"enabled": true, "monitor_interval_sec": 30, "timeout_sec": 5},
	})
	id := decodePresetProfile(t, rec).Profile.ID
	e.launch(t, id)
	e.prober.set(false, exitgate.Observation{OK: true, EgressIP: "203.0.113.30", Country: "XX", LatencyMS: 10})

	e.srv.StartExitSupervisor(context.Background())

	waitUntilAPI(t, 5*time.Second, "unsupported_region break persisted", func() bool {
		cb := activeBreak(t, e.stateRoot, id)
		return cb != nil && cb.Violation == exitgate.ReasonUnsupportedRegion
	})
	waitUntilAPI(t, 5*time.Second, "bridge locked", func() bool { return e.srv.profiles.mgr.Locked(id) })
}
