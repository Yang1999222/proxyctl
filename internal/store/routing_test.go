package store

import "testing"

func TestNormalizeDirectDomains(t *testing.T) {
	out, err := NormalizeDirectDomains([]string{" Example.COM ", "example.com", "*.cn.example"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("out=%v", out)
	}
}

func TestNormalizeDirectDomainsRejectsCatchAll(t *testing.T) {
	_, err := NormalizeDirectDomains([]string{"*"})
	if err == nil {
		t.Fatal("expected error")
	}
}