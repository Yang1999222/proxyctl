package tun

import "testing"

func TestProbeLinux(t *testing.T) {
	c := Probe()
	if c.OS == "" {
		t.Fatal("empty os")
	}
}