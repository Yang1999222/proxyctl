//go:build windows

package api

import (
	"net"
	"testing"

	"github.com/Microsoft/go-winio"
)

func listenFakeController(t *testing.T, endpoint string) net.Listener {
	t.Helper()
	ln, err := winio.ListenPipe(endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return ln
}
