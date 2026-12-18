//go:build !windows

package store

import (
	"os"

	"golang.org/x/sys/unix"
)

func tryStoreLock(f *os.File) error {
	return unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
}

func unlockStore(f *os.File) error {
	return unix.Flock(int(f.Fd()), unix.LOCK_UN)
}
