package core

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type loopbackController struct{ addr string }

func (c loopbackController) Dial(ctx context.Context) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "tcp", c.addr)
}

func (c loopbackController) BaseURL() string { return "http://127.0.0.1" }

// fakeMihomo mirrors mihomo's PUT /configs contract: the body must be JSON
// {"payload": "<yaml>"}; anything else is 400 "Body invalid".
type fakeMihomo struct {
	mu           sync.Mutex
	rejectConfig bool
	payloads     []string
	contentTypes []string
}

func (f *fakeMihomo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/configs" || r.Method != http.MethodPut {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	var req struct {
		Path    string  `json:"path"`
		Payload *string `json:"payload"`
	}
	raw, _ := io.ReadAll(r.Body)
	if err := json.Unmarshal(raw, &req); err != nil || req.Payload == nil || *req.Payload == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"Body invalid"}`))
		return
	}
	f.mu.Lock()
	f.payloads = append(f.payloads, *req.Payload)
	f.contentTypes = append(f.contentTypes, r.Header.Get("Content-Type"))
	reject := f.rejectConfig
	f.mu.Unlock()
	if reject {
		http.Error(w, "bad config", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func startFakeMihomo(t *testing.T, f *fakeMihomo) Controller {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: f}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return loopbackController{addr: ln.Addr().String()}
}

func testCtx(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestReloadYAMLSendsJSONPayload(t *testing.T) {
	f := &fakeMihomo{}
	ctrl := startFakeMihomo(t, f)
	yamlDoc := "mixed-port: 7890\nauthentication:\n  - \"u:p\\\"w\"\nrules:\n  - MATCH,REJECT\n# 中文 \t tab\n"
	if err := ReloadYAML(testCtx(t), ctrl, []byte(yamlDoc)); err != nil {
		t.Fatalf("ReloadYAML: %v", err)
	}
	if len(f.payloads) != 1 || f.payloads[0] != yamlDoc {
		t.Fatalf("payloads=%q want [%q]", f.payloads, yamlDoc)
	}
	if f.contentTypes[0] != "application/json" {
		t.Fatalf("Content-Type=%q want application/json", f.contentTypes[0])
	}
}

func TestStrictFakeRejectsRawYAML(t *testing.T) {
	f := &fakeMihomo{}
	ctrl := startFakeMihomo(t, f)
	for name, body := range map[string]string{
		"raw yaml":        "mixed-port: 7890\nrules:\n  - MATCH,REJECT\n",
		"missing payload": `{"path":""}`,
		"empty payload":   `{"payload":""}`,
	} {
		res, err := API(testCtx(t), ctrl, http.MethodPut, "/configs?force=true", bytes.NewReader([]byte(body)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: status=%d want 400", name, res.StatusCode)
		}
	}
	if len(f.payloads) != 0 {
		t.Fatalf("strict fake accepted invalid bodies: %q", f.payloads)
	}
}

func TestPersistAndReloadWritesNewConfigOnSuccess(t *testing.T) {
	f := &fakeMihomo{}
	ctrl := startFakeMihomo(t, f)
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfg, []byte("old: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	newCfg := []byte("new: true\n")
	if err := PersistAndReload(testCtx(t), ctrl, cfg, filepath.Join(dir, "bak"), newCfg); err != nil {
		t.Fatalf("PersistAndReload: %v", err)
	}
	after, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(newCfg) {
		t.Fatalf("config=%q want new", after)
	}
	if len(f.payloads) != 1 || f.payloads[0] != string(newCfg) {
		t.Fatalf("payloads=%q", f.payloads)
	}
}

func TestPersistAndReloadRestoresOnFailure(t *testing.T) {
	f := &fakeMihomo{rejectConfig: true}
	ctrl := startFakeMihomo(t, f)

	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.yaml")
	old := []byte("old: true\n")
	newCfg := []byte("new: true\n")
	if err := os.WriteFile(cfg, old, 0o600); err != nil {
		t.Fatal(err)
	}
	err := PersistAndReload(testCtx(t), ctrl, cfg, filepath.Join(dir, "bak"), newCfg)
	if err == nil {
		t.Fatal("expected reload error")
	}
	after, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(old) {
		t.Fatalf("config=%q want old restored", after)
	}
	if len(f.payloads) != 1 {
		t.Fatalf("reload should reach config validation, payloads=%q", f.payloads)
	}
}
