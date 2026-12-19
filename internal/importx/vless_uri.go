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
		"name":    nodeName,
		"type":    "vless",
		"server":  host,
		"port":    port,
		"uuid":    uuid,
		"udp":     true,
		"network": "tcp",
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
	case "tls", "reality", "true", "1":
		cfg["tls"] = true
	}
	sni := params.Get("sni")
	if sni == "" {
		sni = params.Get("peer")
	}
	if sni != "" {
		cfg["servername"] = sni
	}
	applyURITLS(cfg, params)
	if flow := params.Get("flow"); flow != "" {
		cfg["flow"] = flow
	}
	if sec == "reality" {
		pbk := params.Get("pbk")
		if pbk == "" {
			return Result{}, errors.New("vless REALITY 链接缺少 pbk（公钥）")
		}
		reality := map[string]any{"public-key": pbk}
		if sid := params.Get("sid"); sid != "" {
			reality["short-id"] = sid
		}
		cfg["reality-opts"] = reality
		if _, ok := cfg["client-fingerprint"]; !ok {
			cfg["client-fingerprint"] = "chrome"
		}
	}
	applyURITransport(cfg, params)
	return finishURIResult(sourceName, nodeName, "vless", host, port, cfg)
}
