package store

import "testing"

func TestPickLoopbackPort(t *testing.T) {
	p, err := PickLoopbackPort()
	if err != nil || p <= 0 || p > 65535 {
		t.Fatalf("port=%d err=%v", p, err)
	}
}

func TestAssignPortIfNeeded(t *testing.T) {
	s := NewEmpty()
	s.AutoPort = true
	if err := s.AssignPortIfNeeded(); err != nil {
		t.Fatal(err)
	}
	if s.Port == DefaultPort {
		t.Fatalf("expected dynamic port, got default %d", DefaultPort)
	}
	s2 := NewEmpty()
	if err := s2.AssignPortIfNeeded(); err != nil {
		t.Fatal(err)
	}
	if s2.Port != DefaultPort {
		t.Fatalf("expected default port %d got %d", DefaultPort, s2.Port)
	}
}