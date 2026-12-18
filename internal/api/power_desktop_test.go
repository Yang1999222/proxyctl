package api

import (
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/browserlaunch"
	"github.com/Yang1999222/proxyctl/internal/exitgate"
)

func TestDesktopPowerHooksNilSafe(t *testing.T) {
	activeDesktopServer.Store(nil)
	DesktopPowerSuspend()
	DesktopPowerWake()
}

func TestRegisterDesktopServerOnlyInProcess(t *testing.T) {
	activeDesktopServer.Store(nil)
	cli := NewServer(":0")
	defer cli.Shutdown()
	if activeDesktopServer.Load() != nil {
		t.Fatal("CLI serve must not register desktop power server")
	}

	desk := NewInProcessServer()
	defer desk.Shutdown()
	if activeDesktopServer.Load() != desk {
		t.Fatal("in-process server should register for desktop power hooks")
	}
	desk.Shutdown()
	if activeDesktopServer.Load() != nil {
		t.Fatal("Shutdown should clear desktop server pointer")
	}
}

func TestHandlePowerSuspendIdempotent(t *testing.T) {
	srv := NewInProcessServer()
	defer srv.Shutdown()
	srv.HandlePowerSuspend()
	srv.HandlePowerSuspend()
	if srv.profiles.supervisor == nil {
		t.Fatal("expected supervisor after suspend")
	}
}

func TestDesktopPowerSuspendUsesActiveServer(t *testing.T) {
	srv := NewInProcessServer()
	defer srv.Shutdown()
	DesktopPowerSuspend()
	if srv.profiles.supervisor == nil {
		t.Fatal("DesktopPowerSuspend should reach in-process server")
	}
}

func TestManagerBridgeControlBasics(t *testing.T) {
	mgr := browserlaunch.NewManager()
	bc := managerBridgeControl{mgr: mgr}
	bc.LockAll(exitgate.ReasonSystemSuspend)
	if bc.Unlock("missing") {
		t.Fatal("unlock missing should be false")
	}
	bc.OnCircuitBreak("missing", "x", false)
	_ = browserlaunch.NewManager()
}

func TestHandlePowerWakeNilSafe(t *testing.T) {
	srv := NewInProcessServer()
	defer srv.Shutdown()
	srv.HandlePowerWake()
	time.Sleep(30 * time.Millisecond)
}
