package api

import (
	"errors"
	"os"
	"strings"
)

// AcceptanceBrowserCDPEnv, when "1", lets the dev-only `serve` command launch isolated
// browsers with a loopback CDP port for scripts/p8-real-node-acceptance.ps1.
const AcceptanceBrowserCDPEnv = "PROXYCTL_ACCEPTANCE_BROWSER_CDP"

// AcceptanceBrowserCDPRequested reports whether the acceptance env switch is set.
func AcceptanceBrowserCDPRequested() bool {
	return strings.TrimSpace(os.Getenv(AcceptanceBrowserCDPEnv)) == "1"
}

// EnableAcceptanceBrowserCDP turns on remote debugging for later isolated-browser launches.
// The in-process desktop server refuses it: the desktop build must never expose CDP.
func (s *Server) EnableAcceptanceBrowserCDP() error {
	if s == nil || s.profiles == nil || s.profiles.mgr == nil {
		return errors.New("server not initialised")
	}
	if s.addr == InProcessListenAddr {
		return errors.New("browser remote debugging is not available in the desktop build")
	}
	s.profiles.mgr.EnableAcceptanceRemoteDebugging()
	return nil
}
