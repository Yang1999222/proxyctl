package api

import (
	"bytes"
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

func TestProfileSupportedAreaEnforcedOnPreflightAndLaunch(t *testing.T) {
	cfgRoot, _, chainID := setupProfilesTestEnv(t)

	const egressIP = "198.51.100.77"
	var probeCountry atomic.Value
	probeCountry.Store("RU")
	probeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		cc, _ := probeCountry.Load().(string)
		body, _ := json.Marshal(map[string]string{"ip": egressIP, "country": cc})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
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

	srv := NewServer(":0")
	createBody, _ := json.Marshal(map[string]any{
		"name":     "supported-area",
		"chain_id": chainID,
		"port":     proxyPort,
		"exit_policy": map[string]any{
			"enabled":                true,
			"require_supported_area": true,
			"timeout_sec":            5,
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
	if !store.RequireSupportedAreaEnabled(prof.ExitPolicy) {
		t.Fatal("require_supported_area was not persisted")
	}
	expectedAuth.Store("Basic " + base64.StdEncoding.EncodeToString([]byte(prof.Auth.Username+":"+prof.Auth.Password)))

	srv.profiles.coreAliveCheck = func(env) bool { return true }
	srv.profiles.probeOpts = exitgate.ProbeOptions{
		Endpoints:        []exitgate.ProbeEndpoint{{URL: probeSrv.URL, Kind: "country_is"}},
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
		if strings.Contains(out.Error, egressIP) || strings.Contains(out.Gate.Reason, egressIP) {
			t.Fatalf("%s reason leaked full egress IP: error=%q reason=%q", action, out.Error, out.Gate.Reason)
		}
		return rec, out
	}

	cases := []struct {
		name        string
		country     string
		reasonStart string
		unknown     bool
	}{
		{name: "unsupported", country: "RU", reasonStart: exitgate.ReasonUnsupportedRegion + ":"},
		{name: "unsupported-lowercase", country: " ru ", reasonStart: exitgate.ReasonUnsupportedRegion + ":"},
		{name: "unknown", country: "", reasonStart: exitgate.ReasonSupportedAreaUnknown + ":", unknown: true},
	}
	for _, tc := range cases {
		probeCountry.Store(tc.country)

		recPre, pre := post("preflight")
		if recPre.Code != http.StatusOK {
			t.Fatalf("%s: preflight status=%d body=%s", tc.name, recPre.Code, recPre.Body.String())
		}
		if pre.Gate.Allowed || pre.Gate.Unknown != tc.unknown || !strings.HasPrefix(pre.Gate.Reason, tc.reasonStart) {
			t.Fatalf("%s: unexpected preflight gate: %+v", tc.name, pre.Gate)
		}

		recLaunch, launch := post("launch")
		if recLaunch.Code != http.StatusForbidden {
			t.Fatalf("%s: expected 403, got %d body=%s", tc.name, recLaunch.Code, recLaunch.Body.String())
		}
		if !strings.HasPrefix(launch.Error, tc.reasonStart) || launch.Gate.Allowed || launch.Gate.Unknown != tc.unknown {
			t.Fatalf("%s: unexpected launch denial: %+v", tc.name, launch)
		}
		if srv.profiles.mgr.IsRunning(profID) {
			t.Fatalf("%s: browser must not be running after denial", tc.name)
		}
	}

	probeCountry.Store("us")
	recPre, pre := post("preflight")
	if recPre.Code != http.StatusOK || !pre.Gate.Allowed {
		t.Fatalf("supported country preflight must pass: %d %+v", recPre.Code, pre.Gate)
	}
}
