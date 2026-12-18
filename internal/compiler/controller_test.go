package compiler

import "testing"

func TestApplyExternalControllerUnix(t *testing.T) {
	doc := map[string]any{}
	ApplyExternalController(doc, "/tmp/runtime/mihomo.sock")
	if doc["external-controller-unix"] != "mihomo.sock" {
		t.Fatalf("unix=%v", doc["external-controller-unix"])
	}
}

func TestIsPipeController(t *testing.T) {
	if !IsPipeController(`\\.\pipe\proxyctl-mihomo`) {
		t.Fatal("expected pipe path")
	}
	if IsPipeController("/tmp/mihomo.sock") {
		t.Fatal("unix path should not be pipe")
	}
}

func TestApplyExternalControllerPipe(t *testing.T) {
	doc := map[string]any{}
	ApplyExternalController(doc, `\\.\pipe\proxyctl-mihomo`)
	if doc["external-controller-pipe"] != `\\.\pipe\proxyctl-mihomo` {
		t.Fatalf("pipe=%v", doc["external-controller-pipe"])
	}
	if doc["external-controller-unix"] != "" {
		t.Fatalf("unix should be empty")
	}
}