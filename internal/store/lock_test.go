package store

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestStoreLockAcrossProcesses(t *testing.T) {
	if path := os.Getenv("PROXYCTL_TEST_CHILD_LOCK"); path != "" {
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := tryStoreLock(f); err == nil {
			t.Fatal("second writer acquired a held lock")
		}
		return
	}
	path := filepath.Join(t.TempDir(), "store.lock")
	lock, err := AcquireLock(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	cmd := exec.Command(os.Args[0], "-test.run=^TestStoreLockAcrossProcesses$")
	cmd.Env = append(os.Environ(), "PROXYCTL_TEST_CHILD_LOCK="+path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}
	next, err := AcquireLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := next.Release(); err != nil {
		t.Fatal(err)
	}
}
