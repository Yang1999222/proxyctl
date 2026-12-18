package api

// InProcessListenAddr is a sentinel listen address for Wails desktop (no TCP bind).
const InProcessListenAddr = "wails.inprocess"

// NewInProcessServer returns an API server for Wails AssetServer (no loopback HTTP, no serve token).
func NewInProcessServer() *Server {
	return NewServer(InProcessListenAddr)
}