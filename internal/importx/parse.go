// Package importx parses Clash/Mihomo YAML proxies into store nodes.
//
// IMPORTANT: never import github.com/metacubex/* — GPL boundary.
package importx

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

// P0 whitelist — full matrix in docs/P2-IMPORTX.md (P2.6).
var supportedTypes = map[string]bool{
	"ss": true, "vmess": true, "vless": true,
	"trojan": true, "hysteria2": true, "tuic": true,
	"socks5": true,
}

func typeSupported(typ string) bool { return supportedTypes[typ] }

// Result is the parsed source ready to upsert into the store.
type Result struct {
	Source store.Source
	Warns  []string
}

// ParseYAML imports only the top-level proxies list.
func ParseYAML(data []byte, name, kind, rawURL, fetchVia, sourceID string) (Result, error) {
	if len(data) == 0 || len(data) > store.MaxImportBytes {
		return Result{}, errors.New("配置为空或超过 10 MiB")
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > store.MaxSourceNameBytes {
		return Result{}, errors.New("请填写 1–100 字节的来源名称")
	}
	if sourceID == "" {
		sourceID = store.SourceID(name)
	}
	if kind == "" {
		if rawURL != "" {
			kind = store.SourceKindURL
		} else {
			kind = store.SourceKindFile
		}
	}

	var input struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(data, &input); err != nil {
		return Result{}, fmt.Errorf("无法解析 YAML：%w", err)
	}
	if len(input.Proxies) == 0 || len(input.Proxies) > store.MaxNodesPerSource {
		return Result{}, errors.New("配置需要包含 1–3000 个 proxies 节点")
	}

	var (
		nodes   []store.Node
		skipped []store.NodeIssue
		warns   []string
		seenID  = map[string]string{}
	)
	for i, p := range input.Proxies {
		issue := store.NodeIssue{Index: i + 1}
		nname, _ := p["name"].(string)
		typ, _ := p["type"].(string)
		server, _ := p["server"].(string)
		issue.Name = truncate(nname, 240)
		port := asInt(p["port"])
		if typeSupported(typ) {
			issue.Type = typ
		}
		switch {
		case strings.TrimSpace(nname) == "" || len(nname) > 240:
			issue.Reason = "节点名称为空或过长"
		case !typeSupported(typ):
			issue.Reason = "节点协议不在 P0 白名单"
			issue.Type = typ
		case strings.TrimSpace(server) == "" || len(server) > 253:
			issue.Reason = "节点服务器缺失或过长"
		case port < 1 || port > 65535:
			issue.Reason = "节点端口无效"
		default:
			if reason := store.BlockedServerReason(server); reason != "" {
				issue.Reason = reason
			}
		}
		if issue.Reason != "" {
			skipped = append(skipped, issue)
			continue
		}
		id := store.NodeID(typ, server, port, p)
		if prev, ok := seenID[id]; ok {
			issue.Reason = "与节点 " + prev + " 重复，已去重"
			skipped = append(skipped, issue)
			continue
		}
		seenID[id] = nname
		cfg := cloneMap(p)
		n := store.Node{ID: id, Name: nname, Type: typ, Config: cfg}
		if store.IsPrivateServer(server) {
			warns = append(warns, fmt.Sprintf("节点 %q 使用私网地址 %s（已允许）", nname, server))
		}
		nodes = append(nodes, n)
	}
	if len(nodes) == 0 {
		return Result{}, errors.New("没有可导入的节点；请检查跳过原因")
	}
	now := time.Now().UTC()
	return Result{
		Source: store.Source{
			ID:       sourceID,
			Name:     name,
			Kind:     kind,
			URL:      rawURL,
			FetchVia: fetchVia,
			Updated:  now,
			Nodes:    nodes,
			Skipped:  skipped,
		},
		Warns: warns,
	}, nil
}

func asInt(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(t))
		return n
	default:
		return 0
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
