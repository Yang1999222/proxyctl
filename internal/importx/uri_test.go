package importx

import (
	"encoding/base64"
	"testing"
)

func TestParseProxyURI(t *testing.T) {
	res, err := ParseProxyURI("住宅落地", "socks5h://alice:secret@203.0.113.50:10800")
	if err != nil {
		t.Fatal(err)
	}
	n := res.Source.Nodes[0]
	if n.Config["username"] != "alice" || n.Config["password"] != "secret" {
		t.Fatalf("auth=%v", n.Config)
	}
}

func TestParseProxyURIPasswordWithAt(t *testing.T) {
	res, err := ParseProxyURI("slot", "socks5://alice:p@ss/word@203.0.113.50:10800")
	if err != nil {
		t.Fatal(err)
	}
	n := res.Source.Nodes[0]
	if n.Config["username"] != "alice" || n.Config["password"] != "p@ss/word" {
		t.Fatalf("auth=%v", n.Config)
	}
}

func TestParseProxyURISSPlain(t *testing.T) {
	res, err := ParseProxyURI("sub", "ss://aes-128-gcm:secret@203.0.113.1:8388#hk-node")
	if err != nil {
		t.Fatal(err)
	}
	n := res.Source.Nodes[0]
	if n.Type != "ss" || n.Name != "hk-node" {
		t.Fatalf("node=%+v", n)
	}
	if n.Config["cipher"] != "aes-128-gcm" || n.Config["password"] != "secret" {
		t.Fatalf("config=%v", n.Config)
	}
}

func TestParseProxyURIRejectsLoopback(t *testing.T) {
	_, err := ParseProxyURI("x", "socks5://127.0.0.1:1080")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestParseProxyURIVMess(t *testing.T) {
	payload := `{"v":"2","ps":"hk-vm","add":"203.0.113.10","port":"8443","id":"00000000-0000-0000-0000-000000000001","aid":"0","net":"tcp"}`
	b64 := base64.StdEncoding.EncodeToString([]byte(payload))
	res, err := ParseProxyURI("air", "vmess://"+b64)
	if err != nil {
		t.Fatal(err)
	}
	n := res.Source.Nodes[0]
	if n.Type != "vmess" || n.Name != "hk-vm" || n.Config["uuid"] == "" {
		t.Fatalf("node=%+v", n)
	}
}

func TestParseProxyURIVLess(t *testing.T) {
	raw := "vless://00000000-0000-0000-0000-000000000002@203.0.113.11:443?encryption=none&security=tls&sni=edge.example#vl-node"
	res, err := ParseProxyURI("air", raw)
	if err != nil {
		t.Fatal(err)
	}
	n := res.Source.Nodes[0]
	if n.Type != "vless" || n.Name != "vl-node" || n.Config["servername"] != "edge.example" {
		t.Fatalf("node=%+v", n)
	}
}

func TestParseProxyURIHysteria2(t *testing.T) {
	raw := "hysteria2://hpass@203.0.113.40:443?sni=hy.example&insecure=1#hy-node"
	res, err := ParseProxyURI("air", raw)
	if err != nil {
		t.Fatal(err)
	}
	n := res.Source.Nodes[0]
	if n.Type != "hysteria2" || n.Config["sni"] != "hy.example" || n.Config["skip-cert-verify"] != true {
		t.Fatalf("node=%+v", n)
	}
}

func TestParseProxyURIHy2Alias(t *testing.T) {
	raw := "hy2://aliaspw@203.0.113.41:8443#hy2n"
	res, err := ParseProxyURI("air", raw)
	if err != nil {
		t.Fatal(err)
	}
	if res.Source.Nodes[0].Type != "hysteria2" {
		t.Fatalf("type=%v", res.Source.Nodes[0].Type)
	}
}

func TestParseProxyURITuic(t *testing.T) {
	raw := "tuic://33333333-3333-3333-3333-333333333333:tok@203.0.113.42:443?congestion_control=bbr&alpn=h3&sni=tuic.test#tuic-n"
	res, err := ParseProxyURI("air", raw)
	if err != nil {
		t.Fatal(err)
	}
	n := res.Source.Nodes[0]
	if n.Type != "tuic" || n.Config["uuid"] == "" || n.Config["congestion-control"] != "bbr" {
		t.Fatalf("node=%+v", n)
	}
}

func TestParseProxyURITrojan(t *testing.T) {
	raw := "trojan://secr3t@203.0.113.9:443?sni=cdn.example.com#us-01"
	res, err := ParseProxyURI("air", raw)
	if err != nil {
		t.Fatal(err)
	}
	n := res.Source.Nodes[0]
	if n.Type != "trojan" || n.Config["sni"] != "cdn.example.com" {
		t.Fatalf("node=%+v", n)
	}
}

func TestParseProxyURIRejectsHTTP(t *testing.T) {
	_, err := ParseProxyURI("x", "http://203.0.113.1:80")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestSplitProxyURIIPv6(t *testing.T) {
	_, user, host, _, err := splitProxyURI("socks5://u:p@[2001:db8::1]:1080")
	if err != nil {
		t.Fatal(err)
	}
	if user != "u:p" || host != "[2001:db8::1]:1080" {
		t.Fatalf("user=%q host=%q", user, host)
	}
}