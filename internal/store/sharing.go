package store

import (
	"os"
	"time"
)

// sharingRetryBudget bounds how long a file operation retries transient Windows
// sharing conflicts before the error is returned.
var sharingRetryBudget = time.Second

func retrySharing(op func() error) error {
	deadline := time.Now().Add(sharingRetryBudget)
	delay := 2 * time.Millisecond
	for {
		err := op()
		if err == nil || !isTransientSharingError(err) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(delay)
		if delay < 50*time.Millisecond {
			delay *= 2
		}
	}
}

func openRetry(path string) (*os.File, error) {
	var f *os.File
	err := retrySharing(func() error {
		var err error
		f, err = os.Open(path)
		return err
	})
	return f, err
}

func readFileRetry(path string) ([]byte, error) {
	var b []byte
	err := retrySharing(func() error {
		var err error
		b, err = os.ReadFile(path)
		return err
	})
	return b, err
}

func renameRetry(oldpath, newpath string) error {
	return retrySharing(func() error { return os.Rename(oldpath, newpath) })
}

func removeRetry(path string) error {
	return retrySharing(func() error { return os.Remove(path) })
}
