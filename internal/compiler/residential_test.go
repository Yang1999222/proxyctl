package compiler

import (
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func TestCompileResidentialDialerProxy(t *testing.T) {
	s := store.NewEmpty()
	s.Sources = []store.Source{{
		ID: "src",
		Nodes: []store.Node{{
			ID: "n1", Name: "e", Type: "ss",
			Config: map[string]any{
				"type": "ss", "server": "203.0.113.1", "port": 8388,
				"cipher": "aes-128-gcm", "password": "x",
			},
		}},
	}}
	if err := s.SelectNode("n1"); err != nil {
		t.Fatal(err)
	}
	s.AdvancedFeatures = true
	res := store.DefaultResidentialSlots()
	res.Slots[0].URI = "socks5h://u:p@203.0.113.9:1080"
	s.Residential = res
	out, err := Compile(s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	body := string(out)
	if !strings.Contains(body, "dialer-proxy") || !strings.Contains(body, "res:slot1") {
		t.Fatalf("missing residential compile:\n%s", body)
	}
	if !strings.Contains(body, "RESIDENTIAL") {
		t.Fatal("missing RESIDENTIAL group")
	}
}
