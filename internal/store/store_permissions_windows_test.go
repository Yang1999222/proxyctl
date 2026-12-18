//go:build windows

package store

import (
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/fssec"
)

func TestPermissionsWindowsProtectedDACL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sources.json")
	lock := filepath.Join(dir, "store.lock")
	s := NewEmpty()
	if err := s.Save(path, lock, 0); err != nil {
		t.Fatal(err)
	}
	if err := fssec.VerifyPrivateACL(path); err != nil {
		t.Fatalf("VerifyPrivateACL(sources.json): %v", err)
	}
	lockPath := filepath.Join(dir, "store.lock")
	if lock, err := AcquireLock(lockPath); err != nil {
		t.Fatalf("AcquireLock: %v", err)
	} else {
		_ = lock.Release()
	}
	if err := fssec.VerifyPrivateACL(lockPath); err != nil {
		t.Fatalf("VerifyPrivateACL(store.lock): %v", err)
	}
	for _, p := range []string{path, lockPath} {
		rep, err := fssec.InspectPrivateACL(p)
		if err != nil {
			t.Fatalf("InspectPrivateACL(%s): %v", p, err)
		}
		if !rep.Protected {
			t.Fatalf("%s: Protected=false, want true", p)
		}
		if rep.InheritedACEs != 0 {
			t.Fatalf("%s: InheritedACEs=%d, want 0", p, rep.InheritedACEs)
		}
		if len(rep.Principals) != 3 {
			t.Fatalf("%s: principals=%v, want exactly 3", p, rep.Principals)
		}
		got := append([]string(nil), rep.Principals...)
		sort.Strings(got)
		want, err := expectedWindowsPrincipalStrings()
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s: principals=%v, want %v", p, got, want)
		}
	}
}

func expectedWindowsPrincipalStrings() ([]string, error) {
	sids, err := fssec.AllowedPrincipals()
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(sids))
	for _, s := range sids {
		out = append(out, s.String())
	}
	sort.Strings(out)
	return out, nil
}