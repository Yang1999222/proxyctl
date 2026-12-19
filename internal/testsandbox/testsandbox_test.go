package testsandbox

import (
	"os"
	"strings"
	"testing"
)

func TestMain(m *testing.M) { Main(m) }

func TestMainRedirectsEveryRoot(t *testing.T) {
	tmp := strings.ToLower(os.TempDir())
	for _, k := range redirected {
		if v := strings.ToLower(os.Getenv(k)); !strings.HasPrefix(v, tmp) {
			t.Errorf("%s = %q, want under %q", k, v, tmp)
		}
	}
	if p := os.Getenv("PROXYCTL_CONTROLLER_PIPE"); !strings.Contains(p, "proxyctl-test-") {
		t.Errorf("PROXYCTL_CONTROLLER_PIPE = %q, want sandbox pipe", p)
	}
}

func TestSetenvGivesEachTestItsOwnPipeAndRoots(t *testing.T) {
	seen := map[string]bool{}
	for _, name := range []string{"a", "b"} {
		t.Run(name, func(t *testing.T) {
			cfg, st, data := Setenv(t)
			pipe := os.Getenv("PROXYCTL_CONTROLLER_PIPE")
			for _, v := range []string{cfg, st, data, pipe} {
				if seen[v] {
					t.Fatalf("%q reused across tests", v)
				}
				seen[v] = true
			}
		})
	}
}
