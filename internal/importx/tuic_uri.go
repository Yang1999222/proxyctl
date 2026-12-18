package importx

import (
	"errors"
	"strings"
)

func buildTuicURIResult(sourceName, nodeName, host string, port int, userinfo, query string) (Result, error) {
	uuid, token, _ := strings.Cut(userinfo, ":")
	uuid = strings.TrimSpace(uuid)
	token = strings.TrimSpace(token)
	if uuid == "" {
		return Result{}, errors.New("tuic 链接缺少 uuid")
	}
	if token == "" {
		return Result{}, errors.New("tuic 链接缺少 token/密码")
	}
	params := parseURIQuery(query)
	cfg := map[string]any{
		"name":     nodeName,
		"type":     "tuic",
		"server":   host,
		"port":     port,
		"uuid":     uuid,
		"password": token,
		"udp":      true,
	}
	if cc := params.Get("congestion_control"); cc != "" {
		cfg["congestion-control"] = cc
	}
	if alpn := params.Get("alpn"); alpn != "" {
		cfg["alpn"] = []any{alpn}
	}
	if sni := params.Get("sni"); sni != "" {
		cfg["sni"] = sni
	}
	if params.Get("allow_insecure") == "1" || strings.EqualFold(params.Get("allow_insecure"), "true") {
		cfg["skip-cert-verify"] = true
	}
	return finishURIResult(sourceName, nodeName, "tuic", host, port, cfg)
}