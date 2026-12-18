package store

import (
	"fmt"
	"net"
	"strconv"
)

// PickLoopbackPort binds 127.0.0.1:0 briefly and returns the assigned port.
func PickLoopbackPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	_, portStr, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		_ = ln.Close()
		return 0, err
	}
	port, err := strconv.Atoi(portStr)
	_ = ln.Close()
	if err != nil || port <= 0 {
		return 0, fmt.Errorf("无法分配端口")
	}
	return port, nil
}

// AssignPortIfNeeded picks a mixed-port when AutoPort is true.
func (s *Store) AssignPortIfNeeded() error {
	if !s.AutoPort {
		if s.Port <= 0 {
			s.Port = DefaultPort
		}
		return nil
	}
	p, err := PickLoopbackPort()
	if err != nil {
		return err
	}
	s.Port = p
	return nil
}