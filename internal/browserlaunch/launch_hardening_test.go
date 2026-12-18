package browserlaunch

import (
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestBuildLaunchArgsHardeningReverse(t *testing.T) {
	p := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Port: 20000,
		Auth: store.Auth{Username: "u", Password: "p"},
		Fingerprint: store.FingerprintSpec{
			Lang: "de-DE",
		},
	}
	args := BuildLaunchArgs(p, t.TempDir(), "127.0.0.1:55555")

	var bypassVals, resolverVals []string
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "--proxy-bypass-list="); ok {
			bypassVals = append(bypassVals, v)
		}
		if v, ok := strings.CutPrefix(a, "--host-resolver-rules="); ok {
			resolverVals = append(resolverVals, v)
		}
		if strings.Contains(a, "localhost") && strings.HasPrefix(a, "--proxy-server=") {
			t.Fatalf("proxy-server must use IP literal, got %q", a)
		}
	}
	if len(bypassVals) != 1 || bypassVals[0] != "<-loopback>" {
		t.Fatalf("--proxy-bypass-list values = %v, want only <-loopback>", bypassVals)
	}
	if len(resolverVals) != 1 {
		t.Fatalf("--host-resolver-rules count = %d, want 1", len(resolverVals))
	}
	rule := resolverVals[0]
	if strings.Contains(strings.ToLower(rule), "example.com") ||
		strings.Contains(rule, "127.0.0.1 ") && !strings.Contains(rule, "EXCLUDE 127.0.0.1") {
		t.Fatalf("unexpected host-resolver rule mapping public names to loopback: %q", rule)
	}
	want := "MAP * ~NOTFOUND , EXCLUDE 127.0.0.1"
	if rule != want {
		t.Fatalf("host-resolver-rules = %q, want %q", rule, want)
	}
}