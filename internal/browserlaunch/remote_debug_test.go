package browserlaunch

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func remoteDebugArgs(args []string) []string {
	var out []string
	for _, a := range args {
		l := strings.ToLower(a)
		if strings.Contains(l, "remote-debugging") || strings.Contains(l, "remote-allow-origins") {
			out = append(out, a)
		}
	}
	return out
}

func TestProductionLaunchNeverRemoteDebugging(t *testing.T) {
	t.Setenv("PROXYCTL_ACCEPTANCE_BROWSER_CDP", "1")
	p := store.BrowserProfile{ID: "prof_0123456789ab", Port: 20000, Auth: store.Auth{Username: "u", Password: "p"}}
	dir := filepath.Join(t.TempDir(), "browser")

	if got := remoteDebugArgs(BuildLaunchArgs(p, dir, "127.0.0.1:55555")); len(got) != 0 {
		t.Fatalf("BuildLaunchArgs must never enable remote debugging, got %v", got)
	}
	m := NewManager()
	if m.AcceptanceRemoteDebugging() {
		t.Fatal("new Manager must not enable remote debugging, even with the env switch set")
	}
	if got := remoteDebugArgs(m.launchArgs(p, dir, "127.0.0.1:55555")); len(got) != 0 {
		t.Fatalf("default Manager launch must not enable remote debugging, got %v", got)
	}
}

func TestAcceptanceRemoteDebuggingIsLoopbackRandomPortOnly(t *testing.T) {
	p := store.BrowserProfile{ID: "prof_0123456789ab", Port: 20000, Auth: store.Auth{Username: "u", Password: "p"}}
	m := NewManager()
	m.EnableAcceptanceRemoteDebugging()
	got := remoteDebugArgs(m.launchArgs(p, filepath.Join(t.TempDir(), "browser"), "127.0.0.1:55555"))
	if len(got) != 1 || got[0] != "--remote-debugging-port=0" {
		t.Fatalf("acceptance launch must add only --remote-debugging-port=0 (no address/origin overrides), got %v", got)
	}
}
