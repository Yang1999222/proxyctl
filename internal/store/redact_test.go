package store

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRedactNodeMasksImportedSecretFields(t *testing.T) {
	const secret = "fake-secret-value"
	const secretUser = "fake-node-username"
	n := Node{ID: "n1", Name: "ssr", Type: "ssr", Config: map[string]any{
		"server":         "192.0.2.1",
		"username":       secretUser,
		"password":       secret,
		"protocol":       "auth_aes128_md5",
		"protocol-param": "1:" + secret,
		"obfs":           "plain",
		"reality-opts":   map[string]any{"public-key": "pub", "private-key": secret},
	}}
	out := RedactNode(n)
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), secret) || strings.Contains(string(b), secretUser) {
		t.Fatalf("redacted node leaks secret: %s", b)
	}
	if out.Config["username"] != "***" {
		t.Fatalf("username not masked: %+v", out.Config)
	}
	if out.Config["protocol"] != "auth_aes128_md5" || out.Config["server"] != "192.0.2.1" {
		t.Fatalf("non-secret fields changed: %+v", out.Config)
	}
	if n.Config["protocol-param"] != "1:"+secret {
		t.Fatal("RedactNode mutated the input")
	}
}

func TestRedactSecretURLsMasksTokens(t *testing.T) {
	const token = "sub-token-must-not-appear"
	in := `Get "https://sub.example/api?token=` + token + `": dial tcp`
	out := RedactSecretURLs(in)
	if strings.Contains(out, token) || strings.Contains(out, "https://") {
		t.Fatalf("url leaked: %s", out)
	}
	if !strings.Contains(out, "***") {
		t.Fatalf("expected mask, got %s", out)
	}
	uri := RedactSecretURLs("bad socks5h://user:pass@203.0.113.9:1080")
	if strings.Contains(uri, "user:pass") || strings.Contains(uri, "socks5h://") {
		t.Fatalf("proxy uri leaked: %s", uri)
	}
}
