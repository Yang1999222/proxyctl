// Package testsandbox points every proxyctl data root, OS profile directory, and the
// Mihomo control pipe at throw-away locations so test binaries never touch the
// user's real %APPDATA%\proxyctl, %LOCALAPPDATA%\proxyctl, XDG dirs, or running core.
package testsandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Env vars redirected by Apply. PROXYCTL_* are the project overrides; the rest
// cover every OS-default fallback in internal/paths and os.UserHomeDir.
var redirected = []string{
	"PROXYCTL_HOME",
	"PROXYCTL_STATE",
	"PROXYCTL_DATA",
	"APPDATA",
	"LOCALAPPDATA",
	"XDG_CONFIG_HOME",
	"XDG_STATE_HOME",
	"XDG_DATA_HOME",
	"XDG_CACHE_HOME",
	"HOME",
	"USERPROFILE",
}

var (
	originalMu sync.Mutex
	original   = map[string]string{}
	pipeSeq    atomic.Uint64
)

// Main runs the package's tests inside a fresh sandbox and exits.
func Main(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	root, err := os.MkdirTemp("", "proxyctl-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "testsandbox:", err)
		return 1
	}
	defer os.RemoveAll(root)
	if err := Apply(root); err != nil {
		fmt.Fprintln(os.Stderr, "testsandbox:", err)
		return 1
	}
	return m.Run()
}

// Apply redirects every data root under root and picks a process-unique control pipe.
// The values seen before the first Apply are kept for Original.
func Apply(root string) error {
	originalMu.Lock()
	defer originalMu.Unlock()
	for _, k := range redirected {
		if _, seen := original[k]; !seen {
			original[k] = os.Getenv(k)
		}
		dir := filepath.Join(root, k)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		if err := os.Setenv(k, dir); err != nil {
			return err
		}
	}
	if _, seen := original["PROXYCTL_CONTROLLER_PIPE"]; !seen {
		original["PROXYCTL_CONTROLLER_PIPE"] = os.Getenv("PROXYCTL_CONTROLLER_PIPE")
	}
	return os.Setenv("PROXYCTL_CONTROLLER_PIPE", uniquePipe("main"))
}

// Original returns an env var's value from before the sandbox was applied.
func Original(key string) string {
	originalMu.Lock()
	defer originalMu.Unlock()
	return original[key]
}

// Setenv gives one test its own PROXYCTL_HOME/STATE/DATA and control pipe.
func Setenv(t testing.TB) (cfgRoot, stateRoot, dataRoot string) {
	t.Helper()
	dir := t.TempDir()
	cfgRoot = filepath.Join(dir, "config")
	stateRoot = filepath.Join(dir, "state")
	dataRoot = filepath.Join(dir, "data")
	t.Setenv("PROXYCTL_HOME", cfgRoot)
	t.Setenv("PROXYCTL_STATE", stateRoot)
	t.Setenv("PROXYCTL_DATA", dataRoot)
	t.Setenv("PROXYCTL_CONTROLLER_PIPE", uniquePipe("t"))
	return cfgRoot, stateRoot, dataRoot
}

func uniquePipe(tag string) string {
	return fmt.Sprintf(`\\.\pipe\proxyctl-test-%s-%d-%d-%d`, tag, os.Getpid(), time.Now().UnixNano(), pipeSeq.Add(1))
}
