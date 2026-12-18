package store

import "testing"

func TestNormalizeResidentialDefaults(t *testing.T) {
	r := ResidentialSlots{ActiveSlot: 2, Slots: []ResidentialSlot{{Index: 2, Label: "自定义"}}}
	if err := NormalizeResidential(&r); err != nil {
		t.Fatal(err)
	}
	if len(r.Slots) != 3 || r.ActiveSlot != 2 {
		t.Fatalf("got %+v", r)
	}
	if !r.Slots[2].IsDynamic || r.Slots[2].SessionID == "" {
		t.Fatalf("dynamic slot: %+v", r.Slots[2])
	}
}

func TestMaskResidentialURI(t *testing.T) {
	got := MaskResidentialURI("socks5h://user:pass@203.0.113.1:1080")
	want := "socks5h://***@203.0.113.1:1080"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMergeResidentialURIs(t *testing.T) {
	prev := ResidentialSlots{
		Slots: []ResidentialSlot{{Index: 1, URI: "socks5h://a:b@1.2.3.4:1080"}},
	}
	in := ResidentialSlots{
		Slots: []ResidentialSlot{{Index: 1, URI: ""}},
	}
	MergeResidentialURIs(&in, prev)
	if in.Slots[0].URI != prev.Slots[0].URI {
		t.Fatalf("merge failed")
	}
}

func TestRotateResidentialSession(t *testing.T) {
	r := DefaultResidentialSlots()
	before := r.Slots[2].SessionID
	if err := r.RotateResidentialSession(3); err != nil {
		t.Fatal(err)
	}
	if r.Slots[2].SessionID == before {
		t.Fatal("expected new session id")
	}
	if err := r.RotateResidentialSession(1); err == nil {
		t.Fatal("expected error on static slot")
	}
}