package importx

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

const (
	fakePass   = "fake-Pa55-do-not-leak"
	fakeSubURL = "https://sub.example.com/api/v1/client/subscribe?token=fake-sub-token"
)

func TestDetectLocalCandidatesNeverNil(t *testing.T) {
	if DetectLocalCandidates() == nil {
		t.Fatal("expected non-nil empty slice, got nil")
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func nodesYAML(extra string) string {
	return `mixed-port: 7890
mode: rule
proxies:
  - {name: tro-1, type: trojan, server: 192.0.2.10, port: 443, password: ` + fakePass + `, sni: t.example}
  - name: any-1
    type: anytls
    server: 198.51.100.20
    port: 443
    password: ` + fakePass + `
  - name: wg-1
    type: wireguard
    server: 203.0.113.30
    port: 51820
    private-key: ` + fakePass + `
` + extra + `proxy-groups:
  - {name: PROXY, type: select, proxies: [tro-1, any-1]}
rules:
  - MATCH,PROXY
`
}

func byLabel(cands []Candidate) map[string]Candidate {
	m := map[string]Candidate{}
	for _, c := range cands {
		m[c.Label] = c
	}
	return m
}

func TestDetectCFWLayout(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".config", "clash")
	writeFile(t, filepath.Join(root, "config.yaml"), "mixed-port: 7890\nallow-lan: false\nexternal-controller: 127.0.0.1:9090\nsecret: \"\"\n")
	writeFile(t, filepath.Join(root, "cfw-settings.yaml"), "theme: 0\nhideTrayIcon: false\ntrayOrders: []\n")
	writeFile(t, filepath.Join(root, "profiles", "list.yml"), `files:
  - url: `+fakeSubURL+`
    time: 1700000000000.yml
    name: 我的机场
    selected: []
    mode: rule
  - url: ''
    time: ../../escape.yml
    name: evil
  - url: ''
    time: 1700000000001.yml
    name: ''
index: 0
`)
	writeFile(t, filepath.Join(root, "profiles", "1700000000000.yml"), nodesYAML(""))
	writeFile(t, filepath.Join(root, "profiles", "1700000000001.yml"), "\uFEFF"+strings.ReplaceAll(nodesYAML(""), "\n", "\r\n"))
	writeFile(t, filepath.Join(root, "profiles", "1600000000000.yml"), nodesYAML(""))
	writeFile(t, filepath.Join(home, ".config", "escape.yml"), nodesYAML(""))

	cands := detectIn(home, "")
	got := byLabel(cands)
	if len(cands) != 2 {
		t.Fatalf("want 2 candidates, got %+v", cands)
	}
	main, ok := got["Clash for Windows · 我的机场"]
	if !ok || !main.Supported || main.NodeCount != 2 || main.SkippedCount != 1 || main.Name != "我的机场" {
		t.Fatalf("list.yml profile: %+v", main)
	}
	if c := got["Clash for Windows · 1700000000001"]; !c.Supported || c.NodeCount != 2 {
		t.Fatalf("BOM+CRLF profile without name: %+v", c)
	}
	for _, c := range cands {
		switch filepath.Base(c.Path) {
		case "config.yaml", "cfw-settings.yaml", "list.yml", "escape.yml", "1600000000000.yml":
			t.Fatalf("non-node, stale or escaping file offered: %+v", c)
		}
	}
	assertNoSecrets(t, cands)
}

func TestDetectPlainClashWithoutIndex(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".config", "clash")
	writeFile(t, filepath.Join(root, "config.yaml"), nodesYAML(""))
	writeFile(t, filepath.Join(root, "profiles", "a.yaml"), nodesYAML(""))
	writeFile(t, filepath.Join(root, "profiles", "override.yaml"), "prepend: []\n")
	cands := detectIn(home, "")
	got := byLabel(cands)
	if len(cands) != 2 || !got["Clash · config"].Supported || !got["Clash · a"].Supported {
		t.Fatalf("plain clash dir: %+v", cands)
	}
}

func TestDetectCFWEmptyProfilesExplains(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".config", "clash")
	writeFile(t, filepath.Join(root, "config.yaml"), "mixed-port: 7890\n")
	writeFile(t, filepath.Join(root, "cfw-settings.yaml"), "theme: 0\n")
	cands := detectIn(home, "")
	if len(cands) != 1 || cands[0].Supported || !strings.Contains(cands[0].Unavailable, "没有找到含节点") {
		t.Fatalf("want one explanatory entry, got %+v", cands)
	}
}

func TestDetectVergeRevLayout(t *testing.T) {
	home := t.TempDir()
	cfg := filepath.Join(home, "AppData", "Roaming")
	root := filepath.Join(cfg, "io.github.clash-verge-rev.clash-verge-rev")
	writeFile(t, filepath.Join(root, "verge.yaml"), "theme_mode: light\nverge_mixed_port: 7897\n")
	writeFile(t, filepath.Join(root, "clash-verge.yaml"), nodesYAML(""))
	writeFile(t, filepath.Join(root, "profiles.yaml"), `current: RabcDEF12345
items:
  - {uid: RabcDEF12345, type: remote, name: 订阅A, file: RabcDEF12345.yaml, url: '`+fakeSubURL+`'}
  - {uid: LlocalXYZ999, type: local, name: 本地B, file: LlocalXYZ999.yaml}
  - {uid: Mmerge000001, type: merge, name: Merge, file: Merge.yaml}
  - {uid: Rproviders01, type: remote, name: 仅Provider, file: Rproviders01.yaml}
  - {uid: Rssr00000001, type: remote, name: 只有WG, file: Rssr00000001.yaml}
`)
	p := filepath.Join(root, "profiles")
	writeFile(t, filepath.Join(p, "RabcDEF12345.yaml"), nodesYAML(`  - {name: ssr-1, type: ssr, server: 192.0.2.40, port: 8443, cipher: aes-256-cfb, password: `+fakePass+`, obfs: plain, protocol: auth_aes128_md5, protocol-param: "1:`+fakePass+`"}
`))
	writeFile(t, filepath.Join(p, "LlocalXYZ999.yaml"), "proxies:\n  - {name: s, type: ss, server: 198.51.100.7, port: 8388, cipher: aes-128-gcm, password: "+fakePass+"}\n")
	writeFile(t, filepath.Join(p, "Merge.yaml"), "profile:\n  store-selected: true\n")
	writeFile(t, filepath.Join(p, "Rproviders01.yaml"), "proxy-providers:\n  a:\n    type: http\n    url: "+fakeSubURL+"\n    path: ./a.yaml\nproxy-groups:\n  - {name: P, type: select, use: [a]}\n")
	writeFile(t, filepath.Join(p, "Rssr00000001.yaml"), "proxies:\n  - {name: w, type: wireguard, server: 203.0.113.9, port: 51820, private-key: "+fakePass+"}\n")
	writeFile(t, filepath.Join(p, "rRules000001.yaml"), "prepend: []\nappend: []\ndelete: []\n")
	writeFile(t, filepath.Join(p, "Rorphan00001.yaml"), nodesYAML(""))

	cands := detectIn(home, cfg)
	got := byLabel(cands)
	if c := got["Clash Verge Rev · 订阅A"]; !c.Supported || c.NodeCount != 3 || c.SkippedCount != 1 {
		t.Fatalf("remote profile: %+v", c)
	}
	if c := got["Clash Verge Rev · 本地B"]; !c.Supported || c.NodeCount != 1 {
		t.Fatalf("local profile: %+v", c)
	}
	if c := got["Clash Verge Rev · 仅Provider"]; c.Supported || !strings.Contains(c.Unavailable, "proxy-providers") {
		t.Fatalf("providers-only: %+v", c)
	}
	if c := got["Clash Verge Rev · 只有WG"]; c.Supported || !strings.Contains(c.Unavailable, "wireguard×1") {
		t.Fatalf("unsupported-only: %+v", c)
	}
	for _, c := range cands {
		switch filepath.Base(c.Path) {
		case "Merge.yaml", "rRules000001.yaml", "clash-verge.yaml", "verge.yaml", "profiles.yaml", "Rorphan00001.yaml":
			t.Fatalf("non-node or stale file offered: %+v", c)
		}
	}
	if len(cands) != 4 {
		t.Fatalf("want 4 candidates, got %d: %+v", len(cands), cands)
	}
	assertNoSecrets(t, cands)
}

func TestDetectMihomoPartyLayout(t *testing.T) {
	home := t.TempDir()
	cfg := filepath.Join(home, "cfg")
	root := filepath.Join(cfg, "mihomo-party")
	writeFile(t, filepath.Join(root, "profile.yaml"), "current: abc\nitems:\n  - {id: abc, name: Party订阅, type: remote, url: '"+fakeSubURL+"'}\n")
	writeFile(t, filepath.Join(root, "profiles", "abc.yaml"), nodesYAML(""))
	cands := detectIn(home, cfg)
	if len(cands) != 1 || cands[0].Label != "mihomo-party · Party订阅" || !cands[0].Supported {
		t.Fatalf("party: %+v", cands)
	}
}

func assertNoSecrets(t *testing.T, cands []Candidate) {
	t.Helper()
	b, err := json.Marshal(cands)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{fakePass, "fake-sub-token", "sub.example.com", "192.0.2.10", "198.51.100.20"} {
		if strings.Contains(string(b), s) {
			t.Fatalf("candidate JSON leaks %q: %s", s, b)
		}
	}
}

func TestSafeFileNameRejectsTraversal(t *testing.T) {
	for _, bad := range []string{"", ".", "..", "../x.yml", `..\x.yml`, "a/b.yml", `C:\x.yml`, "C:x.yml"} {
		if safeFileName(bad) {
			t.Fatalf("accepted %q", bad)
		}
	}
	if !safeFileName("1700000000000.yml") {
		t.Fatal("rejected plain name")
	}
}

func utf16LE(s string, bom bool) []byte {
	u := utf16.Encode([]rune(s))
	var out []byte
	if bom {
		out = append(out, 0xFF, 0xFE)
	}
	for _, r := range u {
		out = binary.LittleEndian.AppendUint16(out, r)
	}
	return out
}

func TestParseYAMLEncodings(t *testing.T) {
	src := nodesYAML("")
	cases := map[string][]byte{
		"utf8-bom":      append([]byte{0xEF, 0xBB, 0xBF}, src...),
		"crlf":          []byte(strings.ReplaceAll(src, "\n", "\r\n")),
		"utf16le-bom":   utf16LE(src, true),
		"utf16le-nobom": utf16LE(src, false),
	}
	for name, data := range cases {
		res, err := ParseYAML(data, "enc", "file", "", "", "")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(res.Source.Nodes) != 2 {
			t.Fatalf("%s: nodes=%d", name, len(res.Source.Nodes))
		}
	}
}

func TestParseYAMLErrorCodes(t *testing.T) {
	cases := []struct {
		name, data, code string
	}{
		{"base-config", "mixed-port: 7890\nmode: rule\n", CodeNoProxies},
		{"providers-only", "proxy-providers:\n  a: {type: http, url: '" + fakeSubURL + "', path: ./a.yaml}\n", CodeProvidersOnly},
		{"unsupported-only", "proxies:\n  - {name: w, type: wireguard, server: 203.0.113.9, port: 51820, private-key: " + fakePass + "}\n", CodeNoneImportable},
		{"bad-yaml", "proxies: `" + fakePass + "`\n", CodeYAML},
		{"wrong-shape", "proxies: \"" + fakePass + "\"\n", CodeYAML},
	}
	for _, tc := range cases {
		_, err := ParseYAML([]byte(tc.data), "x", "file", "", "", "")
		var pe *ParseError
		if !errors.As(err, &pe) || pe.Code != tc.code {
			t.Fatalf("%s: want code %s, got %v", tc.name, tc.code, err)
		}
		if strings.Contains(err.Error(), fakePass) || strings.Contains(err.Error(), "fake-sub-token") {
			t.Fatalf("%s: error leaks content: %v", tc.name, err)
		}
	}
}

func TestParseYAMLMixedTypesAndAnchors(t *testing.T) {
	data := []byte(`base: &tls
  tls: true
  skip-cert-verify: false
proxies:
  - {name: ss, type: ss, server: 192.0.2.1, port: 8388, cipher: aes-128-gcm, password: p}
  - {name: vm, type: vmess, server: 192.0.2.2, port: 443, uuid: 00000000-0000-4000-8000-000000000000, alterId: 0, cipher: auto}
  - name: vl
    <<: *tls
    type: vless
    server: 192.0.2.3
    port: 443
    uuid: 00000000-0000-4000-8000-000000000001
    reality-opts: {public-key: fakepub, short-id: ab}
    client-fingerprint: chrome
  - {name: tr, type: trojan, server: 192.0.2.4, port: 443, password: p}
  - {name: hy2, type: hysteria2, server: 192.0.2.5, port: 443, password: p}
  - {name: tu, type: tuic, server: 192.0.2.6, port: 443, uuid: 00000000-0000-4000-8000-000000000002, password: p}
  - {name: so, type: socks5, server: 192.0.2.7, port: 1080}
  - {name: at, type: anytls, server: 192.0.2.8, port: 443, password: p}
  - {name: sr, type: ssr, server: 192.0.2.9, port: 443, cipher: aes-256-cfb, password: p, obfs: plain, protocol: origin}
  - {name: wg, type: wireguard, server: 192.0.2.10, port: 51820, private-key: k}
  - {name: sn, type: snell, server: 192.0.2.11, port: 443, psk: k}
`)
	res, err := ParseYAML(data, "mixed", "file", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Source.Nodes) != 9 || len(res.Source.Skipped) != 2 {
		t.Fatalf("nodes=%d skipped=%+v", len(res.Source.Nodes), res.Source.Skipped)
	}
	vl := res.Source.Nodes[2]
	if vl.Config["tls"] != true || vl.Config["reality-opts"] == nil {
		t.Fatalf("anchor merge / unknown fields not passed through: %+v", vl.Config)
	}
}
