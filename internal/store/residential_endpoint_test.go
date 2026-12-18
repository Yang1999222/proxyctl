package store

import "testing"

func TestResidentialSlotHostPort(t *testing.T) {
	h, p, err := ResidentialSlotHostPort(ResidentialSlot{
		Index: 1,
		URI:   "socks5h://user:pass@203.0.113.9:1080",
	})
	if err != nil || h != "203.0.113.9" || p != 1080 {
		t.Fatalf("got %q:%d err=%v", h, p, err)
	}
	_, _, err = ResidentialSlotHostPort(ResidentialSlot{Index: 1, URI: ""})
	if err == nil {
		t.Fatal("empty uri")
	}
}