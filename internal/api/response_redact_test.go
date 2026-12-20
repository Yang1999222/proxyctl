package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
	"github.com/Yang1999222/proxyctl/internal/testsandbox"
)

func TestExitRedactsRawAuthNodePasswordAndSubscriptionURL(t *testing.T) {
	const (
		authUser = "exit-auth-user-must-not-leak"
		authPass = "exit-auth-pass-must-not-leak"
		nodeUser = "exit-node-user-must-not-leak"
		nodePass = "exit-node-pass-must-not-leak"
		subToken = "exit-sub-token-must-not-leak"
	)
	subURL := "https://sub.example/api/v1/client/subscribe?token=" + subToken

	srv := NewInProcessServer()
	srv.mux.HandleFunc("GET /api/test-exit-raw", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"auth": store.Auth{Username: authUser, Password: authPass},
			"node": store.Node{
				ID: "n1", Name: "hk", Type: "vmess",
				Config: map[string]any{"server": "203.0.113.10", "username": nodeUser, "password": nodePass},
			},
			"source": store.Source{
				ID: "s1", Name: "paid", Kind: store.SourceKindURL, URL: subURL,
				Nodes: []store.Node{},
			},
		})
	})
	srv.mux.HandleFunc("GET /api/test-exit-raw-bytes", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"auth":{"username":"` + authUser + `","password":"` + authPass + `"},"url":"` + subURL + `"}`))
	})

	h := srv.Handler()
	for _, path := range []string{"/api/test-exit-raw", "/api/test-exit-raw-bytes"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", path, rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		for _, leak := range []string{authUser, authPass, nodeUser, nodePass, subToken, subURL, "https://sub.example"} {
			if strings.Contains(body, leak) {
				t.Fatalf("security violation: %s leaked %q: %s", path, leak, body)
			}
		}
	}
}

func TestExitWriteErrScrubsSecretURL(t *testing.T) {
	const token = "exit-err-token-must-not-leak"
	secret := "https://sub.example/subscribe?token=" + token
	srv := NewInProcessServer()
	srv.mux.HandleFunc("GET /api/test-exit-err", func(w http.ResponseWriter, _ *http.Request) {
		writeErr(w, http.StatusBadRequest, errors.New(`Get "`+secret+`": dial tcp`))
	})

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/test-exit-err", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, token) || strings.Contains(body, secret) || strings.Contains(body, "https://sub.example") {
		t.Fatalf("security violation: writeErr leaked subscription URL: %s", body)
	}
}

func TestExitPlaintextCopyEndpointsAndDeniedPaths(t *testing.T) {
	cfgRoot, stateRoot, _ := testsandbox.Setenv(t)
	if err := paths.EnsureDirs(cfgRoot, stateRoot); err != nil {
		t.Fatal(err)
	}
	const (
		localUser = "exit-local-user"
		localPass = "exit-local-pass-must-copy"
	)
	st := store.NewEmpty()
	st.Port = store.DefaultPort
	st.Auth = store.Auth{Username: localUser, Password: localPass}
	if err := st.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), 0); err != nil {
		t.Fatal(err)
	}

	srv := NewInProcessServer()
	h := srv.Handler()

	recPost := httptest.NewRecorder()
	h.ServeHTTP(recPost, httptest.NewRequest(http.MethodPost, "/api/proxy-url", strings.NewReader("{}")))
	if recPost.Code != http.StatusOK {
		t.Fatalf("POST /api/proxy-url status=%d body=%s", recPost.Code, recPost.Body.String())
	}
	if !strings.Contains(recPost.Body.String(), localUser) || !strings.Contains(recPost.Body.String(), localPass) {
		t.Fatalf("POST /api/proxy-url must return local mixed-port creds, got %s", recPost.Body.String())
	}

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/api/proxy-url", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s /api/proxy-url status=%d body=%s", method, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), localUser) || strings.Contains(rec.Body.String(), localPass) {
			t.Fatalf("security violation: %s /api/proxy-url leaked creds: %s", method, rec.Body.String())
		}
	}

	create := map[string]any{"name": "exit-env", "chain_id": "", "browser": "auto", "apply": false}
	// Profile create needs a chain; seed one node + chain on disk.
	disk, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	disk.Sources = []store.Source{{
		ID: "s1", Name: "src", Kind: store.SourceKindFile,
		Nodes: []store.Node{{ID: "n1", Name: "n", Type: "ss", Config: map[string]any{"server": "203.0.113.10", "port": 443, "cipher": "aes-256-gcm", "password": "node-pass"}}},
	}}
	ch, err := disk.UpsertChain("c1", []string{"n1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := disk.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), disk.Revision); err != nil {
		t.Fatal(err)
	}
	create["chain_id"] = ch.ID
	raw, _ := json.Marshal(create)
	recCreate := httptest.NewRecorder()
	h.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/profiles", strings.NewReader(string(raw))))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create profile status=%d body=%s", recCreate.Code, recCreate.Body.String())
	}
	disk, err = store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	if len(disk.Profiles) != 1 {
		t.Fatalf("profiles=%d", len(disk.Profiles))
	}
	prof := disk.Profiles[0]
	if prof.Auth.Username == "" || prof.Auth.Password == "" {
		t.Fatal("expected generated profile credentials")
	}

	recProf := httptest.NewRecorder()
	h.ServeHTTP(recProf, httptest.NewRequest(http.MethodPost, "/api/profiles/"+prof.ID+"/proxy-url", nil))
	if recProf.Code != http.StatusOK {
		t.Fatalf("POST profile proxy-url status=%d body=%s", recProf.Code, recProf.Body.String())
	}
	if !strings.Contains(recProf.Body.String(), prof.Auth.Username) || !strings.Contains(recProf.Body.String(), prof.Auth.Password) {
		t.Fatalf("POST profile proxy-url must return local creds, got %s", recProf.Body.String())
	}
	if strings.Contains(recCreate.Body.String(), prof.Auth.Password) || strings.Contains(recCreate.Body.String(), localPass) {
		t.Fatalf("security violation: profile create leaked creds: %s", recCreate.Body.String())
	}

	recProfGet := httptest.NewRecorder()
	h.ServeHTTP(recProfGet, httptest.NewRequest(http.MethodGet, "/api/profiles/"+prof.ID+"/proxy-url", nil))
	if recProfGet.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET profile proxy-url status=%d body=%s", recProfGet.Code, recProfGet.Body.String())
	}
	if strings.Contains(recProfGet.Body.String(), prof.Auth.Password) || strings.Contains(recProfGet.Body.String(), "proxy_url") {
		t.Fatalf("security violation: GET profile proxy-url leaked: %s", recProfGet.Body.String())
	}

	aiBody, _ := json.Marshal(map[string]any{"name": "acct", "platform": "claude", "profile_id": prof.ID})
	recAI := httptest.NewRecorder()
	h.ServeHTTP(recAI, httptest.NewRequest(http.MethodPost, "/api/ai-accounts", strings.NewReader(string(aiBody))))
	if recAI.Code != http.StatusOK {
		t.Fatalf("create ai account status=%d body=%s", recAI.Code, recAI.Body.String())
	}
	var created struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	if err := json.Unmarshal(recAI.Body.Bytes(), &created); err != nil || created.Account.ID == "" {
		t.Fatalf("ai account id missing: %s", recAI.Body.String())
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/api/ai-accounts/"+created.Account.ID+"/proxy-url", strings.NewReader("{}")))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("AI proxy-url %s status=%d body=%s", method, rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if strings.Contains(body, prof.Auth.Password) || strings.Contains(body, localPass) || strings.Contains(body, "socks5") {
			t.Fatalf("security violation: AI proxy-url leaked creds: %s", body)
		}
	}
}

func TestExitRedactKeepsPublicUpdateAndMaskedStatusURLs(t *testing.T) {
	in := map[string]any{
		"url":              "https://github.com/example/asset.deb",
		"masked_socks_url": store.MaskedSOCKSURL(17890),
		"kind":             "deb",
	}
	out, _ := redactAPIValue(in).(map[string]any)
	if out["url"] != "https://github.com/example/asset.deb" {
		t.Fatalf("public asset url rewritten: %#v", out["url"])
	}
	if out["masked_socks_url"] != store.MaskedSOCKSURL(17890) {
		t.Fatalf("masked socks url rewritten: %#v", out["masked_socks_url"])
	}
	if out["kind"] != "deb" {
		t.Fatalf("kind rewritten: %#v", out["kind"])
	}
}
