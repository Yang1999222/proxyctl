// Package importx parses Clash/Mihomo YAML proxies into store nodes.
//
// IMPORTANT: never import github.com/metacubex/* — GPL boundary.
package importx

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

// YAML whitelist — full matrix in docs/P2-IMPORTX.md (P2.6).
var supportedTypes = map[string]bool{
	"ss": true, "vmess": true, "vless": true,
	"trojan": true, "hysteria2": true, "tuic": true,
	"socks5": true, "anytls": true, "ssr": true,
}

func typeSupported(typ string) bool { return supportedTypes[typ] }

// Parse error codes let callers (local config detection) explain why a file
// cannot be imported without echoing file content.
const (
	CodeEmpty          = "empty"
	CodeTooLarge       = "too_large"
	CodeBadName        = "bad_name"
	CodeYAML           = "yaml"
	CodeNoProxies      = "no_proxies"
	CodeProvidersOnly  = "providers_only"
	CodeTooMany        = "too_many"
	CodeNoneImportable = "none_importable"
)

// ParseError is a content-free import failure.
type ParseError struct {
	Code string
	Msg  string
}

func (e *ParseError) Error() string { return e.Msg }

func parseErr(code, msg string) error { return &ParseError{Code: code, Msg: msg} }

var yamlQuoted = regexp.MustCompile("`[^`]*`|\"[^\"]*\"|'[^']*'")

// yamlErrMsg keeps line numbers from yaml errors but drops quoted values,
// which may be node passwords or subscription URLs.
func yamlErrMsg(err error) string {
	msg := yamlQuoted.ReplaceAllString(err.Error(), "…")
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return "无法解析 YAML：" + msg
}

// Result is the parsed source ready to upsert into the store.
type Result struct {
	Source store.Source
	Warns  []string
}

// ParseYAML imports only the top-level proxies list.
func ParseYAML(data []byte, name, kind, rawURL, fetchVia, sourceID string) (Result, error) {
	if len(data) == 0 {
		return Result{}, parseErr(CodeEmpty, "配置为空")
	}
	if len(data) > store.MaxImportBytes {
		return Result{}, parseErr(CodeTooLarge, "配置超过 10 MiB")
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > store.MaxSourceNameBytes {
		return Result{}, parseErr(CodeBadName, "请填写 1–100 字节的来源名称")
	}
	data = normalizeText(data)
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
		Proxies        []map[string]any `yaml:"proxies"`
		ProxyProviders map[string]any   `yaml:"proxy-providers"`
	}
	if err := yaml.Unmarshal(data, &input); err != nil {
		return Result{}, parseErr(CodeYAML, yamlErrMsg(err))
	}
	if len(input.Proxies) == 0 {
		if len(input.ProxyProviders) > 0 {
			return Result{}, parseErr(CodeProvidersOnly, "节点在 proxy-providers 订阅里，文件本身没有节点；请在「来源」页添加该订阅链接")
		}
		return Result{}, parseErr(CodeNoProxies, "此文件没有节点（proxies 为空）")
	}
	if len(input.Proxies) > store.MaxNodesPerSource {
		return Result{}, parseErr(CodeTooMany, "节点超过 3000 个")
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
		issue.Kind = store.IssueInvalid
		switch {
		case strings.TrimSpace(nname) == "" || len(nname) > 240:
			issue.Reason = "节点名称为空或过长"
		case !typeSupported(typ):
			issue.Reason = "节点协议暂不支持"
			issue.Type = typ
			issue.Kind = store.IssueUnsupported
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
			issue.Kind = store.IssueDuplicate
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
		return Result{}, parseErr(CodeNoneImportable, "没有可导入的节点："+summarizeSkipped(skipped))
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

// summarizeSkipped groups skip reasons, e.g. "节点协议暂不支持（wireguard×1）；节点端口无效×2".
func summarizeSkipped(skipped []store.NodeIssue) string {
	var order []string
	counts := map[string]int{}
	types := map[string]map[string]int{}
	for _, s := range skipped {
		if _, ok := counts[s.Reason]; !ok {
			order = append(order, s.Reason)
		}
		counts[s.Reason]++
		if !typeSupported(s.Type) && s.Type != "" {
			if types[s.Reason] == nil {
				types[s.Reason] = map[string]int{}
			}
			types[s.Reason][truncate(s.Type, 20)]++
		}
	}
	parts := make([]string, 0, len(order))
	for _, r := range order {
		if ts := types[r]; len(ts) > 0 {
			names := make([]string, 0, len(ts))
			for t := range ts {
				names = append(names, t)
			}
			sort.Strings(names)
			for i, t := range names {
				names[i] = fmt.Sprintf("%s×%d", t, ts[t])
			}
			parts = append(parts, r+"（"+strings.Join(names, "、")+"）")
			continue
		}
		parts = append(parts, fmt.Sprintf("%s×%d", r, counts[r]))
	}
	return strings.Join(parts, "；")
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
