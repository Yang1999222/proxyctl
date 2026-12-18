package importx

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/store"
)

type vmessPayload struct {
	V    string `json:"v"`
	PS   string `json:"ps"`
	Add  string `json:"add"`
	Port any    `json:"port"`
	ID   string `json:"id"`
	AID  any    `json:"aid"`
	Net  string `json:"net"`
	Type string `json:"type"`
	Host string `json:"host"`
	Path string `json:"path"`
	TLS  string `json:"tls"`
	SNI  string `json:"sni"`
	ALPN string `json:"alpn"`
	FP   string `json:"fp"`
}

func parseVMessURI(sourceName, rawURI string) (Result, error) {
	lower := strings.ToLower(rawURI)
	if !strings.HasPrefix(lower, "vmess://") {
		return Result{}, errors.New("缺少 vmess://")
	}
	rest := rawURI[len("vmess://"):]
	fragment := ""
	if i := strings.Index(rest, "#"); i >= 0 {
		fragment = rest[i+1:]
		rest = rest[:i]
	}
	if j := strings.Index(rest, "?"); j >= 0 {
		rest = rest[:j]
	}
	data, err := decodeFlexibleBase64(rest)
	if err != nil {
		return Result{}, fmt.Errorf("vmess 载荷无法解码：%w", err)
	}
	var p vmessPayload
	if err := json.Unmarshal(data, &p); err != nil {
		return Result{}, fmt.Errorf("vmess JSON 无效：%w", err)
	}
	host := strings.TrimSpace(p.Add)
	if host == "" {
		return Result{}, errors.New("vmess 缺少 add")
	}
	port, err := anyPort(p.Port)
	if err != nil {
		return Result{}, err
	}
	if reason := store.BlockedServerReason(host); reason != "" {
		return Result{}, errors.New(reason)
	}
	uuid := strings.TrimSpace(p.ID)
	if uuid == "" {
		return Result{}, errors.New("vmess 缺少 id")
	}
	nodeName := strings.TrimSpace(sourceName)
	if frag := strings.TrimSpace(fragment); frag != "" {
		nodeName = truncate(frag, 240)
	} else if ps := strings.TrimSpace(p.PS); ps != "" {
		nodeName = truncate(ps, 240)
	}
	alterID, _ := anyInt(p.AID)

	cfg := map[string]any{
		"name":    nodeName,
		"type":    "vmess",
		"server":  host,
		"port":    port,
		"uuid":    uuid,
		"alterId": alterID,
		"cipher":  "auto",
		"udp":     true,
	}
	net := strings.ToLower(strings.TrimSpace(p.Net))
	if net == "" {
		net = "tcp"
	}
	cfg["network"] = net
	if strings.EqualFold(strings.TrimSpace(p.TLS), "tls") || strings.TrimSpace(p.SNI) != "" {
		cfg["tls"] = true
		sni := strings.TrimSpace(p.SNI)
		if sni == "" {
			sni = strings.TrimSpace(p.Host)
		}
		if sni != "" {
			cfg["servername"] = sni
		}
	}
	if fp := strings.TrimSpace(p.FP); fp != "" {
		cfg["client-fingerprint"] = fp
	}
	switch net {
	case "ws", "http":
		ws := map[string]any{}
		if path := strings.TrimSpace(p.Path); path != "" {
			ws["path"] = path
		}
		if h := strings.TrimSpace(p.Host); h != "" {
			ws["headers"] = map[string]any{"Host": h}
		}
		if len(ws) > 0 {
			cfg["ws-opts"] = ws
		}
	case "grpc":
		if path := strings.TrimSpace(p.Path); path != "" {
			cfg["grpc-opts"] = map[string]any{"grpc-service-name": path}
		}
	}
	return finishURIResult(sourceName, nodeName, "vmess", host, port, cfg)
}

func decodeFlexibleBase64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("空载荷")
	}
	s = strings.ReplaceAll(s, "-", "+")
	s = strings.ReplaceAll(s, "_", "/")
	if m := len(s) % 4; m != 0 {
		s += strings.Repeat("=", 4-m)
	}
	out, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "="))
	}
	return out, nil
}

func anyPort(v any) (int, error) {
	switch t := v.(type) {
	case nil:
		return 0, errors.New("缺少端口")
	case float64:
		return int(t), nil
	case int:
		return t, nil
	case string:
		p, err := strconv.Atoi(strings.TrimSpace(t))
		if err != nil || p < 1 || p > 65535 {
			return 0, errors.New("端口无效")
		}
		return p, nil
	default:
		return 0, errors.New("端口无效")
	}
}

func anyInt(v any) (int, error) {
	switch t := v.(type) {
	case nil:
		return 0, nil
	case float64:
		return int(t), nil
	case int:
		return t, nil
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		if err != nil {
			return 0, nil
		}
		return n, nil
	default:
		return 0, nil
	}
}