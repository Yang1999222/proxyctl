package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStopRejectsMissingProcess(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "core.pid")
	home := filepath.Join(dir, "runtime")
	_ = os.MkdirAll(home, 0o700)
	if err := WritePID(pidFile, PidRecord{PID: 2_000_000_000, StartedAt: time.Now(), HomeDir: home}); err != nil {
		t.Fatal(err)
	}
	err := Stop(pidFile, filepath.Join(home, "mihomo.sock"), home, "/bin/false")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "拒绝 stop") {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestStopRejectsWrongHomeInPidfile(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "core.pid")
	home := filepath.Join(dir, "runtime")
	_ = os.MkdirAll(home, 0o700)
	if err := WritePID(pidFile, PidRecord{
		PID: os.Getpid(), StartedAt: time.Now(), HomeDir: "/wrong/home", Exe: "/bin/false",
	}); err != nil {
		t.Fatal(err)
	}
	err := Stop(pidFile, filepath.Join(home, "mihomo.sock"), home, "/bin/false")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "拒绝 stop") {
		t.Fatalf("unexpected: %v", err)
	}
}