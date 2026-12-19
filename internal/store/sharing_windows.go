//go:build windows

package store

import (
	"errors"

	"golang.org/x/sys/windows"
)

// isTransientSharingError reports Windows errors raised while another handle on the
// same file is briefly open: Go opens files without FILE_SHARE_DELETE, so a reader
// collides with a concurrent rename-over/remove (and vice versa).
func isTransientSharingError(err error) bool {
	var errno windows.Errno
	if !errors.As(err, &errno) {
		return false
	}
	switch errno {
	case windows.ERROR_SHARING_VIOLATION, windows.ERROR_ACCESS_DENIED, windows.ERROR_LOCK_VIOLATION:
		return true
	}
	return false
}
