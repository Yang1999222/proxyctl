package api

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
	"github.com/Yang1999222/proxyctl/internal/testsandbox"
)

func assertNoProxyCreds(t *testing.T, label, body string, secrets ...string) {
	t.Helper()
	for _, secret := range secrets {
		if secret != "" && strings.Contains(body, secret) {
			t.Fatalf("security violation: %s leaked proxy credential %q: %s", label, secret, body)
		}
	}
}

func TestStatusInitProfilesNeverLeakLocalProxyAuth(t *testing.T) {
	cfgRoot, stateRoot, _ := testsandbox.Setenv(t)
	if err := paths.EnsureDirs(cfgRoot, stateRoot); err != nil {
		t.Fatal(err)
	}

	srv := NewInProcessServer()
	recInit := httptest.NewRecorder()
	srv.mux.ServeHTTP(recInit, httptest.NewRequest(http.MethodPost, "/api/init", strings.NewReader(`{"auto_port":true}`)))
	if recInit.Code != http.StatusOK {
		t.Fatalf("init status=%d body=%s", recInit.Code, recInit.Body.String())
	}

	disk, err := store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	user, pass := disk.Auth.Username, disk.Auth.Password
	if user == "" || pass == "" {
		t.Fatal("expected generated local proxy credentials")
	}
	assertNoProxyCreds(t, "POST /api/init", recInit.Body.String(), user, pass)
	if strings.Contains(recInit.Body.String(), `"user"`) {
		t.Fatalf("init must not return user field: %s", recInit.Body.String())
	}

	recStatus := httptest.NewRecorder()
	srv.mux.ServeHTTP(recStatus, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if recStatus.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recStatus.Code, recStatus.Body.String())
	}
	assertNoProxyCreds(t, "GET /api/status", recStatus.Body.String(), user, pass)
	if strings.Contains(recStatus.Body.String(), `"user"`) {
		t.Fatalf("status must not return user field: %s", recStatus.Body.String())
	}

	node := store.Node{
		ID: "n1", Name: "n", Type: "ss",
		Config: map[string]any{"server": "203.0.113.10", "port": 443, "cipher": "aes-256-gcm", "password": "node-pass"},
	}
	disk.Sources = []store.Source{{ID: "s1", Name: "src", Kind: store.SourceKindFile, Nodes: []store.Node{node}}}
	ch, err := disk.UpsertChain("c1", []string{"n1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := disk.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), disk.Revision); err != nil {
		t.Fatal(err)
	}

	createBody, _ := json.Marshal(map[string]any{
		"name": "redact-env", "chain_id": ch.ID, "browser": "auto", "apply": false,
	})
	recCreate := httptest.NewRecorder()
	srv.mux.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/profiles", strings.NewReader(string(createBody))))
	if recCreate.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", recCreate.Code, recCreate.Body.String())
	}
	disk, err = store.Load(paths.StorePath(cfgRoot))
	if err != nil {
		t.Fatal(err)
	}
	if len(disk.Profiles) != 1 {
		t.Fatalf("profiles=%d", len(disk.Profiles))
	}
	prof := disk.Profiles[0]
	assertNoProxyCreds(t, "POST /api/profiles", recCreate.Body.String(), user, pass, prof.Auth.Username, prof.Auth.Password)

	recList := httptest.NewRecorder()
	srv.mux.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/api/profiles", nil))
	if recList.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", recList.Code, recList.Body.String())
	}
	assertNoProxyCreds(t, "GET /api/profiles", recList.Body.String(), user, pass, prof.Auth.Username, prof.Auth.Password)

	recProxy := httptest.NewRecorder()
	srv.mux.ServeHTTP(recProxy, httptest.NewRequest(http.MethodPost, "/api/proxy-url", nil))
	if recProxy.Code != http.StatusOK {
		t.Fatalf("proxy-url status=%d body=%s", recProxy.Code, recProxy.Body.String())
	}
	if !strings.Contains(recProxy.Body.String(), user) || !strings.Contains(recProxy.Body.String(), pass) {
		t.Fatalf("explicit copy-proxy must still return local credentials, got: %s", recProxy.Body.String())
	}

	recProfProxy := httptest.NewRecorder()
	srv.mux.ServeHTTP(recProfProxy, httptest.NewRequest(http.MethodPost, "/api/profiles/"+prof.ID+"/proxy-url", nil))
	if recProfProxy.Code != http.StatusOK {
		t.Fatalf("profile proxy-url status=%d body=%s", recProfProxy.Code, recProfProxy.Body.String())
	}
	if !strings.Contains(recProfProxy.Body.String(), prof.Auth.Username) || !strings.Contains(recProfProxy.Body.String(), prof.Auth.Password) {
		t.Fatalf("explicit profile copy-proxy must still return credentials, got: %s", recProfProxy.Body.String())
	}
}

func TestConnectionsAPINeverLeaksProxyAuth(t *testing.T) {
	cfgRoot, stateRoot, _ := testsandbox.Setenv(t)
	if err := paths.EnsureDirs(cfgRoot, stateRoot); err != nil {
		t.Fatal(err)
	}
	const localUser = "local-user-must-not-leak"
	const localPass = "local-pass-must-not-leak"
	const inboundUser = "inbound-user-must-not-leak"
	const inboundPass = "inbound-pass-must-not-leak"
	st := store.Store{
		Version: store.Version, Revision: 1, Port: store.DefaultPort,
		Auth: store.Auth{Username: localUser, Password: localPass},
	}
	if err := st.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), 0); err != nil {
		t.Fatal(err)
	}

	e, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	ln := listenFakeController(t, e.sock)
	mux := http.NewServeMux()
	mux.HandleFunc("/version", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"test"}`))
	})
	mux.HandleFunc("/connections", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
  "downloadTotal":1,"uploadTotal":1,"memory":0,
  "connections":[{
    "id":"c1","upload":1,"download":1,"start":"2026-01-01T00:00:00Z",
    "username":"` + inboundUser + `","password":"` + inboundPass + `",
    "metadata":{"host":"example.com","inboundUser":"` + inboundUser + `","user":"` + localUser + `"},
    "chains":["ROUTE"]
  }]
}`))
	})
	srvHTTP := &http.Server{Handler: mux}
	go func() { _ = srvHTTP.Serve(ln) }()
	t.Cleanup(func() { _ = srvHTTP.Close() })

	deadline := time.Now().Add(2 * time.Second)
	for {
		recReady := httptest.NewRecorder()
		NewInProcessServer().mux.ServeHTTP(recReady, httptest.NewRequest(http.MethodGet, "/api/status", nil))
		if recReady.Code == http.StatusOK && strings.Contains(recReady.Body.String(), `"controller_alive":true`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("fake controller did not become ready: %s", recReady.Body.String())
		}
		time.Sleep(20 * time.Millisecond)
	}

	api := NewInProcessServer()
	rec := httptest.NewRecorder()
	api.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/connections", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("connections status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertNoProxyCreds(t, "GET /api/connections", rec.Body.String(), localUser, localPass, inboundUser, inboundPass)
	if !strings.Contains(rec.Body.String(), "example.com") {
		t.Fatalf("expected connection host in payload: %s", rec.Body.String())
	}

	recDown := httptest.NewRecorder()
	_ = srvHTTP.Close()
	_ = ln.Close()
	api.mux.ServeHTTP(recDown, httptest.NewRequest(http.MethodGet, "/api/connections", nil))
	assertNoProxyCreds(t, "GET /api/connections (core down)", recDown.Body.String(), localUser, localPass, inboundUser, inboundPass)
}

func TestDesktopUIDoesNotRenderProxyCredentialsWithoutCopy(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	srcRoot := filepath.Join(root, "ui", "desktop", "src")
	forbidden := []string{
		"profile.username",
		"profile.password",
		"status?.user",
		"status.user",
		"用户: {",
		"用户 {",
	}
	err := filepath.WalkDir(srcRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".ts" && ext != ".tsx" {
			return nil
		}
		b, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		text := string(b)
		rel, _ := filepath.Rel(root, path)
		for _, pat := range forbidden {
			if strings.Contains(text, pat) {
				t.Errorf("security violation: %s renders proxy credential via %q", rel, pat)
			}
		}
		if strings.Contains(text, "username: string") && strings.Contains(path, "api.ts") {
			t.Errorf("security violation: %s still types a proxy username field", rel)
		}
		if strings.HasSuffix(path, string(filepath.Separator)+"ConnectionsPage.tsx") || strings.HasSuffix(path, "/ConnectionsPage.tsx") {
			for _, leak := range []string{"destinationIP", "sourceIP", "processPath"} {
				if strings.Contains(text, leak) {
					t.Errorf("security violation: %s renders %s", rel, leak)
				}
			}
		}
		if strings.HasSuffix(path, string(filepath.Separator)+"api.ts") || strings.HasSuffix(path, "/api.ts") {
			if strings.Contains(text, "user: string") {
				t.Errorf("security violation: %s still types status.user", rel)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	copyFiles := []string{
		filepath.Join(srcRoot, "pages", "ConnectionsPage.tsx"),
		filepath.Join(srcRoot, "pages", "HomePage.tsx"),
		filepath.Join(srcRoot, "pages", "ProfilesPage.tsx"),
	}
	for _, path := range copyFiles {
		b, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatal(readErr)
		}
		text := string(b)
		if strings.Contains(text, "clipboard.writeText") && (strings.Contains(text, "proxyURL") || strings.Contains(text, "proxyURLs") || strings.Contains(text, "profileProxyURL") || strings.Contains(text, "proxy_url")) {
			continue
		}
		t.Errorf("explicit copy-proxy clipboard path missing in %s", path)
	}
}
