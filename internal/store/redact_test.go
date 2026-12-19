package store

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRedactNodeMasksImportedSecretFields(t *testing.T) {
	const secret = "fake-secret-value"
	n := Node{ID: "n1", Name: "ssr", Type: "ssr", Config: map[string]any{
		"server":         "192.0.2.1",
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
	if strings.Contains(string(b), secret) {
		t.Fatalf("redacted node leaks secret: %s", b)
	}
	if out.Config["protocol"] != "auth_aes128_md5" || out.Config["server"] != "192.0.2.1" {
		t.Fatalf("non-secret fields changed: %+v", out.Config)
	}
	if n.Config["protocol-param"] != "1:"+secret {
		t.Fatal("RedactNode mutated the input")
	}
}
