//go:build windows

package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// lockExclusive opens path with no sharing, like a concurrent rename/remove holds it.
func lockExclusive(t *testing.T, path string) windows.Handle {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func releaseAfter(h windows.Handle, d time.Duration) {
	go func() {
		time.Sleep(d)
		_ = windows.CloseHandle(h)
	}()
}

func TestAtomicWriteRetriesRenameOverBusyTarget(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	releaseAfter(lockExclusive(t, path), 100*time.Millisecond)
	if err := atomicWrite(path, []byte("new"), 0o600); err != nil {
		t.Fatalf("rename over a briefly-open target must retry: %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Fatalf("content=%q", b)
	}
}

func TestAtomicWriteFailsWhenTargetStaysBusy(t *testing.T) {
	old := sharingRetryBudget
	sharingRetryBudget = 50 * time.Millisecond
	t.Cleanup(func() { sharingRetryBudget = old })

	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := lockExclusive(t, path)
	err := atomicWrite(path, []byte("new"), 0o600)
	_ = windows.CloseHandle(h)
	if err == nil {
		t.Fatal("rename over a permanently busy target must fail, not silently succeed")
	}
	if b, _ := os.ReadFile(path); string(b) != "old" {
		t.Fatalf("failed write must leave old content, got %q", b)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("failed write must not leave temp files: %d entries", len(entries))
	}
}

func TestLoadCircuitBreakRetriesBusyFile(t *testing.T) {
	root := t.TempDir()
	id := "prof_0123456789ab"
	if err := SaveCircuitBreak(root, id, CircuitBreakState{Active: true, Violation: "country_drift"}); err != nil {
		t.Fatal(err)
	}
	releaseAfter(lockExclusive(t, circuitBreakPath(root, id)), 100*time.Millisecond)
	cb, err := LoadCircuitBreak(root, id)
	if err != nil {
		t.Fatalf("read of a briefly-busy sidecar must retry: %v", err)
	}
	if cb == nil || cb.Violation != "country_drift" {
		t.Fatalf("got %+v", cb)
	}
}

func TestLoadCircuitBreakFailsClosedWhenFileStaysBusy(t *testing.T) {
	old := sharingRetryBudget
	sharingRetryBudget = 50 * time.Millisecond
	t.Cleanup(func() { sharingRetryBudget = old })

	root := t.TempDir()
	id := "prof_0123456789ab"
	if err := SaveCircuitBreak(root, id, CircuitBreakState{Active: true, Violation: "country_drift"}); err != nil {
		t.Fatal(err)
	}
	h := lockExclusive(t, circuitBreakPath(root, id))
	defer windows.CloseHandle(h)
	if cb, err := LoadCircuitBreak(root, id); err == nil {
		t.Fatalf("unreadable sidecar must surface an error (never read as unbroken), got %+v", cb)
	}
}

func TestClearCircuitBreakRetriesBusyFile(t *testing.T) {
	root := t.TempDir()
	id := "prof_0123456789ab"
	if err := SaveCircuitBreak(root, id, CircuitBreakState{Active: true, Violation: "country_drift"}); err != nil {
		t.Fatal(err)
	}
	releaseAfter(lockExclusive(t, circuitBreakPath(root, id)), 100*time.Millisecond)
	if err := ClearCircuitBreak(root, id); err != nil {
		t.Fatalf("clear of a briefly-busy sidecar must retry: %v", err)
	}
	if CircuitBreakFileExists(root, id) {
		t.Fatal("sidecar still present")
	}
}
