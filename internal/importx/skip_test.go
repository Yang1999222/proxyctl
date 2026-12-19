package importx

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func dupeYAML() string {
	dup := "  - {name: hk-1, type: trojan, server: 192.0.2.10, port: 443, password: " + fakePass + ", sni: t.example}\n"
	return "proxies:\n" + strings.Repeat(dup, 7) +
		"  - {name: jp-1, type: vless, server: 198.51.100.20, port: 443, uuid: 00000000-0000-4000-8000-000000000001}\n" +
		"  - {name: wg-1, type: wireguard, server: 203.0.113.30, port: 51820, private-key: " + fakePass + "}\n" +
		"  - {name: sn-1, type: snell, server: 203.0.113.31, port: 443, psk: " + fakePass + "}\n" +
		"  - {name: bad-port, type: ss, server: 203.0.113.32, port: 0, cipher: aes-128-gcm, password: " + fakePass + "}\n"
}

func TestParseYAMLSkipKinds(t *testing.T) {
	res, err := ParseYAML([]byte(dupeYAML()), "dupes", "file", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Source.Nodes) != 2 || len(res.Source.Skipped) != 9 {
		t.Fatalf("nodes=%d skipped=%+v", len(res.Source.Nodes), res.Source.Skipped)
	}
	kinds := map[string]int{}
	for _, s := range res.Source.Skipped {
		kinds[s.Kind]++
	}
	if kinds[store.IssueDuplicate] != 6 || kinds[store.IssueUnsupported] != 2 || kinds[store.IssueInvalid] != 1 {
		t.Fatalf("kinds=%v", kinds)
	}
	got := SummarizeSkips(res.Source.Skipped)
	want := &SkipSummary{Duplicate: 6, Unsupported: 2, UnsupportedTypes: map[string]int{"snell": 1, "wireguard": 1}, Invalid: 1}
	gb, _ := json.Marshal(got)
	wb, _ := json.Marshal(want)
	if string(gb) != string(wb) {
		t.Fatalf("summary=%s want %s", gb, wb)
	}
	if s := got.String(); s != "6 个重复节点；2 个协议不支持（snell×1、wireguard×1）；1 个无效节点" {
		t.Fatalf("String()=%q", s)
	}
}

func TestSummarizeSkipsEmptyAndLegacy(t *testing.T) {
	if SummarizeSkips(nil) != nil || (*SkipSummary)(nil).String() != "" {
		t.Fatal("empty skips must summarize to nil")
	}
	legacy := []store.NodeIssue{
		{Name: "a", Reason: "与节点 b 重复，已去重"},
		{Name: "w", Type: "wireguard", Reason: "节点协议暂不支持"},
		{Name: "p", Reason: "节点端口无效"},
	}
	got := SummarizeSkips(legacy)
	if got.Duplicate != 1 || got.Unsupported != 1 || got.UnsupportedTypes["wireguard"] != 1 || got.Invalid != 1 {
		t.Fatalf("legacy summary=%+v", got)
	}
}

func TestDetectVergeRevDuplicatesReportedSeparately(t *testing.T) {
	home := t.TempDir()
	cfg := filepath.Join(home, "AppData", "Roaming")
	root := filepath.Join(cfg, "io.github.clash-verge-rev.clash-verge-rev")
	writeFile(t, filepath.Join(root, "profiles.yaml"), "items:\n  - {uid: Rdupe0000001, type: remote, name: 订阅D, file: Rdupe0000001.yaml, url: '"+fakeSubURL+"'}\n")
	writeFile(t, filepath.Join(root, "profiles", "Rdupe0000001.yaml"), dupeYAML())

	cands := detectIn(home, cfg)
	if len(cands) != 1 {
		t.Fatalf("want 1 candidate, got %+v", cands)
	}
	c := cands[0]
	if !c.Supported || c.NodeCount != 2 || c.SkippedCount != 9 || c.Skip == nil {
		t.Fatalf("candidate=%+v", c)
	}
	if c.Skip.Duplicate != 6 || c.Skip.Unsupported != 2 || c.Skip.Invalid != 1 {
		t.Fatalf("skip=%+v", c.Skip)
	}
	assertNoSecrets(t, cands)
}
