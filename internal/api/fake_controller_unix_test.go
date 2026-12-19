//go:build !windows

package api

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func listenFakeController(t *testing.T, endpoint string) net.Listener {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(endpoint), 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(endpoint)
	ln, err := net.Listen("unix", endpoint)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = ln.Close()
		_ = os.Remove(endpoint)
	})
	return ln
}
