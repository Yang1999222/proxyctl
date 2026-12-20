package compiler

import (
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/store"
	"gopkg.in/yaml.v3"
)

func TestCompileTunSection(t *testing.T) {
	s := store.NewEmpty()
	s.Port = 17890
	s.Sources = []store.Source{{
		ID: "s", Name: "s",
		Nodes: []store.Node{{
			ID: "n", Name: "n", Type: "ss",
			Config: map[string]any{"server": "203.0.113.1", "port": 8388, "cipher": "aes-128-gcm", "password": "x"},
		}},
	}}
	_ = s.SelectNode("n")
	s.AdvancedFeatures = true
	s.Diagnostics.TunEnabled = true
	out, err := Compile(s, Options{Controller: "mihomo.sock"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "tun:") || !strings.Contains(string(out), "auto-route: true") {
		t.Fatalf("%s", out)
	}
	var doc map[string]any
	_ = yaml.Unmarshal(out, &doc)
	tun, _ := doc["tun"].(map[string]any)
	if tun["enable"] != true || tun["stack"] != "system" {
		t.Fatalf("tun=%v", tun)
	}
}

func TestCompileNoTunByDefault(t *testing.T) {
	s := store.NewEmpty()
	s.Sources = []store.Source{{
		ID: "s", Name: "s",
		Nodes: []store.Node{{
			ID: "n", Name: "n", Type: "ss",
			Config: map[string]any{"server": "203.0.113.1", "port": 8388, "cipher": "aes-128-gcm", "password": "x"},
		}},
	}}
	_ = s.SelectNode("n")
	out, err := Compile(s, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "\ntun:") {
		t.Fatalf("unexpected tun: %s", out)
	}
}
