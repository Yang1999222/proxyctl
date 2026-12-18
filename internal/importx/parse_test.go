package importx

import "testing"

func TestParseYAML(t *testing.T) {
	data := []byte(`
proxies:
  - name: hk
    type: ss
    server: 203.0.113.10
    port: 8388
    cipher: aes-128-gcm
    password: x
  - name: bad-local
    type: ss
    server: 127.0.0.1
    port: 7890
    cipher: aes-128-gcm
    password: x
  - name: socks
    type: socks5
    server: 203.0.113.11
    port: 1080
`)
	res, err := ParseYAML(data, "demo", "file", "", "", "s_demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Source.Nodes) != 2 {
		t.Fatalf("nodes=%+v", res.Source.Nodes)
	}
	if res.Source.Nodes[0].Name != "hk" || res.Source.Nodes[1].Name != "socks" {
		t.Fatalf("nodes=%+v", res.Source.Nodes)
	}
	if len(res.Source.Skipped) != 1 || res.Source.Skipped[0].Name != "bad-local" {
		t.Fatalf("skipped=%+v", res.Source.Skipped)
	}
}

func TestParseRejectsEmpty(t *testing.T) {
	_, err := ParseYAML([]byte("proxies: []"), "x", "file", "", "", "")
	if err == nil {
		t.Fatal("expected error")
	}
}
