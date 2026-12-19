package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppliedSnapshotOmitsCredentials(t *testing.T) {
	st := Store{
		Selected: "n2",
		Auth:     Auth{Username: "local-user-must-not-store", Password: "local-pass-must-not-store"},
		RouteHops: []RouteHop{
			{NodeID: "n1"},
			{NodeID: "n2"},
		},
		Sources: []Source{{
			ID: "s1", Name: "airport1", Kind: SourceKindFile,
			Nodes: []Node{
				{ID: "n1", Name: "香港-auto", Type: "ss", Config: map[string]any{"password": "node-pass-must-not-store"}},
				{ID: "n2", Name: "新加坡 01", Type: "vless", Config: map[string]any{"uuid": "node-uuid-must-not-store"}},
			},
		}},
	}
	path := filepath.Join(t.TempDir(), "applied-route.json")
	if err := SaveAppliedRuntime(path, st); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, leak := range []string{"local-user-must-not-store", "local-pass-must-not-store", "node-pass-must-not-store", "node-uuid-must-not-store"} {
		if strings.Contains(body, leak) {
			t.Fatalf("applied snapshot leaked %q: %s", leak, body)
		}
	}
	snap, err := LoadAppliedRuntime(path)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Selected != "n2" || len(snap.Hops) != 2 {
		t.Fatalf("snap=%+v", snap)
	}
	if snap.Hops[0].Name != "香港-auto" || snap.Hops[0].Role != "transit" {
		t.Fatalf("transit hop=%+v", snap.Hops[0])
	}
	if snap.Hops[1].Name != "新加坡 01" || snap.Hops[1].Role != "exit" {
		t.Fatalf("exit hop=%+v", snap.Hops[1])
	}
}

func TestMaskedProxyURLsHideCredentials(t *testing.T) {
	socks := MaskedSOCKSURL(17890)
	httpURL := MaskedHTTPURL(17890)
	if socks != "socks5h://***@127.0.0.1:17890" {
		t.Fatalf("socks=%q", socks)
	}
	if httpURL != "http://***@127.0.0.1:17890" {
		t.Fatalf("http=%q", httpURL)
	}
	if strings.Contains(socks, "pc_") || strings.Contains(httpURL, ":p") {
		t.Fatal("masked URLs must not include credentials")
	}
}
