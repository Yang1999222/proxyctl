package compiler

import (
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestVerifyRuntimeRedlinesAcceptsCompiledDefault(t *testing.T) {
	s := store.NewEmpty()
	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyRuntimeRedlines(out); err != nil {
		t.Fatalf("compiled default rejected: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "MATCH,REJECT") {
		t.Fatalf("default compile missing MATCH,REJECT:\n%s", out)
	}
}

func TestVerifyRuntimeRedlinesAcceptsAdvancedWhitelist(t *testing.T) {
	s := advancedIntentStore(t)
	s.AdvancedFeatures = true
	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyRuntimeRedlines(out); err != nil {
		t.Fatalf("advanced-on compile rejected: %v\n%s", err, out)
	}
}

func TestVerifyRuntimeRedlinesRejectsViolations(t *testing.T) {
	base := `
mixed-port: 17890
bind-address: 127.0.0.1
allow-lan: false
authentication:
  - "u:p"
skip-auth-prefixes: []
external-controller: ""
external-controller-unix: mihomo.sock
external-ui: ""
mode: rule
rules:
  - MATCH,REJECT
`
	if err := VerifyRuntimeRedlines([]byte(base)); err != nil {
		t.Fatalf("safe fixture rejected: %v", err)
	}
	cases := map[string]string{
		"allow-lan":            strings.Replace(base, "allow-lan: false", "allow-lan: true", 1),
		"bind":                 strings.Replace(base, "bind-address: 127.0.0.1", "bind-address: 0.0.0.0", 1),
		"no-auth":              strings.Replace(base, "authentication:\n  - \"u:p\"\n", "", 1),
		"skip-auth":            strings.Replace(base, "skip-auth-prefixes: []", "skip-auth-prefixes: [\"127.0.0.1\"]", 1),
		"match-direct":         strings.Replace(base, "MATCH,REJECT", "MATCH,DIRECT", 1),
		"tcp-controller":       strings.Replace(base, `external-controller: ""`, "external-controller: 127.0.0.1:9090", 1),
		"external-ui":          strings.Replace(base, `external-ui: ""`, "external-ui: ui", 1),
		"direct-mode":          strings.Replace(base, "mode: rule", "mode: direct", 1),
		"no-controller-socket": strings.Replace(base, "external-controller-unix: mihomo.sock\n", "", 1),
	}
	for name, doc := range cases {
		if err := VerifyRuntimeRedlines([]byte(doc)); err == nil {
			t.Errorf("%s: violating YAML was accepted", name)
		}
	}
}
