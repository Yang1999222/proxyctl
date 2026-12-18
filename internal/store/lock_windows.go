package store

import (
	"os"

	"golang.org/x/sys/windows"
)

// All writers reserve the same byte, even when store.lock is empty.
// Fail immediately so AcquireLock controls the retry deadline.
func tryStoreLock(f *os.File) error {
	const flags = windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY
	return windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &windows.Overlapped{})
}

func unlockStore(f *os.File) error {
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, &windows.Overlapped{})
}
