package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

type env struct {
	t        *testing.T
	root     string
	cfg      string
	state    string
	data     string
	proxyctl string
	mihomo   string
	coreLock string
	pipe     string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	if os.Getenv("PROXYCTL_E2E") != "1" {
		t.Skip("set PROXYCTL_E2E=1 (see scripts/e2e-run.sh)")
	}
	root := t.TempDir()
	cfg := filepath.Join(root, "config")
	state := filepath.Join(root, "state")
	data := filepath.Join(root, "data")
	for _, d := range []string{cfg, state, data} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(root, "proxyctl")
	build := exec.Command("go", "build", "-o", bin, "./cmd/proxyctl")
	build.Dir = repoRoot(t)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build proxyctl: %v\n%s", err, out)
	}
	mihomo := os.Getenv("PROXYCTL_CORE")
	if mihomo == "" {
		mihomo = filepath.Join(repoRoot(t), "test/e2e/testdata/mihomo")
	}
	if st, err := os.Stat(mihomo); err != nil || st.IsDir() {
		t.Skip("mihomo binary missing; run scripts/ci-fetch-mihomo.sh")
	}
	lock := os.Getenv("PROXYCTL_CORE_LOCK")
	if lock == "" {
		lock = filepath.Join(repoRoot(t), "test/e2e/testdata/core.lock")
	}
	e := &env{
		t: t, root: root, cfg: cfg, state: state, data: data,
		proxyctl: bin, mihomo: mihomo, coreLock: lock,
		pipe: fmt.Sprintf(`\\.\pipe\proxyctl-e2e-%d-%d`, os.Getpid(), time.Now().UnixNano()),
	}
	t.Cleanup(func() { _ = e.cmd("stop").Run() })
	return e
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func (e *env) cmd(args ...string) *exec.Cmd {
	e.t.Helper()
	c := exec.Command(e.proxyctl, args...)
	c.Env = append(os.Environ(),
		"PROXYCTL_HOME="+e.cfg,
		"PROXYCTL_STATE="+e.state,
		"PROXYCTL_DATA="+e.data,
		"PROXYCTL_CORE="+e.mihomo,
		"PROXYCTL_CORE_LOCK="+e.coreLock,
		"PROXYCTL_CONTROLLER_PIPE="+e.pipe,
	)
	return c
}

func (e *env) run(args ...string) string {
	e.t.Helper()
	c := e.cmd(args...)
	out, err := c.CombinedOutput()
	if err != nil {
		e.t.Fatalf("proxyctl %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func (e *env) runExpectFail(args ...string) string {
	e.t.Helper()
	out, err := e.cmd(args...).CombinedOutput()
	if err == nil {
		e.t.Fatalf("expected failure: proxyctl %v\n%s", args, out)
	}
	return string(out)
}

func (e *env) proxyURLFromStore() string {
	storePath := paths.StorePath(e.cfg)
	b, err := os.ReadFile(storePath)
	if err != nil {
		e.t.Fatal(err)
	}
	var s store.Store
	if err := json.Unmarshal(b, &s); err != nil {
		e.t.Fatal(err)
	}
	return s.ProxyURLH()
}

func (e *env) nodeIDByName(name string) string {
	e.t.Helper()
	storePath := paths.StorePath(e.cfg)
	b, err := os.ReadFile(storePath)
	if err != nil {
		e.t.Fatal(err)
	}
	var s store.Store
	if err := json.Unmarshal(b, &s); err != nil {
		e.t.Fatal(err)
	}
	for _, src := range s.Sources {
		for _, n := range src.Nodes {
			if n.Name == name {
				return n.ID
			}
		}
	}
	e.t.Fatalf("node name not found: %s", name)
	return ""
}

func (e *env) initAndStartTwoHopProxy() (socks5hURL string) {
	_ = e.cmd("stop").Run()
	e.run("init", "--auto-port")
	importPath := filepath.Join(repoRoot(e.t), "test/e2e/testdata/chain-nodes.yaml")
	e.run("import", "file", importPath)
	transit := e.nodeIDByName("fake-transit")
	exit := e.nodeIDByName("fake-exit")
	e.run("route", "--transit", transit, exit)
	e.run("apply")
	e.run("start")
	return strings.TrimSpace(e.run("proxy-url"))
}

func (e *env) initAndStartProxyFrom(importFile string) (socks5hURL string) {
	_ = e.cmd("stop").Run()
	e.run("init", "--auto-port")
	importPath := filepath.Join(repoRoot(e.t), "test/e2e/testdata", importFile)
	e.run("import", "file", importPath)
	storePath := paths.StorePath(e.cfg)
	b, err := os.ReadFile(storePath)
	if err != nil {
		e.t.Fatal(err)
	}
	var s store.Store
	if err := json.Unmarshal(b, &s); err != nil {
		e.t.Fatal(err)
	}
	if len(s.Sources) == 0 || len(s.Sources[0].Nodes) == 0 {
		e.t.Fatal("no nodes imported")
	}
	nodeID := s.Sources[0].Nodes[0].ID
	e.run("select", nodeID)
	e.run("apply")
	e.run("start")
	return strings.TrimSpace(e.run("proxy-url"))
}

func (e *env) initAndStartProxy() (socks5hURL string) {
	return e.initAndStartProxyFrom("exit-node.yaml")
}

func sharedHitsLoad() int64 {
	return sharedHits.Load()
}

func httpViaProxy(proxyURL, raw string) (int, error) {
	u, err := url.Parse(proxyURL)
	if err != nil {
		return 0, err
	}
	client := &http.Client{
		Timeout: 8 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyURL(u)},
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, raw, nil)
	if err != nil {
		return 0, err
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, nil
}

func socks5ResolveLocal(proxyURL, raw string) error {
	u, err := url.Parse(strings.Replace(proxyURL, "socks5h://", "socks5://", 1))
	if err != nil {
		return err
	}
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyURL(u)},
	}
	_, err = client.Get(raw)
	return err
}