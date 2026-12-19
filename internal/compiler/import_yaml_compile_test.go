package compiler

import (
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/importx"
	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

// anytls / ssr are YAML-only imports (Clash Verge / CFW subscriptions); they
// must pass through the compiler unchanged and still end in REJECT, not DIRECT.
func TestCompileFromImportYAMLNewTypes(t *testing.T) {
	src := []byte(`proxies:
  - {name: at, type: anytls, server: 203.0.113.40, port: 443, password: apw, sni: at.test, client-fingerprint: chrome}
  - {name: sr, type: ssr, server: 203.0.113.41, port: 8443, cipher: aes-256-cfb, password: spw, obfs: plain, protocol: origin}
`)
	res, err := importx.ParseYAML(src, "sub", store.SourceKindFile, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range res.Source.Nodes {
		t.Run(node.Type, func(t *testing.T) {
			s := store.NewEmpty()
			s.UpsertSource(res.Source)
			if err := s.SelectNode(node.ID); err != nil {
				t.Fatal(err)
			}
			out, err := Compile(s, Options{Controller: "test.sock"})
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(out), "DIRECT") {
				t.Fatal("DIRECT leaked")
			}
			var doc map[string]any
			if err := yaml.Unmarshal(out, &doc); err != nil {
				t.Fatal(err)
			}
			var hop map[string]any
			for _, p := range doc["proxies"].([]any) {
				if m, _ := p.(map[string]any); m["type"] == node.Type {
					hop = m
				}
			}
			if hop == nil || hop["name"] != "sub:"+node.Name || hop["password"] == nil {
				t.Fatalf("no %s proxy passed through:\n%s", node.Type, out)
			}
		})
	}
}
