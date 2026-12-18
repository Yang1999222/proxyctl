package e2e

import (
	"net/http"
	"testing"
)

// A4: upstream node server is a hostname resolved by the system resolver on the proxyctl host.
func TestA4_NodeHostnameSystemResolver(t *testing.T) {
	if !e2eHostsReady {
		t.Skip("A4 needs /etc/hosts write (unshare root via scripts/e2e-run.sh)")
	}
	e := newEnv(t)
	proxy := e.initAndStartProxyFrom("exit-node-host.yaml")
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