package exitgate

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

// Clock is injected so Supervisor tests never depend on wall time.
type Clock interface {
	Now() time.Time
}

type wallClock struct{}

func (wallClock) Now() time.Time { return time.Now().UTC() }

// Prober is injected so unit tests never access the public network.
type Prober interface {
	Probe(ctx context.Context, profile store.BrowserProfile) Observation
}

// ProfileLoader supplies fresh profile state (anchor, circuit break) each tick.
type ProfileLoader interface {
	LoadProfile(ctx context.Context, profileID string) (store.BrowserProfile, error)
}

// Enforcer persists circuit breaks and anchors. It must not clear breaks on probe failure.
type Enforcer interface {
	TripCircuitBreak(ctx context.Context, profileID string, st store.CircuitBreakState) error
	SaveAnchor(ctx context.Context, profileID string, anchor store.ExitAnchor) error
}

// HistoryRecorder appends salted egress history (optional).
type HistoryRecorder interface {
	RecordExit(ctx context.Context, profileID, ip, country, anchorMode string, at time.Time) error
}

// BridgeControl locks (or optionally stops) the isolated browser bridge on trip.
// Periodic ticks never Unlock; only OnPowerWake (pass) or confirm-anchor may unlock.
type BridgeControl interface {
	OnCircuitBreak(profileID, reason string, closeBrowser bool)
	LockAll(reason string)
	Unlock(profileID string) bool
}

// TunnelCutter closes Mihomo connections belonging to a profile chain prefix.
type TunnelCutter interface {
	CloseByChainPrefix(ctx context.Context, prefix string) (int, error)
}

const (
	// DefaultWakeDebounce coalesces resume / session-unlock bursts (P8-DESIGN §1.4 / §5).
	DefaultWakeDebounce = time.Second
	// ViolationWakeReverifyFailed is set when post-suspend reverify fails once.
	ViolationWakeReverifyFailed = "wake_reverify_failed"
	// ReasonSystemSuspend is the LockAll reason on PBT_APMSUSPEND (no CircuitBreak).
	ReasonSystemSuspend = "system_suspend"
)

// Supervisor runs fail-closed exit monitoring for managed profiles.
type Supervisor struct {
	Clock        Clock
	Prober       Prober
	Loader       ProfileLoader
	Enforce      Enforcer
	History      HistoryRecorder
	Bridges      BridgeControl // optional; P8.2b/2c
	Tunnels      TunnelCutter  // optional; P8.2b
	Rand         *rand.Rand    // optional; for interval jitter
	WakeDebounce time.Duration // 0 → DefaultWakeDebounce
	// TestInterval overrides poll spacing when > 0 (unit tests only).
	TestInterval time.Duration

	mu           sync.Mutex
	randMu       sync.Mutex
	generationSeq uint64
	watchers     map[string]*profileWatch
	loops        sync.WaitGroup

	wakeMu       sync.Mutex
	wakeTimer    *time.Timer
	wakeProfiles []store.BrowserProfile
	wakeCtx      context.Context
	wakeDone     chan struct{} // closed when a scheduled wake flush finishes (tests)
}

type profileWatch struct {
	cancel     context.CancelFunc
	generation uint64
	state      TickState
}

// NewSupervisor returns a Supervisor with wall clock default.
func NewSupervisor(prober Prober, enforce Enforcer) *Supervisor {
	return &Supervisor{
		Clock:    wallClock{},
		Prober:   prober,
		Enforce:  enforce,
		watchers: make(map[string]*profileWatch),
	}
}

func (s *Supervisor) now() time.Time {
	if s.Clock == nil {
		return time.Now().UTC()
	}
	return s.Clock.Now()
}

func watcherStale(w *profileWatch, expectedGen uint64) bool {
	return expectedGen != 0 && (w == nil || w.generation != expectedGen)
}

// RunOnce evaluates a single profile tick (tests + wake path).
func (s *Supervisor) RunOnce(ctx context.Context, profile store.BrowserProfile) (TickResult, error) {
	s.mu.Lock()
	var expectedGen uint64
	if w := s.watchers[profile.ID]; w != nil {
		expectedGen = w.generation
	}
	s.mu.Unlock()
	return s.runOnceWithGen(ctx, profile, expectedGen)
}

func (s *Supervisor) runOnceWithGen(ctx context.Context, profile store.BrowserProfile, expectedGen uint64) (TickResult, error) {
	now := s.now()

	s.mu.Lock()
	w := s.watchers[profile.ID]
	if watcherStale(w, expectedGen) {
		s.mu.Unlock()
		return TickResult{}, nil
	}
	var st TickState
	if w != nil {
		st = w.state
	}
	s.mu.Unlock()

	obs := Observation{OK: false, Error: "prober not configured", Unknown: true}
	if s.Prober != nil {
		obs = s.Prober.Probe(ctx, profile)
	}

	res := EvaluateSupervisorTick(profile.ExitPolicy, profile.ExitPolicy.Anchor, profile.IsCircuitBroken(), st, obs, now)

	s.mu.Lock()
	w = s.watchers[profile.ID]
	stale := watcherStale(w, expectedGen)
	if !stale && w != nil {
		w.state = res.State
	}
	s.mu.Unlock()
	if stale {
		return res, nil
	}

	if res.AlreadyLocked {
		return res, nil
	}
	if res.Trip {
		// Lock the bridge before the (slower) persist + recompile so new traffic stops at
		// once and a confirm-anchor that lands after persist is never undone by a late lock.
		if s.Bridges != nil {
			s.Bridges.OnCircuitBreak(profile.ID, res.Violation, profile.ExitPolicy.CloseBrowserOnBreak)
		}
		if s.Enforce != nil {
			err := s.Enforce.TripCircuitBreak(ctx, profile.ID, store.CircuitBreakState{
				Active:      true,
				TriggeredAt: now,
				Violation:   res.Violation,
				Reason:      res.Reason,
				ObservedExit: &store.ExitAnchor{
					IP:          obs.EgressIP,
					CountryCode: obs.Country,
					Region:      obs.Region,
					City:        obs.City,
					BoundAt:     now,
				},
			})
			if err != nil {
				return res, err
			}
		}
		// Selective tunnel cut after persist — never auto-unlock here.
		if s.Tunnels != nil {
			prefix := store.ProfileGroupName(profile.ID)
			_, _ = s.Tunnels.CloseByChainPrefix(ctx, prefix)
		}
		return res, nil
	}
	if res.BindAnchor != nil && s.Enforce != nil {
		if err := s.Enforce.SaveAnchor(ctx, profile.ID, *res.BindAnchor); err != nil {
			return res, err
		}
	}
	if res.RecordHistory && s.History != nil {
		_ = s.History.RecordExit(ctx, profile.ID, res.HistoryIP, res.HistoryCC, profile.ExitPolicy.AnchorMode, now)
	}
	return res, nil
}

// Start begins a monitoring loop for profile. Stop cancels it.
// generation guards against late ticks after stop/restart.
func (s *Supervisor) Start(parent context.Context, profile store.BrowserProfile) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.watchers == nil {
		s.watchers = make(map[string]*profileWatch)
	}
	if old, ok := s.watchers[profile.ID]; ok {
		old.cancel()
	}
	ctx, cancel := context.WithCancel(parent)
	s.generationSeq++
	gen := s.generationSeq
	w := &profileWatch{cancel: cancel, generation: gen}
	s.watchers[profile.ID] = w
	s.loops.Add(1)
	go s.loop(ctx, gen, profile.ID, profile)
}

// Stop cancels monitoring for profileID.
func (s *Supervisor) Stop(profileID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w, ok := s.watchers[profileID]; ok {
		w.cancel()
		delete(s.watchers, profileID)
	}
}

// Watching reports whether profileID currently has a monitoring loop.
func (s *Supervisor) Watching(profileID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.watchers[profileID]
	return ok
}

// StopAll cancels every monitoring loop and any pending wake flush, then waits up to
// timeout for loop goroutines and an already-running wake flush to exit. Returns false
// if the wait timed out.
func (s *Supervisor) StopAll(timeout time.Duration) bool {
	if s == nil {
		return true
	}
	deadline := time.Now().Add(timeout)
	s.mu.Lock()
	for id, w := range s.watchers {
		w.cancel()
		delete(s.watchers, id)
	}
	s.mu.Unlock()

	var flushing chan struct{}
	s.wakeMu.Lock()
	if s.wakeTimer != nil && s.wakeTimer.Stop() {
		if s.wakeDone != nil {
			close(s.wakeDone)
		}
		s.wakeDone = nil
	} else {
		// Timer already fired: flushWake may still be persisting a break / recompiling.
		flushing = s.wakeDone
	}
	s.wakeTimer = nil
	s.wakeProfiles = nil
	s.wakeMu.Unlock()

	done := make(chan struct{})
	go func() {
		s.loops.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Until(deadline)):
		return false
	}
	if flushing == nil {
		return true
	}
	select {
	case <-flushing:
		return true
	case <-time.After(time.Until(deadline)):
		return false
	}
}

// MonitorInterval is the base periodic spacing for policy (before jitter); 0 means off.
func MonitorInterval(policy store.ExitPolicy) time.Duration {
	return time.Duration(store.EffectiveMonitorIntervalSec(policy)) * time.Second
}

func (s *Supervisor) loop(ctx context.Context, gen uint64, profileID string, lastGood store.BrowserProfile) {
	defer s.loops.Done()
	profile := lastGood
	for {
		loaded, err := s.loadProfileForTick(ctx, profileID)
		if err == nil {
			lastGood = loaded
			profile = loaded
		} else if profileLoadDefinitiveGone(err) {
			return
		} else if lastGood.ID != "" {
			profile = lastGood
		}
		interval := MonitorInterval(profile.ExitPolicy)
		if interval > 0 && s.TestInterval > 0 {
			interval = s.TestInterval
		}
		if interval <= 0 {
			<-ctx.Done()
			return
		}
		interval = s.jitter(interval)
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		s.mu.Lock()
		w, ok := s.watchers[profileID]
		alive := ok && w.generation == gen
		s.mu.Unlock()
		if !alive {
			return
		}
		loaded, err = s.loadProfileForTick(ctx, profileID)
		if err == nil {
			lastGood = loaded
			profile = loaded
		} else if profileLoadDefinitiveGone(err) {
			return
		} else if lastGood.ID != "" {
			profile = lastGood
		} else {
			continue
		}
		_, _ = s.runOnceWithGen(ctx, profile, gen)
	}
}

// profileLoadDefinitiveGone reports errors that mean the profile/environment will not reappear
// (as opposed to transient I/O or missing loader wiring).
func profileLoadDefinitiveGone(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	msg := err.Error()
	if strings.Contains(msg, "不存在") {
		return true
	}
	if strings.HasPrefix(msg, "profile ") && strings.Contains(msg, "missing") {
		return true
	}
	return false
}

func (s *Supervisor) loadProfileForTick(ctx context.Context, profileID string) (store.BrowserProfile, error) {
	if s.Loader == nil {
		return store.BrowserProfile{}, fmt.Errorf("supervisor: profile loader not configured")
	}
	return s.Loader.LoadProfile(ctx, profileID)
}

func (s *Supervisor) jitter(base time.Duration) time.Duration {
	// ±10% uniform jitter (docs/P8-DESIGN.md §1.4).
	r := s.Rand
	if r == nil {
		r = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	s.randMu.Lock()
	f := 0.9 + r.Float64()*0.2
	s.randMu.Unlock()
	return time.Duration(float64(base) * f)
}

// OnSuspend locks every bridge for system suspend. It does not write CircuitBreak
// or compile REJECT — wake reverify decides unlock vs elevate to drift break.
func (s *Supervisor) OnSuspend() {
	if s == nil || s.Bridges == nil {
		return
	}
	s.Bridges.LockAll(ReasonSystemSuspend)
}

// OnPowerWake schedules a debounced reverify of profiles after resume / session unlock.
// Multiple calls within WakeDebounce keep only the latest profile snapshot.
func (s *Supervisor) OnPowerWake(ctx context.Context, profiles []store.BrowserProfile) {
	if s == nil {
		return
	}
	d := s.WakeDebounce
	if d <= 0 {
		d = DefaultWakeDebounce
	}
	if ctx == nil {
		ctx = context.Background()
	}
	cp := append([]store.BrowserProfile(nil), profiles...)

	s.wakeMu.Lock()
	defer s.wakeMu.Unlock()
	s.wakeProfiles = cp
	s.wakeCtx = ctx
	if s.wakeTimer != nil {
		s.wakeTimer.Stop()
	}
	done := make(chan struct{})
	s.wakeDone = done
	s.wakeTimer = time.AfterFunc(d, func() {
		s.flushWake()
		close(done)
	})
}

// WaitWakeFlush blocks until the pending wake flush completes (tests).
func (s *Supervisor) WaitWakeFlush(timeout time.Duration) bool {
	s.wakeMu.Lock()
	done := s.wakeDone
	s.wakeMu.Unlock()
	if done == nil {
		return true
	}
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

func (s *Supervisor) flushWake() {
	s.wakeMu.Lock()
	profiles := s.wakeProfiles
	ctx := s.wakeCtx
	s.wakeProfiles = nil
	s.wakeTimer = nil
	s.wakeMu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	for _, p := range profiles {
		s.reverifyAfterWake(ctx, p)
	}
}

func (s *Supervisor) reverifyAfterWake(ctx context.Context, profile store.BrowserProfile) {
	if profile.IsCircuitBroken() {
		_, _ = s.RunOnce(ctx, profile)
		return
	}

	now := s.now()

	obs := Observation{OK: false, Error: "prober not configured", Unknown: true}
	if s.Prober != nil {
		obs = s.Prober.Probe(ctx, profile)
	}

	// Single-shot wake rule: any unknown/fail elevates to circuit break immediately.
	if !obs.OK || obs.Unknown {
		s.tripWakeFailure(ctx, profile, obs, now, "wake probe failed or unknown")
		return
	}

	s.mu.Lock()
	w := s.watchers[profile.ID]
	var st TickState
	var gen uint64
	if w != nil {
		st = w.state
		gen = w.generation
	}
	s.mu.Unlock()

	res := EvaluateSupervisorTick(profile.ExitPolicy, profile.ExitPolicy.Anchor, false, st, obs, now)

	s.mu.Lock()
	w = s.watchers[profile.ID]
	stale := gen != 0 && (w == nil || w.generation != gen)
	if !stale && w != nil {
		w.state = res.State
	}
	s.mu.Unlock()
	if stale {
		return
	}

	if res.Trip {
		// Remap generic trip to wake_reverify_failed for suspend→wake elevation.
		st := store.CircuitBreakState{
			Active:      true,
			TriggeredAt: now,
			Violation:   ViolationWakeReverifyFailed,
			Reason:      res.Violation + ": " + res.Reason,
			ObservedExit: &store.ExitAnchor{
				IP:          obs.EgressIP,
				CountryCode: obs.Country,
				Region:      obs.Region,
				City:        obs.City,
				BoundAt:     now,
			},
		}
		if s.Bridges != nil {
			s.Bridges.OnCircuitBreak(profile.ID, ViolationWakeReverifyFailed, profile.ExitPolicy.CloseBrowserOnBreak)
		}
		if s.Enforce != nil {
			_ = s.Enforce.TripCircuitBreak(ctx, profile.ID, st)
		}
		if s.Tunnels != nil {
			_, _ = s.Tunnels.CloseByChainPrefix(ctx, store.ProfileGroupName(profile.ID))
		}
		return
	}

	if res.BindAnchor != nil && s.Enforce != nil {
		_ = s.Enforce.SaveAnchor(ctx, profile.ID, *res.BindAnchor)
	}
	if res.RecordHistory && s.History != nil {
		_ = s.History.RecordExit(ctx, profile.ID, res.HistoryIP, res.HistoryCC, profile.ExitPolicy.AnchorMode, now)
	}
	if s.Bridges != nil {
		s.Bridges.Unlock(profile.ID)
	}
}

func (s *Supervisor) tripWakeFailure(ctx context.Context, profile store.BrowserProfile, obs Observation, now time.Time, reason string) {
	st := store.CircuitBreakState{
		Active:      true,
		TriggeredAt: now,
		Violation:   ViolationWakeReverifyFailed,
		Reason:      reason,
		ObservedExit: &store.ExitAnchor{
			IP:          obs.EgressIP,
			CountryCode: obs.Country,
			Region:      obs.Region,
			City:        obs.City,
			BoundAt:     now,
		},
	}
	if s.Bridges != nil {
		s.Bridges.OnCircuitBreak(profile.ID, ViolationWakeReverifyFailed, profile.ExitPolicy.CloseBrowserOnBreak)
	}
	if s.Enforce != nil {
		_ = s.Enforce.TripCircuitBreak(ctx, profile.ID, st)
	}
	if s.Tunnels != nil {
		_, _ = s.Tunnels.CloseByChainPrefix(ctx, store.ProfileGroupName(profile.ID))
	}
}