package importx

import (
	"errors"
	"strings"
)

func buildVlessURIResult(sourceName, nodeName, host string, port int, uuid string, query string) (Result, error) {
	uuid = strings.TrimSpace(uuid)
	if uuid == "" {
		return Result{}, errors.New("vless 链接缺少 uuid")
	}
	params := parseURIQuery(query)
	cfg := map[string]any{
		"name":   nodeName,
		"type":   "vless",
		"server": host,
		"port":   port,
		"uuid":   uuid,
		"udp":    true,
	}
	if enc := params.Get("encryption"); enc != "" {
		cfg["encryption"] = enc
	} else {
		cfg["encryption"] = "none"
	}
	sec := strings.ToLower(params.Get("security"))
	if sec == "" {
		sec = strings.ToLower(params.Get("tls"))
	}
	switch sec {
	case "tls", "reality":
		cfg["tls"] = true
	case "true", "1":
		cfg["tls"] = true
	}
	sni := params.Get("sni")
	if sni == "" {
		sni = params.Get("peer")
	}
	if sni != "" {
		cfg["servername"] = sni
	}
	if fp := params.Get("fp"); fp != "" {
		cfg["client-fingerprint"] = fp
	}
	if flow := params.Get("flow"); flow != "" {
		cfg["flow"] = flow
	}
	net := strings.ToLower(params.Get("type"))
	if net == "" {
		net = "tcp"
	}
	cfg["network"] = net
	switch net {
	case "ws", "http":
		ws := map[string]any{}
		if path := params.Get("path"); path != "" {
			ws["path"] = path
		}
		if h := params.Get("host"); h != "" {
			ws["headers"] = map[string]any{"Host": h}
		}
		if len(ws) > 0 {
			cfg["ws-opts"] = ws
		}
	case "grpc":
		if svc := params.Get("serviceName"); svc != "" {
			cfg["grpc-opts"] = map[string]any{"grpc-service-name": svc}
		} else if path := params.Get("path"); path != "" {
			cfg["grpc-opts"] = map[string]any{"grpc-service-name": path}
		}
	}
	return finishURIResult(sourceName, nodeName, "vless", host, port, cfg)
}