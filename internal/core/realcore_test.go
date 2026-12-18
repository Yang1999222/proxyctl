package core

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func freeLoopbackPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func realCoreYAML(port int, controllerKey, controller string) string {
	return fmt.Sprintf(`mixed-port: %d
bind-address: 127.0.0.1
allow-lan: false
ipv6: false
authentication:
  - "rc-user:rc-pass"
skip-auth-prefixes: []
external-controller: ""
external-ui: ""
%s: %q
geodata-mode: false
geo-auto-update: false
find-process-mode: "off"
mode: rule
log-level: info
rules:
  - MATCH,REJECT
`, port, controllerKey, controller)
}

func dialable(port int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 300*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// TestRealCoreHotReload exercises ReloadYAML against a running mihomo.
// Opt-in: PROXYCTL_REAL_CORE=<path to mihomo binary>.
func TestRealCoreHotReload(t *testing.T) {
	bin := os.Getenv("PROXYCTL_REAL_CORE")
	if bin == "" {
		t.Skip("PROXYCTL_REAL_CORE not set")
	}
	home := t.TempDir()
	controllerKey, controller := "external-controller-unix", filepath.Join(home, "mihomo.sock")
	if runtime.GOOS == "windows" {
		controllerKey = "external-controller-pipe"
		controller = fmt.Sprintf(`\\.\pipe\proxyctl-realcore-test-%d`, time.Now().UnixNano())
	}
	ctrl := NewController(controller)

	portA, portB := freeLoopbackPort(t), freeLoopbackPort(t)
	cfg := filepath.Join(home, "config.yaml")
	if err := os.WriteFile(cfg, []byte(realCoreYAML(portA, controllerKey, controller)), 0o600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	cmd := exec.Command(bin, "-d", home, "-f", cfg)
	cmd.Stdout, cmd.Stderr = &logs, &logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		if t.Failed() {
			t.Logf("mihomo output:\n%s", logs.String())
		}
	})

	deadline := time.Now().Add(10 * time.Second)
	for !Alive(context.Background(), ctrl) {
		if time.Now().After(deadline) {
			t.Fatal("mihomo controller not ready")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !dialable(portA) {
		t.Fatalf("initial listener %d not up", portA)
	}

	newYAML := realCoreYAML(portB, controllerKey, controller)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	res, err := API(ctx, ctrl, http.MethodPut, "/configs?force=true", bytes.NewReader([]byte(newYAML)))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("raw YAML body: status=%d want 400", res.StatusCode)
	}

	if err := ReloadYAML(ctx, ctrl, []byte(newYAML)); err != nil {
		t.Fatalf("ReloadYAML on running core: %v", err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for !dialable(portB) {
		if time.Now().After(deadline) {
			t.Fatalf("new listener %d not up after reload", portB)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
