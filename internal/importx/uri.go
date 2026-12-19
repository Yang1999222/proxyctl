package importx

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

// MaxProxyURILen is the upper bound for pasted proxy share links.
const MaxProxyURILen = 4096

// SupportedProxyTypes returns share-link (URI) types; YAML additionally accepts anytls and ssr.
func SupportedProxyTypes() []string {
	return []string{"ss", "vmess", "vless", "trojan", "hysteria2", "tuic", "socks5"}
}

// ParseProxyURI imports one node from a share link (P0 白名单全系 URI)。
// Userinfo/host use the last '@' before ? or # (vpnkit-style).
func ParseProxyURI(sourceName, rawURI string) (Result, error) {
	sourceName = strings.TrimSpace(sourceName)
	if sourceName == "" || len(sourceName) > store.MaxSourceNameBytes {
		return Result{}, errors.New("请填写 1–100 字节的来源名称")
	}
	rawURI = strings.TrimSpace(rawURI)
	if rawURI == "" || len(rawURI) > MaxProxyURILen {
		return Result{}, errors.New("代理链接为空或过长")
	}
	if strings.HasPrefix(strings.ToLower(rawURI), "vmess://") {
		return parseVMessURI(sourceName, rawURI)
	}
	scheme, userinfo, hostport, fragment, err := splitProxyURI(rawURI)
	if err != nil {
		return Result{}, fmt.Errorf("无法解析链接：%w", err)
	}
	host, port, err := parseHostPort(hostport)
	if err != nil {
		return Result{}, err
	}
	if reason := store.BlockedServerReason(host); reason != "" {
		return Result{}, errors.New(reason)
	}
	user, pass := splitUserPass(userinfo)

	nodeName := sourceName
	if frag := strings.TrimSpace(fragment); frag != "" {
		nodeName = truncate(frag, 240)
	}

	switch scheme {
	case "socks5", "socks5h":
		return buildSocks5URIResult(sourceName, nodeName, host, port, user, pass)
	case "ss":
		method, password, err := decodeSSCredentials(userinfo)
		if err != nil {
			return Result{}, err
		}
		return buildSSURIResult(sourceName, nodeName, host, port, method, password)
	case "trojan":
		password := strings.TrimSpace(userinfo)
		if password == "" {
			return Result{}, errors.New("trojan 链接缺少密码")
		}
		return buildTrojanURIResult(sourceName, nodeName, host, port, password, parseURIQuery(queryStringFromRawURI(rawURI)))
	case "vless":
		return buildVlessURIResult(sourceName, nodeName, host, port, userinfo, queryStringFromRawURI(rawURI))
	case "hysteria2", "hy2":
		return buildHysteria2URIResult(sourceName, nodeName, host, port, userinfo, queryStringFromRawURI(rawURI))
	case "tuic":
		return buildTuicURIResult(sourceName, nodeName, host, port, userinfo, queryStringFromRawURI(rawURI))
	default:
		return Result{}, fmt.Errorf("URI 协议 %q 不在 P0 粘贴白名单；请用 YAML 导入或检查链接", scheme)
	}
}

func parseHostPort(hostport string) (string, int, error) {
	host, portStr, err := net.SplitHostPort(hostport)
	if err != nil {
		if i := strings.LastIndex(hostport, ":"); i > 0 && i < len(hostport)-1 {
			host = hostport[:i]
			portStr = hostport[i+1:]
		} else {
			return "", 0, errors.New("缺少端口")
		}
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, errors.New("端口无效")
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return "", 0, errors.New("缺少主机")
	}
	return host, port, nil
}

func splitUserPass(userinfo string) (user, pass string) {
	if userinfo == "" {
		return "", ""
	}
	user, pass, _ = strings.Cut(userinfo, ":")
	return user, pass
}

func buildSocks5URIResult(sourceName, nodeName, host string, port int, user, pass string) (Result, error) {
	cfg := map[string]any{
		"name":   nodeName,
		"type":   "socks5",
		"server": host,
		"port":   port,
		"udp":    true,
	}
	if user != "" {
		cfg["username"] = user
	}
	if pass != "" {
		cfg["password"] = pass
	}
	return finishURIResult(sourceName, nodeName, "socks5", host, port, cfg)
}

func buildSSURIResult(sourceName, nodeName, host string, port int, method, password string) (Result, error) {
	cfg := map[string]any{
		"name":     nodeName,
		"type":     "ss",
		"server":   host,
		"port":     port,
		"cipher":   method,
		"password": password,
		"udp":      true,
	}
	return finishURIResult(sourceName, nodeName, "ss", host, port, cfg)
}

func buildTrojanURIResult(sourceName, nodeName, host string, port int, password string, params uriQuery) (Result, error) {
	cfg := map[string]any{
		"name":     nodeName,
		"type":     "trojan",
		"server":   host,
		"port":     port,
		"password": password,
		"udp":      true,
	}
	sni := params.Get("sni")
	if sni == "" {
		sni = params.Get("peer")
	}
	if sni != "" {
		cfg["sni"] = sni
	}
	applyURITLS(cfg, params)
	applyURITransport(cfg, params)
	return finishURIResult(sourceName, nodeName, "trojan", host, port, cfg)
}

func finishURIResult(sourceName, nodeName, typ, host string, port int, cfg map[string]any) (Result, error) {
	id := store.NodeID(typ, host, port, cfg)
	n := store.Node{ID: id, Name: nodeName, Type: typ, Config: cfg}
	var warns []string
	if store.IsPrivateServer(host) {
		warns = append(warns, fmt.Sprintf("节点 %q 使用私网地址 %s（已允许）", nodeName, host))
	}
	now := time.Now().UTC()
	return Result{
		Source: store.Source{
			ID:      store.SourceID(sourceName),
			Name:    sourceName,
			Kind:    store.SourceKindFile,
			Updated: now,
			Nodes:   []store.Node{n},
		},
		Warns: warns,
	}, nil
}
