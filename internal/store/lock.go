package store

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Yang1999222/proxyctl/internal/fssec"
)

// Lock serializes writers of sources.json across CLI processes.
type Lock struct {
	file *os.File
}

// AcquireLock opens store.lock and takes an exclusive file lock.
func AcquireLock(lockPath string) (*Lock, error) {
	if err := fssec.EnsurePrivateDir(filepath.Dir(lockPath)); err != nil {
		return nil, err
	}
	f, err := fssec.OpenPrivateFile(lockPath, os.O_CREATE|os.O_RDWR)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		err = tryStoreLock(f)
		if err == nil {
			return &Lock{file: f}, nil
		}
		if time.Now().After(deadline) {
			_ = f.Close()
			return nil, fmt.Errorf("无法获取配置锁（%s 正被其他进程占用）", lockPath)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Release unlocks and closes the lock file.
func (l *Lock) Release() error {
	if l == nil || l.file == nil {
		return nil
	}
	_ = unlockStore(l.file)
	err := l.file.Close()
	l.file = nil
	return err
}
