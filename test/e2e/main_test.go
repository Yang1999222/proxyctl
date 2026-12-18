package e2e

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var (
	sharedHits      atomic.Int64
	sharedFakePID   int
	sharedTarget    *http.Server
	e2eHostsReady   bool
)

func TestMain(m *testing.M) {
	if os.Getenv("PROXYCTL_E2E") != "1" {
		os.Exit(0) // skip package in `go test ./...`; use scripts/e2e-run.sh
	}
	root := repoRootForMain()
	if err := startSharedTarget(); err != nil {
		fmt.Fprintln(os.Stderr, "shared target:", err)
		os.Exit(1)
	}
	if err := startSharedFake(root); err != nil {
		fmt.Fprintln(os.Stderr, "shared fake:", err)
		os.Exit(1)
	}
	e2eHostsReady = ensureE2EHosts() == nil
	if !e2eHostsReady {
		fmt.Fprintln(os.Stderr, "e2e: skip A4 (cannot map hop-only.invalid in /etc/hosts); use scripts/e2e-run.sh")
	}
	code := m.Run()
	stopSharedFake()
	_ = sharedTarget.Close()
	os.Exit(code)
}

func ensureE2EHosts() error {
	const line = "10.200.0.1 hop-only.invalid"
	b, err := os.ReadFile("/etc/hosts")
	if err != nil {
		return err
	}
	if strings.Contains(string(b), "hop-only.invalid") {
		return nil
	}
	f, err := os.OpenFile("/etc/hosts", os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString("\n" + line + "\n")
	return err
}

func repoRootForMain() string {
	wd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func startSharedTarget() error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		sharedHits.Add(1)
		fmt.Fprintf(w, "ok hits=%d", sharedHits.Load())
	})
	ln, err := net.Listen("tcp", "10.200.0.1:18080")
	if err != nil {
		return err
	}
	sharedTarget = &http.Server{Handler: mux}
	go func() { _ = sharedTarget.Serve(ln) }()
	return waitTCP("10.200.0.1:18080", 3*time.Second)
}

func startSharedFake(root string) error {
	stopSharedFake()
	mihomo := os.Getenv("PROXYCTL_CORE")
	if mihomo == "" {
		mihomo = filepath.Join(root, "test/e2e/testdata/mihomo")
	}
	dir := filepath.Join(os.TempDir(), "proxyctl-e2e-fake")
	_ = os.MkdirAll(dir, 0o700)
	cfgSrc := filepath.Join(root, "test/e2e/testdata/fake-node.yaml")
	data, err := os.ReadFile(cfgSrc)
	if err != nil {
		return err
	}
	cfg := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfg, data, 0o600); err != nil {
		return err
	}
	logF, _ := os.Create(filepath.Join(dir, "fake.log"))
	cmd := exec.Command(mihomo, "-d", dir, "-f", cfg)
	cmd.Stdout = logF
	cmd.Stderr = logF
	if err := cmd.Start(); err != nil {
		return err
	}
	sharedFakePID = cmd.Process.Pid
	_ = cmd.Process.Release()
	return waitTCP("10.200.0.1:18388", 5*time.Second)
}

func stopSharedFake() {
	if sharedFakePID > 0 {
		_ = exec.Command("kill", "-KILL", fmt.Sprint(sharedFakePID)).Run()
		sharedFakePID = 0
	}
	killListenersOnPort(18388)
	killListenersOnPort(17899)
	time.Sleep(250 * time.Millisecond)
}

func killListenersOnPort(port int) {
	out, err := exec.Command("ss", "-ltnp").CombinedOutput()
	if err != nil {
		_ = exec.Command("fuser", "-k", fmt.Sprintf("%d/tcp", port)).Run()
		return
	}
	needle := fmt.Sprintf(":%d ", port)
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, needle) {
			continue
		}
		pid := parseSSPid(line)
		if pid > 0 {
			_ = exec.Command("kill", "-KILL", strconv.Itoa(pid)).Run()
		}
	}
}

func parseSSPid(line string) int {
	i := strings.Index(line, "pid=")
	if i < 0 {
		return 0
	}
	rest := line[i+4:]
	end := strings.IndexAny(rest, ",)")
	if end < 0 {
		return 0
	}
	pid, _ := strconv.Atoi(rest[:end])
	return pid
}

func waitTCP(addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			_ = c.Close()
			return nil
		}
		time.Sleep(80 * time.Millisecond)
	}
	return fmt.Errorf("timeout waiting for %s", addr)
}