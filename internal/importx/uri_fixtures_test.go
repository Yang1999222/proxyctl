package importx

import (
	"encoding/base64"
	"testing"
)

func TestParseProxyURIFixtures(t *testing.T) {
	vmessWS := base64.StdEncoding.EncodeToString([]byte(
		`{"v":"2","ps":"ws-node","add":"203.0.113.20","port":443,"id":"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee","aid":0,"net":"ws","path":"/v2","host":"cdn.example","tls":"tls","sni":"cdn.example"}`,
	))
	cases := []struct {
		name     string
		source   string
		uri      string
		wantType string
		wantName string
	}{
		{name: "socks5h", source: "s", uri: "socks5h://u:p@203.0.113.1:1080#n1", wantType: "socks5", wantName: "n1"},
		{name: "ss", source: "s", uri: "ss://aes-256-gcm:pw@203.0.113.2:8388", wantType: "ss", wantName: "s"},
		{name: "trojan", source: "s", uri: "trojan://sec@203.0.113.3:443?sni=t.example#tro", wantType: "trojan", wantName: "tro"},
		{name: "vmess", source: "s", uri: "vmess://" + vmessWS, wantType: "vmess", wantName: "ws-node"},
		{name: "vless", source: "s", uri: "vless://bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb@203.0.113.4:443?encryption=none&security=tls&sni=v.example#vl", wantType: "vless", wantName: "vl"},
		{name: "hysteria2", source: "s", uri: "hysteria2://hp@203.0.113.5:443#h2", wantType: "hysteria2", wantName: "h2"},
		{name: "tuic", source: "s", uri: "tuic://44444444-4444-4444-4444-444444444444:pw@203.0.113.6:443#tc", wantType: "tuic", wantName: "tc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := ParseProxyURI(tc.source, tc.uri)
			if err != nil {
				t.Fatal(err)
			}
			n := res.Source.Nodes[0]
			if n.Type != tc.wantType || n.Name != tc.wantName {
				t.Fatalf("got type=%q name=%q", n.Type, n.Name)
			}
		})
	}
}

func TestParseProxyURIVMessWS(t *testing.T) {
	payload := `{"v":"2","add":"203.0.113.21","port":8443,"id":"cccccccc-cccc-cccc-cccc-cccccccccccc","net":"ws","path":"/ws","host":"h.example","tls":"tls","sni":"h.example"}`
	b64 := base64.RawURLEncoding.EncodeToString([]byte(payload))
	res, err := ParseProxyURI("air", "vmess://"+b64+"#frag-name")
	if err != nil {
		t.Fatal(err)
	}
	n := res.Source.Nodes[0]
	if n.Name != "frag-name" {
		t.Fatalf("name=%q", n.Name)
	}
	ws, ok := n.Config["ws-opts"].(map[string]any)
	if !ok || ws["path"] != "/ws" {
		t.Fatalf("ws-opts=%v", n.Config["ws-opts"])
	}
	if n.Config["tls"] != true {
		t.Fatalf("tls=%v", n.Config["tls"])
	}
}

func TestParseProxyURIVLessWS(t *testing.T) {
	raw := "vless://dddddddd-dddd-dddd-dddd-dddddddddddd@203.0.113.22:443?type=ws&path=%2Fpath&host=ws.host&security=tls&sni=ws.host#wsv"
	res, err := ParseProxyURI("air", raw)
	if err != nil {
		t.Fatal(err)
	}
	n := res.Source.Nodes[0]
	if n.Config["network"] != "ws" || n.Config["servername"] != "ws.host" {
		t.Fatalf("config=%v", n.Config)
	}
}