package compiler

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/importx"
	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

// Clash YAML transport/TLS fields must reach mihomo verbatim: only name is rewritten.
func TestCompileFromImportYAMLPreservesTransportFields(t *testing.T) {
	src := []byte(`proxies:
  - name: tr-ws
    type: trojan
    server: 203.0.113.50
    port: 443
    password: tpw
    sni: t.example
    skip-cert-verify: true
    alpn: [h2, http/1.1]
    client-fingerprint: chrome
    udp: true
    network: ws
    ws-opts: {path: /tr, headers: {Host: cdn.example}}
  - name: tr-grpc
    type: trojan
    server: 203.0.113.51
    port: 443
    password: tpw2
    sni: t.example
    network: grpc
    grpc-opts: {grpc-service-name: gsvc}
  - name: vl-reality
    type: vless
    server: 203.0.113.52
    port: 443
    uuid: 00000000-0000-0000-0000-000000000007
    network: tcp
    tls: true
    udp: true
    flow: xtls-rprx-vision
    servername: www.example.com
    client-fingerprint: chrome
    reality-opts: {public-key: FakePubKey, short-id: 0a1b}
  - name: vl-grpc-reality
    type: vless
    server: 203.0.113.53
    port: 443
    uuid: 00000000-0000-0000-0000-000000000008
    network: grpc
    tls: true
    servername: www.example.com
    client-fingerprint: chrome
    reality-opts: {public-key: FakePubKey2}
    grpc-opts: {grpc-service-name: gsvc, grpc-mode: gun}
`)
	var orig struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(src, &orig); err != nil {
		t.Fatal(err)
	}
	res, err := importx.ParseYAML(src, "sub", store.SourceKindFile, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for i, node := range res.Source.Nodes {
		t.Run(node.Name, func(t *testing.T) {
			s := store.NewEmpty()
			s.UpsertSource(res.Source)
			if err := s.SelectNode(node.ID); err != nil {
				t.Fatal(err)
			}
			out, err := Compile(s, Options{Controller: "test.sock"})
			if err != nil {
				t.Fatal(err)
			}
			var doc map[string]any
			if err := yaml.Unmarshal(out, &doc); err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			for _, p := range doc["proxies"].([]any) {
				if m, _ := p.(map[string]any); m["name"] == "sub:"+node.Name {
					got = m
				}
			}
			if got == nil {
				t.Fatalf("proxy %s missing:\n%s", node.Name, out)
			}
			want := make(map[string]any, len(orig.Proxies[i]))
			for k, v := range orig.Proxies[i] {
				want[k] = v
			}
			want["name"] = "sub:" + node.Name
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("compiled proxy differs from YAML input\n got=%v\nwant=%v", got, want)
			}
		})
	}
}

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
