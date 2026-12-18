//go:build !windows

package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPermissionsUnixFileMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sources.json")
	lock := filepath.Join(dir, "store.lock")
	s := NewEmpty()
	if err := s.Save(path, lock, 0); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("mode=%o", st.Mode().Perm())
	}
}