package api

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
	"github.com/Yang1999222/proxyctl/internal/testsandbox"
)

func TestSourcesAPINeverReturnsSubscriptionURL(t *testing.T) {
	const secret = "sub-token-must-not-appear-in-api"
	cfgRoot, _, _ := testsandbox.Setenv(t)
	if err := paths.EnsureDirs(cfgRoot, mustState(t)); err != nil {
		t.Fatal(err)
	}
	st := store.NewEmpty()
	st.Port = store.DefaultPort
	st.Auth = store.Auth{Username: "localproxy", Password: "localpass"}
	st.Sources = []store.Source{{
		ID: "s1", Name: "paid-sub", Kind: store.SourceKindURL,
		URL:   "https://sub.example/api/v1/client/subscribe?token=" + secret,
		Error: `Get "https://sub.example/api/v1/client/subscribe?token=` + secret + `": dial tcp`,
		Nodes: []store.Node{},
	}}
	if err := st.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), 0); err != nil {
		t.Fatal(err)
	}

	srv := NewInProcessServer()
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/sources", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, secret) || strings.Contains(body, "https://sub.example") {
		t.Fatalf("security violation: GET /api/sources leaked subscription URL: %s", body)
	}

	recInt := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/sources/s1/interval", strings.NewReader(`{"interval":0}`))
	req.Header.Set("Content-Type", "application/json")
	srv.mux.ServeHTTP(recInt, req)
	if recInt.Code != http.StatusOK {
		t.Fatalf("interval status=%d body=%s", recInt.Code, recInt.Body.String())
	}
	if strings.Contains(recInt.Body.String(), secret) {
		t.Fatalf("security violation: interval response leaked subscription URL: %s", recInt.Body.String())
	}
}

func TestSourceAddErrorNeverEchoesSubscriptionURL(t *testing.T) {
	const secret = "add-token-must-not-appear-in-error"
	cfgRoot, _, _ := testsandbox.Setenv(t)
	if err := paths.EnsureDirs(cfgRoot, mustState(t)); err != nil {
		t.Fatal(err)
	}
	st := store.NewEmpty()
	st.Port = store.DefaultPort
	st.Auth = store.Auth{Username: "localproxy", Password: "localpass"}
	if err := st.Save(paths.StorePath(cfgRoot), paths.LockPath(cfgRoot), 0); err != nil {
		t.Fatal(err)
	}

	payload, _ := json.Marshal(map[string]any{
		"name":   "paid-sub",
		"url":    "https://127.0.0.1:1/subscribe?token=" + secret,
		"direct": true,
	})
	srv := NewInProcessServer()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/sources", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	srv.mux.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatalf("expected fetch failure, got %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), secret) || strings.Contains(rec.Body.String(), "https://127.0.0.1:1") {
		t.Fatalf("security violation: add-source error leaked subscription URL: %s", rec.Body.String())
	}
}

func TestDesktopUIHidesLinkInputsByDefault(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	srcRoot := filepath.Join(root, "ui", "desktop", "src")
	mustContain := map[string][]string{
		filepath.Join(srcRoot, "components", "SecretLinkField.tsx"): {
			`type={visible ? "text" : "password"}`,
			`useState(false)`,
		},
		filepath.Join(srcRoot, "pages", "SourcesPage.tsx"): {
			"SecretLinkField",
			`s.kind === "url"`,
			`source.kind === "url"`,
			"留空则保留原链接",
			"全部刷新",
			"重试",
			"refreshAllSources",
			`api.updateSource(id, {})`,
			"订阅链接已隐藏",
			"不回退直连",
			"不会自动改用直连",
		},
		filepath.Join(srcRoot, "pages", "ResidentialSlotsPage.tsx"): {
			"SecretLinkField",
		},
	}
	for path, needles := range mustContain {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		for _, n := range needles {
			if !strings.Contains(text, n) {
				t.Errorf("security violation: %s missing %q", path, n)
			}
		}
	}

	forbidden := []string{
		`type="url"`,
		"socks5h://user:pass@host:port",
		"s.url &&",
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
				t.Errorf("security violation: %s still exposes links via %q", rel, pat)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func mustState(t *testing.T) string {
	t.Helper()
	state, err := paths.StateRoot()
	if err != nil {
		t.Fatal(err)
	}
	return state
}
