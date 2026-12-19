package importx

import "strings"

// applyURITLS copies TLS options shared by trojan/vless share links.
func applyURITLS(cfg map[string]any, params uriQuery) {
	if fp := params.Get("fp"); fp != "" {
		cfg["client-fingerprint"] = fp
	}
	if alpn := params.Get("alpn"); alpn != "" {
		var list []any
		for _, a := range strings.Split(alpn, ",") {
			if a = strings.TrimSpace(a); a != "" {
				list = append(list, a)
			}
		}
		if len(list) > 0 {
			cfg["alpn"] = list
		}
	}
	if uriTruthy(params.Get("allowInsecure")) || uriTruthy(params.Get("insecure")) {
		cfg["skip-cert-verify"] = true
	}
}

// applyURITransport maps type=ws|grpc (+ path/host/serviceName) to mihomo
// ws-opts / grpc-opts. Network is only set when the link names one.
func applyURITransport(cfg map[string]any, params uriQuery) {
	net := strings.ToLower(params.Get("type"))
	if net == "" {
		return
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
}

func uriTruthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes":
		return true
	}
	return false
}
