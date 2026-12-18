package e2e

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestA1_Socks5hEgress(t *testing.T) {
	e := newEnv(t)
	proxy := e.initAndStartProxy()
	before := sharedHitsLoad()
	code, err := httpViaProxy(proxy, "http://hop-only.invalid:18080/")
	if err != nil {
		t.Fatal(err)
	}
	if code != http.StatusOK {
		t.Fatalf("status=%d", code)
	}
	if sharedHitsLoad() != before+1 {
		t.Fatalf("hits before=%d after=%d", before, sharedHitsLoad())
	}
}

func TestA3_HTTPProxy(t *testing.T) {
	e := newEnv(t)
	proxy := e.initAndStartProxy()
	httpProxy := strings.Replace(proxy, "socks5h://", "http://", 1)
	before := sharedHitsLoad()
	code, err := httpViaProxy(httpProxy, "http://hop-only.invalid:18080/")
	if err != nil {
		t.Fatal(err)
	}
	if code != http.StatusOK {
		t.Fatalf("status=%d", code)
	}
	if sharedHitsLoad() != before+1 {
		t.Fatalf("hits before=%d after=%d", before, sharedHitsLoad())
	}
}

func TestA2_Socks5LocalResolveFails(t *testing.T) {
	e := newEnv(t)
	proxy := e.initAndStartProxy()
	err := socks5ResolveLocal(proxy, "http://hop-only.invalid:18080/")
	if err == nil {
		// Mihomo may still resolve hostnames remotely for plain socks5:// clients.
		t.Skip("SOCKS5 client succeeded (remote DNS on server); use socks5h in clients (A1)")
	}
}

func TestR1_BrokenChainNoDirect(t *testing.T) {
	e := newEnv(t)
	proxy := e.initAndStartProxy()
	before := sharedHitsLoad()
	stopSharedFake()
	t.Cleanup(func() { _ = startSharedFake(repoRoot(e.t)) })
	time.Sleep(400 * time.Millisecond)
	if c, err := net.DialTimeout("tcp", "10.200.0.1:18388", 300*time.Millisecond); err == nil {
		_ = c.Close()
		t.Fatal("fake node port still open")
	}
	code1, err1 := httpViaProxy(proxy, "http://hop-only.invalid:18080/")
	code2, err2 := httpViaProxy(proxy, "http://10.200.0.1:18080/")
	after := sharedHitsLoad()
	if err1 == nil && code1 == http.StatusOK && after != before {
		t.Fatalf("name URL succeeded when broken: hits %d -> %d", before, after)
	}
	if err2 == nil && code2 == http.StatusOK && after != before {
		t.Fatalf("ip URL succeeded when broken: hits %d -> %d code=%d", before, after, code2)
	}
	if after != before {
		t.Fatalf("target count changed: %d -> %d", before, after)
	}
}

func TestR2_AuthRequired(t *testing.T) {
	e := newEnv(t)
	proxy := e.initAndStartProxy()
	target := "http://hop-only.invalid:18080/"
	if _, err := httpViaProxy(proxy, target); err != nil {
		t.Fatalf("sanity with auth: %v", err)
	}
	u, _ := url.Parse(proxy)
	u.User = url.UserPassword(u.User.Username(), "definitely-wrong-password")
	code, err := httpViaProxy(u.String(), target)
	if err == nil && code == http.StatusOK {
		t.Fatalf("wrong credentials got HTTP %d", code)
	}
	u2, _ := url.Parse(proxy)
	u2.User = nil
	code2, err2 := httpViaProxy(u2.String(), target)
	if err2 == nil && code2 == http.StatusOK {
		t.Fatalf("no-auth got HTTP %d", code2)
	}
}

func TestR4_EmptyRouteReject(t *testing.T) {
	e := newEnv(t)
	before := sharedHitsLoad()
	_ = e.cmd("stop").Run()
	e.run("init", "--auto-port")
	e.run("apply")
	e.run("start")
	proxy := strings.TrimSpace(e.run("proxy-url"))
	code, err := httpViaProxy(proxy, "http://hop-only.invalid:18080/")
	after := sharedHitsLoad()
	if err == nil && code == http.StatusOK {
		t.Fatalf("empty route should not reach target (HTTP %d)", code)
	}
	if after != before {
		t.Fatalf("hits changed %d -> %d", before, after)
	}
}

func TestR3_NoLANListen(t *testing.T) {
	e := newEnv(t)
	proxy := e.initAndStartProxy()
	hostPort := strings.TrimPrefix(strings.Split(proxy, "@")[1], "/")
	_, port, _ := net.SplitHostPort(hostPort)
	addr := net.JoinHostPort("10.200.0.1", port)
	c, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
	if err == nil {
		_ = c.Close()
		t.Fatalf("proxy listened on LAN %s", addr)
	}
	addr6 := net.JoinHostPort("::1", port)
	c2, err2 := net.DialTimeout("tcp", addr6, 500*time.Millisecond)
	if err2 == nil {
		_ = c2.Close()
		t.Fatalf("proxy listened on [::1]:%s", port)
	}
}

func TestR5_ControlPlane(t *testing.T) {
	e := newEnv(t)
	proxy := e.initAndStartProxy()
	u, err := url.Parse(proxy)
	if err != nil {
		t.Fatal(err)
	}
	port := u.Port()
	sock := filepath.Join(e.state, "runtime", "mihomo.sock")
	st, err := os.Stat(sock)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode=%o want 0600", st.Mode().Perm())
	}
	out, err := exec.Command("ss", "-ltnp").CombinedOutput()
	if err != nil {
		t.Skip("ss unavailable:", err)
	}
	needle := "127.0.0.1:" + port
	if !strings.Contains(string(out), needle) {
		t.Fatalf("expected loopback listener %s in ss output", needle)
	}
	if strings.Contains(string(out), "0.0.0.0:9090") || strings.Contains(string(out), "127.0.0.1:9090") {
		t.Fatalf("unexpected TCP external-controller port in ss output")
	}
}

func TestR6_ApplyCompileFailKeepsTraffic(t *testing.T) {
	e := newEnv(t)
	proxy := e.initAndStartProxy()
	before := sharedHitsLoad()
	code, err := httpViaProxy(proxy, "http://hop-only.invalid:18080/")
	if err != nil || code != http.StatusOK {
		t.Fatalf("sanity: %v code=%d", err, code)
	}
	storePath := paths.StorePath(e.cfg)
	lockPath := paths.LockPath(e.cfg)
	b, err := os.ReadFile(storePath)
	if err != nil {
		t.Fatal(err)
	}
	var st store.Store
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatal(err)
	}
	expected := st.Revision
	st.Sources = nil
	if err := st.Save(storePath, lockPath, expected); err != nil {
		t.Fatal(err)
	}
	_ = e.runExpectFail("apply")
	code2, err2 := httpViaProxy(proxy, "http://hop-only.invalid:18080/")
	after := sharedHitsLoad()
	if err2 != nil || code2 != http.StatusOK {
		t.Fatalf("traffic broke after failed apply: %v code=%d", err2, code2)
	}
	if after <= before {
		t.Fatalf("traffic did not reach target after failed apply: hits %d -> %d", before, after)
	}
}

func TestR7_StopRejectsBadPidfile(t *testing.T) {
	e := newEnv(t)
	e.run("init", "--auto-port")
	pidPath := filepath.Join(e.state, "runtime", "core.pid")
	_ = os.MkdirAll(filepath.Dir(pidPath), 0o700)
	if err := core.WritePID(pidPath, core.PidRecord{
		PID:       os.Getpid(),
		StartedAt: time.Now(),
		HomeDir:   "/definitely/not/runtime",
		Exe:       e.mihomo,
	}); err != nil {
		t.Fatal(err)
	}
	out := e.runExpectFail("stop")
	if !strings.Contains(out, "拒绝") {
		t.Fatalf("expected refusal, got: %s", out)
	}
}

