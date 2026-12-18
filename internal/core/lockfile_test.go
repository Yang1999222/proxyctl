package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyBinaryRejectsBadSHA(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "mihomo")
	if err := os.WriteFile(bin, []byte("not-a-real-core"), 0o755); err != nil {
		t.Fatal(err)
	}
	lock := Lock{
		Name: "mihomo", Version: "v9.9.9", Platform: "linux-amd64",
		SHA256: "0000000000000000000000000000000000000000000000000000000000000001",
	}
	if err := VerifyBinary(bin, lock); err == nil {
		t.Fatal("expected sha mismatch error")
	}
}

func TestFindLockPathEnvOverride(t *testing.T) {
	dir := t.TempDir()
	lockFile := filepath.Join(dir, "core.lock")
	if err := os.WriteFile(lockFile, []byte(`{"version":"v0.0.1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROXYCTL_CORE_LOCK", lockFile)
	got, err := FindLockPath()
	if err != nil {
		t.Fatal(err)
	}
	if got != lockFile {
		t.Fatalf("got %q want %q", got, lockFile)
	}
}

func TestVerifyBinaryRejectsUnsetLock(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "mihomo")
	if err := os.WriteFile(bin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := VerifyBinary(bin, Lock{Version: "UNSET", SHA256: "UNSET"}); err == nil {
		t.Fatal("expected unset lock error")
	}
}