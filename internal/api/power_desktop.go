package api

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/Yang1999222/proxyctl/internal/browserlaunch"
	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/exitgate"
	"github.com/Yang1999222/proxyctl/internal/store"
)

// activeDesktopServer is the Wails in-process API server (nil for CLI serve).
var activeDesktopServer atomic.Pointer[Server]

func registerDesktopServer(s *Server) {
	if s == nil || s.addr != InProcessListenAddr {
		return
	}
	activeDesktopServer.Store(s)
}

func clearDesktopServer(s *Server) {
	if s == nil {
		return
	}
	activeDesktopServer.CompareAndSwap(s, nil)
}

// DesktopPowerSuspend locks all isolated bridges on system suspend (tray hook).
func DesktopPowerSuspend() {
	if s := activeDesktopServer.Load(); s != nil {
		s.HandlePowerSuspend()
	}
}

// DesktopPowerWake schedules wake reverify for all profiles (tray hook).
func DesktopPowerWake() {
	if s := activeDesktopServer.Load(); s != nil {
		s.HandlePowerWake()
	}
}

// HandlePowerSuspend fail-closes bridges without writing CircuitBreak.
func (s *Server) HandlePowerSuspend() {
	if s == nil || s.profiles == nil {
		return
	}
	s.profiles.ensureSupervisor()
	s.profiles.mgr.LockAll(exitgate.ReasonSystemSuspend)
	if s.profiles.supervisor != nil {
		s.profiles.supervisor.OnSuspend()
	}
}

// HandlePowerWake debounces then reverifies the exit of every running isolated browser
// on the same Supervisor instance that runs periodic monitoring.
func (s *Server) HandlePowerWake() {
	if s == nil || s.profiles == nil {
		return
	}
	s.profiles.ensureSupervisor()
	sup := s.profiles.sup()
	e, err := openEnv()
	if err != nil {
		return
	}
	st, err := e.loadStore()
	if err != nil {
		return
	}
	reverify := wakeReverifyProfiles(s.profiles.mgr, st.Profiles)

	parent := context.Background()
	if runCtx, ok := s.profiles.runnerContext(); ok {
		parent = runCtx
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	go func() {
		// Keep ctx alive through debounce + probes; cancel when wake flush completes.
		defer cancel()
		sup.OnPowerWake(ctx, reverify)
		_ = sup.WaitWakeFlush(2 * time.Minute)
		s.profiles.supervisorChanged("")
	}()
}

// wakeReverifyProfiles selects running browsers for wake reverify. Profiles without an
// exit policy were locked only by suspend and are unlocked directly (an active break is
// never unlocked here); profiles without a running browser have no bridge to unlock and
// are not probed, so a stopped core cannot spuriously break idle profiles.
func wakeReverifyProfiles(mgr *browserlaunch.Manager, profiles []store.BrowserProfile) []store.BrowserProfile {
	out := make([]store.BrowserProfile, 0, len(profiles))
	for _, p := range profiles {
		if mgr == nil || !mgr.IsRunning(p.ID) {
			continue
		}
		if !p.ExitPolicy.Enabled {
			if !p.IsCircuitBroken() {
				mgr.Unlock(p.ID)
			}
			continue
		}
		out = append(out, p)
	}
	return out
}

func (ps *profileService) runnerContext() (context.Context, bool) {
	ps.mu.RLock()
	r := ps.runner
	ps.mu.RUnlock()
	return r.activeContext()
}

type managerBridgeControl struct {
	mgr *browserlaunch.Manager
}

func (m managerBridgeControl) OnCircuitBreak(profileID, reason string, closeBrowser bool) {
	if m.mgr == nil {
		return
	}
	m.mgr.OnCircuitBreak(profileID, reason, closeBrowser)
}

func (m managerBridgeControl) LockAll(reason string) {
	if m.mgr == nil {
		return
	}
	m.mgr.LockAll(reason)
}

func (m managerBridgeControl) Unlock(profileID string) bool {
	if m.mgr == nil {
		return false
	}
	return m.mgr.Unlock(profileID)
}

type profileProber struct {
	ps *profileService
}

func (p profileProber) Probe(ctx context.Context, profile store.BrowserProfile) exitgate.Observation {
	e, err := openEnv()
	if err != nil {
		return exitgate.Observation{OK: false, Unknown: true, Error: "chain_dropped: " + err.Error()}
	}
	if p.ps != nil && !p.ps.isCoreAlive(e) {
		return exitgate.Observation{OK: false, Unknown: true, Error: "chain_dropped: core not running"}
	}
	opts := exitgate.ProbeOptions{}
	if p.ps != nil {
		opts = p.ps.probeOpts
	}
	pr := exitgate.ProbeProfileExit(ctx, profile, opts)
	obs := exitgate.Observation{
		OK:           pr.OK,
		EgressIP:     pr.EgressIP,
		SecondaryIPs: pr.SecondaryIPs,
		Country:      pr.Country,
		Region:       pr.Region,
		City:         pr.City,
		LatencyMS:    pr.LatencyMS,
		Error:        pr.Error,
	}
	if !pr.OK {
		obs.Unknown = true
	}
	return obs
}

type powerEnforcer struct {
	ps *profileService
}

func (e powerEnforcer) TripCircuitBreak(ctx context.Context, profileID string, st store.CircuitBreakState) error {
	env, err := openEnv()
	if err != nil {
		return err
	}
	if err := store.SaveCircuitBreak(env.stateRoot, profileID, st); err != nil {
		return err
	}
	// Best-effort: reload so compile sees IsCircuitBroken → REJECT.
	loaded, loadErr := env.loadStore()
	if loadErr == nil {
		_, _ = env.applyStoreConfig(loaded)
		if e.ps != nil && e.ps.mgr != nil {
			prefix := store.ProfileGroupName(profileID)
			ctrl := core.NewController(env.sock)
			_, _ = core.CloseConnectionsByChainPrefix(ctx, ctrl, prefix)
		}
	}
	return nil
}

func (e powerEnforcer) SaveAnchor(_ context.Context, profileID string, anchor store.ExitAnchor) error {
	env, err := openEnv()
	if err != nil {
		return err
	}
	st, err := env.loadStore()
	if err != nil {
		return err
	}
	idx := -1
	for i := range st.Profiles {
		if st.Profiles[i].ID == profileID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	a := anchor
	st.Profiles[idx].ExitPolicy.Anchor = &a
	return st.Save(env.storePath, env.lockPath, st.Revision)
}

type powerTunnels struct{}

func (powerTunnels) CloseByChainPrefix(ctx context.Context, prefix string) (int, error) {
	env, err := openEnv()
	if err != nil {
		return 0, err
	}
	ctrl := core.NewController(env.sock)
	return core.CloseConnectionsByChainPrefix(ctx, ctrl, prefix)
}

func (ps *profileService) ensureSupervisor() {
	if ps == nil {
		return
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if ps.supervisor != nil {
		return
	}
	sup := exitgate.NewSupervisor(profileProber{ps: ps}, powerEnforcer{ps: ps})
	sup.Loader = powerProfileLoader{}
	sup.Bridges = managerBridgeControl{mgr: ps.mgr}
	sup.Tunnels = powerTunnels{}
	ps.supervisor = sup
}

type powerProfileLoader struct{}

func (powerProfileLoader) LoadProfile(_ context.Context, profileID string) (store.BrowserProfile, error) {
	env, err := openEnv()
	if err != nil {
		return store.BrowserProfile{}, err
	}
	st, err := env.loadStore()
	if err != nil {
		return store.BrowserProfile{}, err
	}
	p, _, ok := st.FindProfile(profileID)
	if !ok {
		return store.BrowserProfile{}, fmt.Errorf("隔离环境不存在：%s", profileID)
	}
	return p, nil
}
