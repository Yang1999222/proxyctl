//go:build windows

package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/fssec"
	"github.com/Yang1999222/proxyctl/internal/paths"
)

func TestAcquireLockCreatesVerifyPrivateACLCompliantFile(t *testing.T) {
	dir := t.TempDir()
	lockPath := filepath.Join(dir, "store.lock")
	lock, err := AcquireLock(lockPath)
	if err != nil {
		t.Fatalf("AcquireLock: %v", err)
	}
	_ = lock.Release()

	if err := fssec.VerifyPrivateACL(lockPath); err != nil {
		t.Fatalf("VerifyPrivateACL(new store.lock) = %v", err)
	}
}

func TestTightenAndVerifyCredentialFileRepairsLegacyInheritedLock(t *testing.T) {
	cfgRoot := filepath.Join(t.TempDir(), "cfg")
	if err := paths.EnsureDirs(cfgRoot, ""); err != nil {
		t.Fatal(err)
	}
	lockPath := paths.LockPath(cfgRoot)
	legacy, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	if err := fssec.VerifyPrivateACL(lockPath); err == nil {
		t.Fatal("expected legacy inherited store.lock to fail strict VerifyPrivateACL before migration")
	}
	if err := paths.MigratePrivateRoots(cfgRoot, ""); err != nil {
		t.Fatalf("MigratePrivateRoots: %v", err)
	}
	if err := fssec.VerifyPrivateACL(lockPath); err != nil {
		t.Fatalf("VerifyPrivateACL(store.lock after migration) = %v", err)
	}
}