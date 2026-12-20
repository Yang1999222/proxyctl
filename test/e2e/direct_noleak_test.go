package e2e

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

// Default compiled config must contain no DIRECT. Advanced-on whitelist is out of this PR.

func TestDirectNoleak_FreshInitApplyYAML(t *testing.T) {
	e := newEnv(t)
	_ = e.cmd("stop").Run()
	e.run("init", "--auto-port")
	e.run("apply")
	assertDefaultRuntimeNoDirect(t, e, true)
}

func TestDirectNoleak_EmptyRouteReject(t *testing.T) {
	e := newEnv(t)
	before := sharedHitsLoad()
	_ = e.cmd("stop").Run()
	e.run("init", "--auto-port")
	e.run("apply")
	assertDefaultRuntimeNoDirect(t, e, true)
	e.run("start")
	proxy := strings.TrimSpace(e.run("proxy-url"))
	assertTargetUnreachable(t, proxy, before)
}

func TestDirectNoleak_BrokenChainNoDirectHits(t *testing.T) {
	e := newEnv(t)
	proxy := e.initAndStartProxy()
	assertDefaultRuntimeNoDirect(t, e, false)
	before := sharedHitsLoad()
	stopSharedFake()
	t.Cleanup(func() { _ = startSharedFake(repoRoot(e.t)) })
	time.Sleep(400 * time.Millisecond)
	if c, err := net.DialTimeout("tcp", "10.200.0.1:18388", 300*time.Millisecond); err == nil {
		_ = c.Close()
		t.Fatal("fake node port still open")
	}
	assertTargetUnreachable(t, proxy, before)
}

func assertDefaultRuntimeNoDirect(t *testing.T, e *env, emptyRoute bool) {
	t.Helper()
	cfg := paths.ConfigYAML(e.state)
	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	scan := redactLocalAuth(t, e, text)
	if strings.Contains(scan, "MATCH,DIRECT") {
		t.Fatalf("runtime YAML contains MATCH,DIRECT")
	}
	if strings.Contains(scan, "DIRECT") {
		t.Fatalf("default runtime YAML leaked DIRECT")
	}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if mode, _ := doc["mode"].(string); strings.EqualFold(strings.TrimSpace(mode), "direct") {
		t.Fatal("runtime YAML mode=direct")
	}
	rules := yamlStringList(doc["rules"])
	if len(rules) == 0 {
		t.Fatal("runtime YAML has no rules")
	}
	last := rules[len(rules)-1]
	if emptyRoute {
		if last != "MATCH,REJECT" {
			t.Fatalf("empty route last rule=%q want MATCH,REJECT", last)
		}
		if !strings.Contains(scan, "MATCH,REJECT") {
			t.Fatal("empty route YAML missing MATCH,REJECT")
		}
	} else if last != "MATCH,ROUTE" {
		t.Fatalf("live default route last rule=%q want MATCH,ROUTE", last)
	}
	for _, line := range rules {
		if strings.Contains(line, "DIRECT") {
			t.Fatalf("default runtime rule leaked DIRECT: %s", line)
		}
	}
	for _, key := range []string{"proxies", "proxy-groups", "listeners"} {
		if strings.Contains(fmtYAML(t, doc[key]), "DIRECT") {
			t.Fatalf("%s referenced DIRECT", key)
		}
	}
}

func assertTargetUnreachable(t *testing.T, proxy string, before int64) {
	t.Helper()
	code1, err1 := httpViaProxy(proxy, "http://hop-only.invalid:18080/")
	code2, err2 := httpViaProxy(proxy, "http://10.200.0.1:18080/")
	after := sharedHitsLoad()
	if err1 == nil && code1 == http.StatusOK {
		t.Fatalf("name URL reached target: HTTP %d", code1)
	}
	if err2 == nil && code2 == http.StatusOK {
		t.Fatalf("ip URL reached target: HTTP %d", code2)
	}
	if after != before {
		t.Fatalf("target count changed: %d -> %d (DIRECT leak)", before, after)
	}
}

func redactLocalAuth(t *testing.T, e *env, text string) string {
	t.Helper()
	b, err := os.ReadFile(paths.StorePath(e.cfg))
	if err != nil {
		t.Fatal(err)
	}
	var st store.Store
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatal(err)
	}
	if st.Auth.Password != "" {
		text = strings.ReplaceAll(text, st.Auth.Password, "<local-pass>")
	}
	if st.Auth.Username != "" {
		text = strings.ReplaceAll(text, st.Auth.Username, "<local-user>")
	}
	return text
}

func yamlStringList(raw any) []string {
	switch v := raw.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func fmtYAML(t *testing.T, v any) string {
	t.Helper()
	if v == nil {
		return ""
	}
	b, err := yaml.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
