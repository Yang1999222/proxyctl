//go:build !windows

package browserlaunch

import (
	"fmt"
	"net"
	"sync"
)

type processGuard struct {
	mu      sync.Mutex
	rootPID int
	closed  bool
}

func newProcessGuard() (*processGuard, error) {
	return &processGuard{}, nil
}

func (g *processGuard) Attach(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("无效的浏览器 PID：%d", pid)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return fmt.Errorf("process guard 已关闭")
	}
	g.rootPID = pid
	return nil
}

func (g *processGuard) VerifyConn(conn net.Conn) bool {
	g.mu.Lock()
	active := !g.closed && g.rootPID > 0
	g.mu.Unlock()
	if !active {
		return false
	}
	_, _, ok := isIPv4LoopbackConn(conn)
	return ok
}

func (g *processGuard) Close() error {
	g.mu.Lock()
	g.closed = true
	g.mu.Unlock()
	return nil
}
