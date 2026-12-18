package importx

import (
	"errors"
	"strings"
)

func buildHysteria2URIResult(sourceName, nodeName, host string, port int, password, query string) (Result, error) {
	password = strings.TrimSpace(password)
	if password == "" {
		return Result{}, errors.New("hysteria2 链接缺少密码")
	}
	params := parseURIQuery(query)
	cfg := map[string]any{
		"name":     nodeName,
		"type":     "hysteria2",
		"server":   host,
		"port":     port,
		"password": password,
	}
	if sni := params.Get("sni"); sni != "" {
		cfg["sni"] = sni
	}
	if params.Get("insecure") == "1" || strings.EqualFold(params.Get("insecure"), "true") {
		cfg["skip-cert-verify"] = true
	}
	return finishURIResult(sourceName, nodeName, "hysteria2", host, port, cfg)
}