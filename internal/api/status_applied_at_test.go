package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/paths"
)

func TestStatusAppliedAtAfterApply(t *testing.T) {
	cfgRoot, _, _ := setupProfilesTestEnv(t)
	srv := NewServer(":0")

	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status before apply: %d %s", rec.Code, rec.Body.String())
	}
	var before map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &before); err != nil {
		t.Fatal(err)
	}
	if _, ok := before["applied_at"]; ok {
		t.Fatalf("applied_at should be omitted before first apply: %v", before["applied_at"])
	}

	applyRec := httptest.NewRecorder()
	srv.mux.ServeHTTP(applyRec, httptest.NewRequest(http.MethodPost, "/api/apply", strings.NewReader("{}")))
	if applyRec.Code != http.StatusOK {
		t.Fatalf("apply: %d %s", applyRec.Code, applyRec.Body.String())
	}

	afterRec := httptest.NewRecorder()
	srv.mux.ServeHTTP(afterRec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if afterRec.Code != http.StatusOK {
		t.Fatalf("status after apply: %d %s", afterRec.Code, afterRec.Body.String())
	}
	body := afterRec.Body.String()
	if strings.Contains(body, cfgRoot) || strings.Contains(body, paths.ConfigYAML(cfgRoot)) {
		t.Fatalf("status leaked config path: %s", body)
	}
	if strings.Contains(body, "global_secret_password") || strings.Contains(body, "node_secret_password") {
		t.Fatalf("status leaked credentials: %s", body)
	}

	var after map[string]any
	if err := json.Unmarshal(afterRec.Body.Bytes(), &after); err != nil {
		t.Fatal(err)
	}
	raw, _ := after["applied_at"].(string)
	if raw == "" {
		t.Fatalf("missing applied_at after apply: %s", body)
	}
	if _, err := time.Parse(time.RFC3339, raw); err != nil {
		t.Fatalf("applied_at %q: %v", raw, err)
	}
	if strings.Contains(raw, "/") || strings.Contains(raw, "\\") || strings.Contains(strings.ToLower(raw), "config") {
		t.Fatalf("applied_at looks like a path: %q", raw)
	}
}
