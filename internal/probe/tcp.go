package probe

import (
	"context"
	"fmt"
	"net"
	"time"
)

// TCP measures round-trip time to establish a TCP connection to host:port.
func TCP(ctx context.Context, host string, port int) (time.Duration, error) {
	if port <= 0 || port > 65535 {
		return 0, fmt.Errorf("无效端口 %d", port)
	}
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	d := net.Dialer{Timeout: 5 * time.Second}
	start := time.Now()
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return 0, err
	}
	_ = conn.Close()
	return time.Since(start), nil
}