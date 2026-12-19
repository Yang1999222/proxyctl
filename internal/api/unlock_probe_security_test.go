package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/compiler"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
	"github.com/Yang1999222/proxyctl/internal/unlockprobe"
)

func TestUnlockProbeNeverBypassProxyWhenCoreDown(t *testing.T) {
	setupUnlockProbeEnv(t, true, []store.RouteHop{{NodeID: "n_exit"}}, "n_exit")
	fetched := 0
	mockUnlockProbeHooks(t, false, func(context.Context, string, string, time.Duration) (unlockprobe.FetchResult, error) {
		fetched++
		return unlockprobe.FetchResult{StatusCode: 200}, nil
	})
	rec := postUnlockProbe(t, `{"node_ids":["n_exit"]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if fetched != 0 {
		t.Fatalf("core down still fetched %d times", fetched)
	}
}

func TestUnlockProbeNeverBypassProxyWhenRouteEmpty(t *testing.T) {
	setupUnlockProbeEnv(t, true, nil, "n_exit")
	fetched := 0
	mockUnlockProbeHooks(t, true, func(context.Context, string, string, time.Duration) (unlockprobe.FetchResult, error) {
		fetched++
		return unlockprobe.FetchResult{StatusCode: 200}, nil
	})
	rec := postUnlockProbe(t, `{"node_ids":["n_exit"]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "空链路") {
		t.Fatalf("body=%s", rec.Body.String())
	}
	if fetched != 0 {
		t.Fatalf("empty route still fetched %d times", fetched)
	}
}

func TestUnlockProbeCompileSnapshotHasNoDirectFallback(t *testing.T) {
	cfg := setupUnlockProbeEnv(t, true, []store.RouteHop{{NodeID: "n_exit"}}, "n_exit")
	st, err := store.Load(paths.StorePath(cfg))
	if err != nil {
		t.Fatal(err)
	}
	st.Sources[0].Nodes[0].Config = map[string]any{
		"type": "ss", "server": "203.0.113.10", "port": 443, "cipher": "aes-128-gcm", "password": "x",
	}
	out, err := compiler.Compile(st, compiler.Options{})
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if strings.Contains(text, "MATCH,DIRECT") {
		t.Fatal("compiled config contains MATCH,DIRECT")
	}
	if !strings.Contains(text, "MATCH,ROUTE") {
		t.Fatalf("expected MATCH,ROUTE:\n%s", text)
	}
	for _, host := range []string{"netflix.com", "youtube.com", "disneyplus.com"} {
		if strings.Contains(text, "DOMAIN-SUFFIX,"+host+",DIRECT") || strings.Contains(text, "DOMAIN,"+host+",DIRECT") {
			t.Fatalf("probe host compiled as DIRECT: %s", host)
		}
	}
}

func TestUnlockProbeSourcesNeverBypassProxy(t *testing.T) {
	roots := []string{
		filepath.Join("..", "unlockprobe"),
		filepath.Join("."),
	}
	needles := []string{
		"ProxyFromEnvironment",
		"http.DefaultClient",
		"http.DefaultTransport",
		"FetchViaDirect",
	}
	var files []string
	for _, root := range roots {
		ents, err := os.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range ents {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			if root == "." && name != "unlock_probe.go" {
				continue
			}
			files = append(files, filepath.Join(root, name))
		}
	}
	if len(files) == 0 {
		t.Fatal("no probe sources found")
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		for _, n := range needles {
			if strings.Contains(text, n) {
				t.Fatalf("%s contains bypass helper %s", f, n)
			}
		}
		if strings.Contains(text, "http.Client{") && !strings.Contains(text, "Proxy:") && strings.Contains(f, "unlockprobe") {
			t.Fatalf("%s constructs http.Client without explicit Proxy", f)
		}
	}
}
