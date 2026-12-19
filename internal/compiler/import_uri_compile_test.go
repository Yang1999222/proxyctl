package compiler

import (
	"encoding/base64"
	"reflect"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/importx"
	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

// Closes TEST-PLAN URI gap: importx → store → compiler without live mihomo or airport.
func TestCompileFromImportURI(t *testing.T) {
	vmessB64 := base64.StdEncoding.EncodeToString([]byte(
		`{"v":"2","ps":"uri-vm","add":"203.0.113.30","port":443,"id":"11111111-1111-1111-1111-111111111111","aid":0,"net":"tcp"}`,
	))
	cases := []struct {
		name string
		uri  string
		typ  string
		key  string
		want any
	}{
		{
			name: "vmess",
			uri:  "vmess://" + vmessB64,
			typ:  "vmess",
			key:  "uuid",
			want: "11111111-1111-1111-1111-111111111111",
		},
		{
			name: "vless",
			uri:  "vless://22222222-2222-2222-2222-222222222222@203.0.113.31:443?encryption=none&security=tls&sni=edge.test#uri-vl",
			typ:  "vless",
			key:  "uuid",
			want: "22222222-2222-2222-2222-222222222222",
		},
		{
			name: "vless-reality",
			uri:  "vless://33333333-3333-3333-3333-333333333333@203.0.113.34:443?security=reality&sni=www.example.com&fp=chrome&pbk=FakePubKey&sid=0a1b&flow=xtls-rprx-vision#uri-vr",
			typ:  "vless",
			key:  "reality-opts",
			want: map[string]any{"public-key": "FakePubKey", "short-id": "0a1b"},
		},
		{
			name: "trojan-ws",
			uri:  "trojan://tpw@203.0.113.35:443?sni=t.example&type=ws&path=%2Ftr#uri-tw",
			typ:  "trojan",
			key:  "ws-opts",
			want: map[string]any{"path": "/tr"},
		},
		{
			name: "hysteria2",
			uri:  "hysteria2://hsecret@203.0.113.32:443?sni=hy.test#uri-hy2",
			typ:  "hysteria2",
			key:  "password",
			want: "hsecret",
		},
		{
			name: "tuic",
			uri:  "tuic://55555555-5555-5555-5555-555555555555:tpw@203.0.113.33:443#uri-tuic",
			typ:  "tuic",
			key:  "uuid",
			want: "55555555-5555-5555-5555-555555555555",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := importx.ParseProxyURI("paste", tc.uri)
			if err != nil {
				t.Fatal(err)
			}
			s := store.NewEmpty()
			s.UpsertSource(res.Source)
			node := res.Source.Nodes[0]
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
			proxies, _ := doc["proxies"].([]any)
			var hop map[string]any
			for _, p := range proxies {
				m, _ := p.(map[string]any)
				if m["type"] == tc.typ {
					hop = m
					break
				}
			}
			if hop == nil {
				t.Fatalf("no %s proxy in:\n%s", tc.typ, out)
			}
			if hop["type"] != tc.typ {
				t.Fatalf("type=%v", hop["type"])
			}
			if !reflect.DeepEqual(hop[tc.key], tc.want) {
				t.Fatalf("%s=%v want %v", tc.key, hop[tc.key], tc.want)
			}
			wantName := "paste:" + node.Name
			if hop["name"] != wantName {
				t.Fatalf("namespaced name=%v want %q", hop["name"], wantName)
			}
		})
	}
}
