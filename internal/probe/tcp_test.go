package probe

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"
)

func TestTCP_localRefused(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, portStr, _ := net.SplitHostPort(ln.Addr().String())
	var port int
	_, _ = fmt.Sscanf(portStr, "%d", &port)
	ln.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err = TCP(ctx, "127.0.0.1", port)
	if err == nil {
		t.Fatal("expected error for closed port")
	}
}

func TestTCP_listenOK(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, portStr, _ := net.SplitHostPort(ln.Addr().String())
	var port int
	_, _ = fmt.Sscanf(portStr, "%d", &port)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	d, err := TCP(ctx, "127.0.0.1", port)
	if err != nil {
		t.Fatal(err)
	}
	if d < 0 || d > 2*time.Second {
		t.Fatalf("unexpected delay %v", d)
	}
}