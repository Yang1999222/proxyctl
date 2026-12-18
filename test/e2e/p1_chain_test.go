package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/paths"
)

func TestP1_TwoHopConfigDialerProxy(t *testing.T) {
	e := newEnv(t)
	_ = e.cmd("stop").Run()
	e.run("init", "--auto-port")
	importPath := filepath.Join(repoRoot(e.t), "test/e2e/testdata/chain-nodes.yaml")
	e.run("import", "file", importPath)
	transit := e.nodeIDByName("fake-transit")
	exit := e.nodeIDByName("fake-exit")
	e.run("route", "--transit", transit, exit)
	e.run("apply")
	cfg := paths.ConfigYAML(e.state)
	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	body := string(data)
	if !strings.Contains(body, "dialer-proxy") {
		t.Fatalf("missing dialer-proxy in config:\n%s", body)
	}
	if !strings.Contains(body, "local:fake-exit") {
		t.Fatalf("missing namespaced exit proxy in config:\n%s", body)
	}
	if !strings.Contains(body, "local:fake-transit") {
		t.Fatalf("missing namespaced transit in config:\n%s", body)
	}
}

func TestP1_TwoHopCoreStarts(t *testing.T) {
	e := newEnv(t)
	proxy := e.initAndStartTwoHopProxy()
	if proxy == "" {
		t.Fatal("empty proxy url")
	}
	cst := e.run("status")
	if !strings.Contains(cst, "控制接口就绪") {
		t.Fatalf("status: %s", cst)
	}
	if !strings.Contains(cst, "fake-exit") {
		t.Fatalf("expected exit node in status: %s", cst)
	}
}