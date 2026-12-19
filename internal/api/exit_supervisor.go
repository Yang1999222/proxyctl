package api

import (
	"context"
	"sync"
	"time"

	"github.com/Yang1999222/proxyctl/internal/exitgate"
	"github.com/Yang1999222/proxyctl/internal/store"
)

var (
	// supervisorReconcileEvery bounds how long a browser that exited on its own keeps being probed.
	supervisorReconcileEvery = 10 * time.Second
	// supervisorStopTimeout bounds Server.Shutdown waiting for monitoring loops.
	supervisorStopTimeout = 5 * time.Second
)

// exitSupervisorRunner keeps the shared exitgate.Supervisor watching exactly the
// profiles that need periodic exit monitoring (see supervisedProfile).
type exitSupervisorRunner struct {
	ps *profileService

	mu      sync.Mutex
	ctx     context.Context
	cancel  context.CancelFunc
	done    chan struct{}
	kick    chan struct{}
	watched map[string]time.Duration
}

// supervisedProfile reports whether the periodic Supervisor should watch p: exit policy
// enabled, monitor_interval_sec != -1, isolated browser running, and no active break
// (a broken profile is REJECT-compiled and bridge-locked until confirm-anchor).
func supervisedProfile(p store.BrowserProfile, running bool) bool {
	return running &&
		p.ExitPolicy.Enabled &&
		exitgate.MonitorInterval(p.ExitPolicy) > 0 &&
		!p.IsCircuitBroken()
}

// StartExitSupervisor runs the P8 periodic exit Supervisor until ctx is cancelled or
// Shutdown is called. Idempotent; both `serve` and the Wails desktop call it.
func (s *Server) StartExitSupervisor(ctx context.Context) {
	if s == nil || s.profiles == nil {
		return
	}
	s.profiles.ensureSupervisor()
	s.profiles.mu.Lock()
	if s.profiles.runner == nil {
		s.profiles.runner = &exitSupervisorRunner{ps: s.profiles}
	}
	r := s.profiles.runner
	s.profiles.mu.Unlock()
	r.start(ctx)
}

// ExitSupervisorRunning reports whether StartExitSupervisor is active (not yet shut down).
func (s *Server) ExitSupervisorRunning() bool {
	if s == nil || s.profiles == nil {
		return false
	}
	_, ok := s.profiles.runnerContext()
	return ok
}

func (r *exitSupervisorRunner) start(parent context.Context) {
	if parent == nil {
		parent = context.Background()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done != nil {
		return
	}
	r.ctx, r.cancel = context.WithCancel(parent)
	r.done = make(chan struct{})
	r.kick = make(chan struct{}, 1)
	r.watched = make(map[string]time.Duration)
	go r.run(r.ctx, r.done, r.kick)
}

func (r *exitSupervisorRunner) run(ctx context.Context, done chan struct{}, kick chan struct{}) {
	defer close(done)
	t := time.NewTicker(supervisorReconcileEvery)
	defer t.Stop()
	for {
		r.reconcile(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-kick:
		}
	}
}

// activeContext returns the runner context while it is running.
func (r *exitSupervisorRunner) activeContext() (context.Context, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ctx == nil || r.ctx.Err() != nil {
		return nil, false
	}
	return r.ctx, true
}

func (r *exitSupervisorRunner) reconcile(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	sup := r.ps.sup()
	if sup == nil {
		return
	}
	e, err := openEnv()
	if err != nil {
		return
	}
	st, err := e.loadStore()
	if err != nil {
		// Keep existing loops: they fail closed on their own if the store stays unreadable.
		return
	}
	desired := make(map[string]store.BrowserProfile, len(st.Profiles))
	for _, p := range st.Profiles {
		if supervisedProfile(p, r.ps.mgr.IsRunning(p.ID)) {
			desired[p.ID] = p
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ctx == nil || r.ctx.Err() != nil {
		return
	}
	for id := range r.watched {
		if _, ok := desired[id]; !ok {
			sup.Stop(id)
			delete(r.watched, id)
		}
	}
	for id, p := range desired {
		interval := exitgate.MonitorInterval(p.ExitPolicy)
		if cur, ok := r.watched[id]; ok && cur == interval && sup.Watching(id) {
			continue
		}
		sup.Start(r.ctx, p)
		r.watched[id] = interval
	}
}

// poke schedules a reconcile without blocking.
func (r *exitSupervisorRunner) poke() {
	if r == nil {
		return
	}
	r.mu.Lock()
	kick := r.kick
	r.mu.Unlock()
	if kick == nil {
		return
	}
	select {
	case kick <- struct{}{}:
	default:
	}
}

// restart drops any loop (and its streak counters) for profileID, then reconciles.
func (r *exitSupervisorRunner) restart(profileID string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	if _, ok := r.watched[profileID]; ok {
		if sup := r.ps.sup(); sup != nil {
			sup.Stop(profileID)
		}
		delete(r.watched, profileID)
	}
	r.mu.Unlock()
	r.poke()
}

// stop cancels reconciliation and all monitoring loops, waiting at most timeout.
func (r *exitSupervisorRunner) stop(timeout time.Duration) bool {
	if r == nil {
		return true
	}
	r.mu.Lock()
	cancel, done := r.cancel, r.done
	r.watched = make(map[string]time.Duration)
	r.mu.Unlock()
	if cancel == nil {
		return true
	}
	cancel()
	deadline := time.Now().Add(timeout)
	select {
	case <-done:
	case <-time.After(timeout):
		return false
	}
	return r.ps.sup().StopAll(time.Until(deadline))
}

func (ps *profileService) sup() *exitgate.Supervisor {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	return ps.supervisor
}

func (ps *profileService) supervisorChanged(profileID string) {
	if ps == nil {
		return
	}
	ps.mu.RLock()
	r := ps.runner
	ps.mu.RUnlock()
	if profileID == "" {
		r.poke()
		return
	}
	r.restart(profileID)
}

func (ps *profileService) stopSupervisor() {
	if ps == nil {
		return
	}
	ps.mu.RLock()
	r := ps.runner
	sup := ps.supervisor
	ps.mu.RUnlock()
	if r != nil {
		_ = r.stop(supervisorStopTimeout)
		return
	}
	_ = sup.StopAll(supervisorStopTimeout)
}
