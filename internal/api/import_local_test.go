package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const importFakePass = "cfw-fake-pass-must-not-leak"

func setupFakeCFW(t *testing.T) (home, profile string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	root := filepath.Join(home, ".config", "clash")
	files := map[string]string{
		"config.yaml":       "mixed-port: 7890\nallow-lan: false\n",
		"cfw-settings.yaml": "theme: 0\n",
		filepath.Join("profiles", "list.yml"): "files:\n  - url: 'https://sub.example.com/s?token=fake-sub-token'\n" +
			"    time: 1700000000000.yml\n    name: 测试订阅\nindex: 0\n",
		filepath.Join("profiles", "1700000000000.yml"): "proxies:\n" +
			"  - {name: t1, type: trojan, server: 192.0.2.10, port: 443, password: " + importFakePass + "}\n" +
			"  - {name: a1, type: anytls, server: 198.51.100.20, port: 443, password: " + importFakePass + "}\n",
	}
	for rel, content := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home, filepath.Join(root, "profiles", "1700000000000.yml")
}

func TestImportCandidatesCFWNoSecrets(t *testing.T) {
	setupProfilesTestEnv(t)
	_, profile := setupFakeCFW(t)
	srv := NewInProcessServer()
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/import/candidates", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, leak := range []string{importFakePass, "fake-sub-token", "sub.example.com", "192.0.2.10"} {
		if strings.Contains(body, leak) {
			t.Fatalf("candidates leak %q: %s", leak, body)
		}
	}
	var resp struct {
		Candidates []struct {
			Label     string `json:"label"`
			Path      string `json:"path"`
			NodeCount int    `json:"node_count"`
			Supported bool   `json:"supported"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Candidates) != 1 {
		t.Fatalf("want only the CFW profile, got %+v", resp.Candidates)
	}
	c := resp.Candidates[0]
	if c.Path != profile || !c.Supported || c.NodeCount != 2 || c.Label != "Clash for Windows · 测试订阅" {
		t.Fatalf("candidate=%+v", c)
	}
}

func TestImportLocalCFWProfileRedactsAndKeepsName(t *testing.T) {
	setupProfilesTestEnv(t)
	_, profile := setupFakeCFW(t)
	srv := NewInProcessServer()
	payload, _ := json.Marshal(map[string]string{"path": profile})
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/import/local", strings.NewReader(string(payload))))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, importFakePass) {
		t.Fatalf("import response leaks password: %s", body)
	}
	var resp struct {
		Source struct {
			Name  string `json:"name"`
			Nodes []struct {
				Type string `json:"type"`
			} `json:"nodes"`
		} `json:"source"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Source.Name != "测试订阅" || len(resp.Source.Nodes) != 2 {
		t.Fatalf("source=%+v", resp.Source)
	}
}

func TestImportReportsDuplicateSkipsSeparately(t *testing.T) {
	setupProfilesTestEnv(t)
	_, profile := setupFakeCFW(t)
	dup := "  - {name: t1, type: trojan, server: 192.0.2.10, port: 443, password: " + importFakePass + "}\n"
	content := "proxies:\n" + strings.Repeat(dup, 7) +
		"  - {name: w1, type: wireguard, server: 203.0.113.30, port: 51820, private-key: " + importFakePass + "}\n" +
		"  - {name: p0, type: ss, server: 203.0.113.31, port: 0, cipher: aes-128-gcm, password: " + importFakePass + "}\n"
	if err := os.WriteFile(profile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	type skip struct {
		Duplicate        int            `json:"duplicate"`
		Unsupported      int            `json:"unsupported"`
		UnsupportedTypes map[string]int `json:"unsupported_types"`
		Invalid          int            `json:"invalid"`
	}
	check := func(name string, s *skip) {
		t.Helper()
		if s == nil || s.Duplicate != 6 || s.Unsupported != 1 || s.UnsupportedTypes["wireguard"] != 1 || s.Invalid != 1 {
			t.Fatalf("%s skip=%+v", name, s)
		}
	}
	srv := NewInProcessServer()

	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/import/candidates", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), importFakePass) {
		t.Fatalf("candidates status=%d body=%s", rec.Code, rec.Body.String())
	}
	var cands struct {
		Candidates []struct {
			Skip *skip `json:"skip"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cands); err != nil || len(cands.Candidates) != 1 {
		t.Fatalf("candidates=%+v err=%v", cands, err)
	}
	check("candidate", cands.Candidates[0].Skip)

	payload, _ := json.Marshal(map[string]string{"path": profile})
	rec = httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/import/local", strings.NewReader(string(payload))))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), importFakePass) {
		t.Fatalf("import status=%d body=%s", rec.Code, rec.Body.String())
	}
	var imp struct {
		Skip   *skip `json:"skip"`
		Source struct {
			Nodes   []struct{} `json:"nodes"`
			Skipped []struct {
				Kind string `json:"kind"`
			} `json:"skipped"`
		} `json:"source"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &imp); err != nil {
		t.Fatal(err)
	}
	check("import", imp.Skip)
	if len(imp.Source.Nodes) != 1 || len(imp.Source.Skipped) != 8 || imp.Source.Skipped[0].Kind != "duplicate" {
		t.Fatalf("source=%+v", imp.Source)
	}
}

func TestImportLocalRejectsOutsideHome(t *testing.T) {
	setupProfilesTestEnv(t)
	setupFakeCFW(t)
	outside := filepath.Join(t.TempDir(), "x.yaml")
	if err := os.WriteFile(outside, []byte("proxies: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := NewInProcessServer()
	payload, _ := json.Marshal(map[string]string{"path": outside})
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/import/local", strings.NewReader(string(payload))))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
