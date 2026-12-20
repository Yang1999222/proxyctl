package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/store"
)

var (
	apiSecretKeys = map[string]bool{
		"username": true, "password": true, "passwd": true,
		"uuid": true, "private-key": true, "private_key": true,
		"token": true, "psk": true, "auth": true, "secret": true,
		"private-key-passphrase": true, "client-key": true,
		"protocol-param": true, "uri": true,
		"proxy_url": true, "http_proxy_url": true,
	}
	credentialURLRe   = regexp.MustCompile(`(?i)\b(?:https?|socks5h?|ss|ssr|vmess|vless|trojan|hysteria2|hy2|tuic)://[^\s"'<>]+`)
	subscriptionURLRe = regexp.MustCompile(`(?i)https?://[^\s"'<>]*(?:subscribe|subscription|[?&](?:token|key|auth|password)=)[^\s"'<>]*`)
)

// wrapAPIRedact scrubs credentials from every /api response except the two
// explicit copy-proxy POST endpoints.
func wrapAPIRedact(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r == nil || !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		rw := &redactResponseWriter{
			ResponseWriter: w,
			allowPlaintext: allowPlaintextProxyCreds(r),
			status:         http.StatusOK,
		}
		next.ServeHTTP(rw, r)
		rw.finish()
	})
}

func allowPlaintextProxyCreds(r *http.Request) bool {
	if r == nil || r.Method != http.MethodPost {
		return false
	}
	path := r.URL.Path
	if path == "/api/proxy-url" {
		return true
	}
	const prefix = "/api/profiles/"
	const suffix = "/proxy-url"
	if strings.HasPrefix(path, prefix) && strings.HasSuffix(path, suffix) {
		id := strings.TrimSuffix(strings.TrimPrefix(path, prefix), suffix)
		return id != "" && !strings.Contains(id, "/")
	}
	return false
}

type redactResponseWriter struct {
	http.ResponseWriter
	allowPlaintext bool
	status         int
	wroteHeader    bool
	finished       bool
	buf            bytes.Buffer
}

func (w *redactResponseWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
	if w.allowPlaintext {
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *redactResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.allowPlaintext {
		return w.ResponseWriter.Write(p)
	}
	return w.buf.Write(p)
}

func (w *redactResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *redactResponseWriter) finish() {
	if w.finished {
		return
	}
	w.finished = true
	if w.allowPlaintext {
		if !w.wroteHeader {
			w.ResponseWriter.WriteHeader(http.StatusOK)
		}
		return
	}
	body := redactAPIBytes(w.buf.Bytes())
	w.ResponseWriter.Header().Del("Content-Length")
	if !w.wroteHeader {
		w.status = http.StatusOK
	}
	w.ResponseWriter.WriteHeader(w.status)
	if len(body) > 0 {
		_, _ = w.ResponseWriter.Write(body)
	}
}

func allowPlaintextAPIResponse(w http.ResponseWriter) bool {
	rw, ok := w.(*redactResponseWriter)
	return ok && rw.allowPlaintext
}

func writeJSONValue(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func redactAPIValue(v any) any {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return v
	}
	return redactAPITree(decoded)
}

func redactAPIBytes(body []byte) []byte {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return body
	}
	if trimmed[0] == '{' || trimmed[0] == '[' {
		var decoded any
		if err := json.Unmarshal(trimmed, &decoded); err == nil {
			out, err := json.Marshal(redactAPITree(decoded))
			if err == nil {
				if bytes.HasSuffix(body, []byte("\n")) {
					return append(out, '\n')
				}
				return out
			}
		}
	}
	return []byte(redactAPIText(string(body)))
}

func redactAPITree(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		sourceLike := looksLikeSource(t)
		for k, child := range t {
			lk := strings.ToLower(k)
			if apiSecretKeys[lk] || strings.Contains(lk, "password") || strings.Contains(lk, "private") {
				if lk == "auth" {
					if _, isMap := child.(map[string]any); isMap {
						out[k] = redactAPITree(child)
						continue
					}
				}
				if lk == "uri" || lk == "proxy_url" || lk == "http_proxy_url" {
					out[k] = redactCredentialString(stringifyJSON(child))
					continue
				}
				out[k] = "***"
				continue
			}
			if sourceLike && lk == "url" {
				out[k] = ""
				continue
			}
			if lk == "error" || lk == "fetch_error" || strings.HasSuffix(lk, "_error") {
				out[k] = store.RedactSecretURLs(redactAPIText(stringifyJSON(child)))
				continue
			}
			out[k] = redactAPITree(child)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, child := range t {
			out[i] = redactAPITree(child)
		}
		return out
	case string:
		return redactAPIText(t)
	default:
		return v
	}
}

func looksLikeSource(m map[string]any) bool {
	if _, ok := m["nodes"]; ok {
		return true
	}
	kind, _ := m["kind"].(string)
	if kind != store.SourceKindURL && kind != store.SourceKindFile {
		return false
	}
	_, hasURL := m["url"]
	_, hasName := m["name"]
	_, hasID := m["id"]
	return hasURL && (hasName || hasID)
}

func stringifyJSON(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return ""
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return ""
		}
		return string(b)
	}
}

func redactAPIText(s string) string {
	if s == "" {
		return s
	}
	s = subscriptionURLRe.ReplaceAllString(s, "***")
	s = credentialURLRe.ReplaceAllStringFunc(s, redactCredentialString)
	return s
}

func redactCredentialString(raw string) string {
	if raw == "" {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		if credentialURLRe.MatchString(raw) && strings.Contains(raw, "@") {
			return "***"
		}
		return redactAPITextLoose(raw)
	}
	if u.User == nil {
		if isShareScheme(u.Scheme) {
			return "***"
		}
		return raw
	}
	user := u.User.Username()
	pass, hasPass := u.User.Password()
	if user == "***" && (!hasPass || pass == "***" || pass == "") {
		return raw
	}
	u.User = url.User("***")
	return u.String()
}

func redactAPITextLoose(s string) string {
	if strings.Contains(s, "@") && credentialURLRe.MatchString(s) {
		return credentialURLRe.ReplaceAllString(s, "***")
	}
	return s
}

func isShareScheme(scheme string) bool {
	switch strings.ToLower(scheme) {
	case "ss", "ssr", "vmess", "vless", "trojan", "hysteria2", "hy2", "tuic":
		return true
	default:
		return false
	}
}
