package importx

import (
	"reflect"
	"testing"
)

func TestParseProxyURIVLessReality(t *testing.T) {
	raw := "vless://00000000-0000-0000-0000-000000000003@203.0.113.12:443?encryption=none&security=reality&sni=www.example.com&fp=firefox&pbk=FakePubKey_abc-123&sid=0a1b&flow=xtls-rprx-vision&type=tcp#vr"
	res, err := ParseProxyURI("air", raw)
	if err != nil {
		t.Fatal(err)
	}
	c := res.Source.Nodes[0].Config
	want := map[string]any{"public-key": "FakePubKey_abc-123", "short-id": "0a1b"}
	if !reflect.DeepEqual(c["reality-opts"], want) {
		t.Fatalf("reality-opts=%v", c["reality-opts"])
	}
	if c["tls"] != true || c["servername"] != "www.example.com" || c["client-fingerprint"] != "firefox" ||
		c["flow"] != "xtls-rprx-vision" || c["network"] != "tcp" {
		t.Fatalf("config=%v", c)
	}
}

func TestParseProxyURIVLessRealityDefaultsFingerprint(t *testing.T) {
	raw := "vless://00000000-0000-0000-0000-000000000004@203.0.113.13:443?security=reality&sni=www.example.com&pbk=FakePubKey#vr2"
	res, err := ParseProxyURI("air", raw)
	if err != nil {
		t.Fatal(err)
	}
	c := res.Source.Nodes[0].Config
	if c["client-fingerprint"] != "chrome" {
		t.Fatalf("client-fingerprint=%v", c["client-fingerprint"])
	}
	if ro, _ := c["reality-opts"].(map[string]any); ro["short-id"] != nil {
		t.Fatalf("short-id should be absent: %v", ro)
	}
}

func TestParseProxyURIVLessRealityRequiresPublicKey(t *testing.T) {
	raw := "vless://00000000-0000-0000-0000-000000000005@203.0.113.14:443?security=reality&sni=www.example.com&sid=0a1b#vr3"
	if _, err := ParseProxyURI("air", raw); err == nil {
		t.Fatal("REALITY link without pbk must be rejected, not imported as plain TLS")
	}
}

func TestParseProxyURIVLessWSPercentDecoded(t *testing.T) {
	raw := "vless://00000000-0000-0000-0000-000000000006@203.0.113.15:443?security=tls&sni=edge.example&type=ws&path=%2Fws%3Fed%3D2048&host=cdn.example#vw"
	res, err := ParseProxyURI("air", raw)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"path": "/ws?ed=2048", "headers": map[string]any{"Host": "cdn.example"}}
	if got := res.Source.Nodes[0].Config["ws-opts"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("ws-opts=%v", got)
	}
}

func TestParseProxyURITrojanWS(t *testing.T) {
	raw := "trojan://secr3t@203.0.113.16:443?security=tls&sni=t.example&type=ws&path=%2Ftr&host=cdn.example&alpn=h2%2Chttp%2F1.1&fp=chrome&allowInsecure=1#tw"
	res, err := ParseProxyURI("air", raw)
	if err != nil {
		t.Fatal(err)
	}
	c := res.Source.Nodes[0].Config
	if c["sni"] != "t.example" || c["network"] != "ws" || c["client-fingerprint"] != "chrome" ||
		c["skip-cert-verify"] != true || c["udp"] != true {
		t.Fatalf("config=%v", c)
	}
	if !reflect.DeepEqual(c["alpn"], []any{"h2", "http/1.1"}) {
		t.Fatalf("alpn=%v", c["alpn"])
	}
	want := map[string]any{"path": "/tr", "headers": map[string]any{"Host": "cdn.example"}}
	if !reflect.DeepEqual(c["ws-opts"], want) {
		t.Fatalf("ws-opts=%v", c["ws-opts"])
	}
}

func TestParseProxyURITrojanGRPC(t *testing.T) {
	raw := "trojan://secr3t@203.0.113.17:443?sni=t.example&type=grpc&serviceName=gsvc#tg"
	res, err := ParseProxyURI("air", raw)
	if err != nil {
		t.Fatal(err)
	}
	c := res.Source.Nodes[0].Config
	if c["network"] != "grpc" || !reflect.DeepEqual(c["grpc-opts"], map[string]any{"grpc-service-name": "gsvc"}) {
		t.Fatalf("config=%v", c)
	}
}

func TestParseProxyURITrojanPlainHasNoTransport(t *testing.T) {
	res, err := ParseProxyURI("air", "trojan://secr3t@203.0.113.18:443?sni=t.example#tp")
	if err != nil {
		t.Fatal(err)
	}
	c := res.Source.Nodes[0].Config
	for _, k := range []string{"network", "ws-opts", "grpc-opts", "alpn", "client-fingerprint", "skip-cert-verify"} {
		if _, ok := c[k]; ok {
			t.Fatalf("unexpected %s in %v", k, c)
		}
	}
}

func TestParseProxyURIInsecureOnlyWhenTruthy(t *testing.T) {
	for _, q := range []string{"allowInsecure=0", "allowInsecure=false", "insecure=0", ""} {
		raw := "trojan://secr3t@203.0.113.19:443?sni=t.example&" + q + "#ti"
		res, err := ParseProxyURI("air", raw)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := res.Source.Nodes[0].Config["skip-cert-verify"]; ok {
			t.Fatalf("%q must not enable skip-cert-verify", q)
		}
	}
}
