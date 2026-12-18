//go:build !windows

package fssec_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/fssec"
)

func TestPrivatePermissionsUnix(t *testing.T) {
	base := t.TempDir()
	privDir := filepath.Join(base, "priv")
	if err := fssec.EnsurePrivateDir(privDir); err != nil {
		t.Fatalf("EnsurePrivateDir: %v", err)
	}
	if err := fssec.VerifyPrivateACL(privDir); err != nil {
		t.Fatalf("VerifyPrivateACL(dir): %v", err)
	}

	f, err := fssec.CreatePrivateTemp(privDir, ".tmp-*")
	if err != nil {
		t.Fatalf("CreatePrivateTemp: %v", err)
	}
	tmpPath := f.Name()
	_ = f.Close()
	if err := fssec.VerifyPrivateACL(tmpPath); err != nil {
		t.Fatalf("VerifyPrivateACL(file): %v", err)
	}

	looseDir := filepath.Join(base, "loose")
	if err := os.MkdirAll(looseDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(looseDir, 0o755)
	looseFile := filepath.Join(looseDir, "secret.json")
	if err := os.WriteFile(looseFile, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(looseFile, 0o644)

	if err := fssec.VerifyPrivateACL(looseDir); err == nil {
		t.Fatal("expected VerifyPrivateACL to fail for 0755 dir")
	}
	if err := fssec.VerifyPrivateACL(looseFile); err == nil {
		t.Fatal("expected VerifyPrivateACL to fail for 0644 file")
	}

	if err := fssec.MigrateTree(looseDir); err != nil {
		t.Fatalf("MigrateTree: %v", err)
	}
	if err := fssec.VerifyPrivateACL(looseDir); err != nil {
		t.Fatalf("VerifyPrivateACL(looseDir) post-migrate: %v", err)
	}
	if err := fssec.VerifyPrivateACL(looseFile); err != nil {
		t.Fatalf("VerifyPrivateACL(looseFile) post-migrate: %v", err)
	}
}
