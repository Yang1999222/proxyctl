//go:build !windows

package fssec

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// RejectReparsePoint returns ErrReparsePoint if path exists and is a symlink.
func RejectReparsePoint(path string) error {
	clean := filepath.Clean(strings.TrimSpace(path))
	if clean == "" || clean == "." {
		return nil
	}
	info, err := os.Lstat(clean)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", ErrReparsePoint, clean)
	}
	return nil
}

// EnsurePrivateDir creates dir (if missing) and sets mode 0700.
func EnsurePrivateDir(dir string) error {
	clean := filepath.Clean(strings.TrimSpace(dir))
	if clean == "" || clean == "." {
		return errors.New("dir cannot be empty")
	}
	if err := RejectReparsePoint(clean); err != nil {
		return err
	}
	if err := os.MkdirAll(clean, 0o700); err != nil {
		return err
	}
	if err := RejectReparsePoint(clean); err != nil {
		return err
	}
	return os.Chmod(clean, 0o700)
}

// EnsurePrivateFile sets mode 0600 on an existing file.
func EnsurePrivateFile(path string) error {
	clean := filepath.Clean(strings.TrimSpace(path))
	if clean == "" || clean == "." {
		return errors.New("path cannot be empty")
	}
	if err := RejectReparsePoint(clean); err != nil {
		return err
	}
	return os.Chmod(clean, 0o600)
}

// OpenPrivateFile opens or creates path with mode 0600.
func OpenPrivateFile(path string, flag int) (*os.File, error) {
	clean := filepath.Clean(strings.TrimSpace(path))
	if clean == "" || clean == "." {
		return nil, errors.New("path cannot be empty")
	}
	if err := EnsurePrivateDir(filepath.Dir(clean)); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(clean, flag, 0o600)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(clean, 0o600); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// CreatePrivateTemp ensures dir has mode 0700 and creates a temp file with mode 0600.
func CreatePrivateTemp(dir, pattern string) (*os.File, error) {
	if err := EnsurePrivateDir(dir); err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(filepath.Clean(dir), pattern)
	if err != nil {
		return nil, err
	}
	if err := f.Chmod(0o600); err != nil {
		name := f.Name()
		_ = f.Close()
		_ = os.Remove(name)
		return nil, err
	}
	return f, nil
}

// InspectPrivateACL inspects POSIX permissions on non-Windows platforms.
func InspectPrivateACL(path string) (ACLReport, error) {
	clean := filepath.Clean(path)
	report := ACLReport{Path: clean}
	info, err := os.Lstat(clean)
	if err != nil {
		return report, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return report, nil
	}
	perm := info.Mode().Perm()
	if info.IsDir() {
		report.Protected = perm == 0o700
	} else {
		report.Protected = perm == 0o600
	}
	return report, nil
}

// VerifyPrivateACL verifies 0700 on directories and 0600 on files on non-Windows platforms.
func VerifyPrivateACL(path string) error {
	clean := filepath.Clean(path)
	info, err := os.Lstat(clean)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", ErrReparsePoint, clean)
	}
	perm := info.Mode().Perm()
	if info.IsDir() {
		if perm != 0o700 {
			return fmt.Errorf("%w: %s dir mode=%o want 0700", ErrUnprotectedACL, clean, perm)
		}
		return nil
	}
	if perm != 0o600 {
		return fmt.Errorf("%w: %s file mode=%o want 0600", ErrUnprotectedACL, clean, perm)
	}
	return nil
}

// VerifyBrowserChildACL ensures a path inside a browser profile dir is not a symlink
// and has no group/other permissions on Unix.
func VerifyBrowserChildACL(path string) error {
	if err := RejectReparsePoint(path); err != nil {
		return err
	}
	clean := filepath.Clean(path)
	info, err := os.Lstat(clean)
	if err != nil {
		return err
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		return fmt.Errorf("%w: %s mode=%o exposes group/other bits", ErrUnprotectedACL, clean, perm)
	}
	return nil
}

// MigrateDirIfNeeded inspects root first; if root already passes VerifyPrivateACL,
// it avoids walking the subtree.
func MigrateDirIfNeeded(root string) (bool, error) {
	if strings.TrimSpace(root) == "" {
		return false, nil
	}
	clean := filepath.Clean(root)
	if _, err := os.Lstat(clean); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if err := RejectReparsePoint(clean); err != nil {
		return false, err
	}
	if err := VerifyPrivateACL(clean); err == nil {
		return false, nil
	}
	if err := MigrateTree(clean); err != nil {
		return false, err
	}
	if err := VerifyPrivateACL(clean); err != nil {
		return false, err
	}
	return true, nil
}

// MigrateTree walks root (if it exists), refusing if root itself is a symlink
// while skipping interior symlinks, and enforces 0700/0600.
func MigrateTree(root string) error {
	if strings.TrimSpace(root) == "" {
		return nil
	}
	clean := filepath.Clean(root)
	info, err := os.Lstat(clean)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", ErrReparsePoint, clean)
	}
	return filepath.WalkDir(clean, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if p != clean && d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if err := VerifyPrivateACL(p); err != nil {
				return os.Chmod(p, 0o700)
			}
			return nil
		}
		entryInfo, infoErr := d.Info()
		if infoErr != nil {
			if os.IsNotExist(infoErr) {
				return nil
			}
			return infoErr
		}
		if entryInfo.Mode().IsRegular() {
			if err := VerifyPrivateACL(p); err != nil {
				return os.Chmod(p, 0o600)
			}
		}
		return nil
	})
}
