package exitgate

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time { return c.t }

func waitUntil(t *testing.T, timeout time.Duration, step time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(step)
	}
	t.Fatalf("timed out waiting for %s", what)
}

type scriptedProber struct {
	mu   sync.Mutex
	obs  []Observation
	idx  int
	last store.BrowserProfile
}

func (p *scriptedProber) Probe(_ context.Context, profile store.BrowserProfile) Observation {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.last = profile
	if p.idx >= len(p.obs) {
		return Observation{OK: false, Unknown: true, Error: "exhausted"}
	}
	o := p.obs[p.idx]
	p.idx++
	return o
}

type recordingEnforcer struct {
	mu     sync.Mutex
	trips  []store.CircuitBreakState
	anchors []store.ExitAnchor
	clears int
}

func (e *recordingEnforcer) TripCircuitBreak(_ context.Context, _ string, st store.CircuitBreakState) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.trips = append(e.trips, st)
	return nil
}

func (e *recordingEnforcer) SaveAnchor(_ context.Context, _ string, anchor store.ExitAnchor) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.anchors = append(e.anchors, anchor)
	return nil
}

type recordingBridges struct {
	mu       sync.Mutex
	events   []bridgeEvent
	lockAlls []string
	unlocks  []string
}

type bridgeEvent struct {
	ID           string
	Reason       string
	CloseBrowser bool
}

func (b *recordingBridges) OnCircuitBreak(profileID, reason string, closeBrowser bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events = append(b.events, bridgeEvent{ID: profileID, Reason: reason, CloseBrowser: closeBrowser})
}

func (b *recordingBridges) LockAll(reason string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lockAlls = append(b.lockAlls, reason)
}

func (b *recordingBridges) Unlock(profileID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.unlocks = append(b.unlocks, profileID)
	return true
}

type recordingTunnels struct {
	mu       sync.Mutex
	prefixes []string
}

func (t *recordingTunnels) CloseByChainPrefix(_ context.Context, prefix string) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.prefixes = append(t.prefixes, prefix)
	return 1, nil
}

func TestSupervisorRunOnceDriftTripsWithinSameTick(t *testing.T) {
	prober := &scriptedProber{obs: []Observation{{
		OK: true, EgressIP: "203.0.113.10", Country: "JP", LatencyMS: 15,
	}}}
	enf := &recordingEnforcer{}
	bridges := &recordingBridges{}
	tunnels := &recordingTunnels{}
	sup := NewSupervisor(prober, enf)
	sup.Bridges = bridges
	sup.Tunnels = tunnels
	sup.Clock = &fakeClock{t: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}

	p := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Name: "t",
		Port: 19001,
		Auth: store.Auth{Username: "u", Password: "p"},
		ExitPolicy: store.ExitPolicy{
			Enabled:    true,
			AnchorMode: store.AnchorModeCountry,
			Anchor:     &store.ExitAnchor{CountryCode: "US"},
			TimeoutSec: 5,
		},
	}
	res, err := sup.RunOnce(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Trip || res.Violation != "country_drift" {
		t.Fatalf("res=%+v", res)
	}
	enf.mu.Lock()
	defer enf.mu.Unlock()
	if len(enf.trips) != 1 || !enf.trips[0].Active {
		t.Fatalf("trips=%+v", enf.trips)
	}
	bridges.mu.Lock()
	defer bridges.mu.Unlock()
	if len(bridges.events) != 1 || bridges.events[0].Reason != "country_drift" || bridges.events[0].CloseBrowser {
		t.Fatalf("bridges=%+v", bridges.events)
	}
	tunnels.mu.Lock()
	defer tunnels.mu.Unlock()
	wantPrefix := store.ProfileGroupName(p.ID)
	if len(tunnels.prefixes) != 1 || tunnels.prefixes[0] != wantPrefix {
		t.Fatalf("tunnels=%v want %q", tunnels.prefixes, wantPrefix)
	}
}

func TestSupervisorTripDoesNotUnlockViaBridgeControl(t *testing.T) {
	// AlreadyLocked path must not call Bridges/Tunnels (no unlock, no re-lock spam).
	prober := &scriptedProber{obs: []Observation{{
		OK: true, EgressIP: "203.0.113.10", Country: "US", LatencyMS: 10,
	}}}
	enf := &recordingEnforcer{}
	bridges := &recordingBridges{}
	tunnels := &recordingTunnels{}
	sup := NewSupervisor(prober, enf)
	sup.Bridges = bridges
	sup.Tunnels = tunnels
	sup.Clock = &fakeClock{t: time.Now().UTC()}

	p := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Port: 19001,
		Auth: store.Auth{Username: "u", Password: "p"},
		ExitPolicy: store.ExitPolicy{
			Enabled:    true,
			AnchorMode: store.AnchorModeCountry,
			Anchor:     &store.ExitAnchor{CountryCode: "US"},
		},
		CircuitBreak: &store.CircuitBreakState{Active: true, Violation: "country_drift"},
	}
	res, err := sup.RunOnce(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if !res.AlreadyLocked {
		t.Fatalf("res=%+v", res)
	}
	bridges.mu.Lock()
	defer bridges.mu.Unlock()
	tunnels.mu.Lock()
	defer tunnels.mu.Unlock()
	if len(bridges.events) != 0 || len(tunnels.prefixes) != 0 {
		t.Fatalf("AlreadyLocked must not touch bridges/tunnels: %+v %+v", bridges.events, tunnels.prefixes)
	}
}

func TestSupervisorProbeFailureDoesNotUnlock(t *testing.T) {
	prober := &scriptedProber{obs: []Observation{{
		OK: false, Unknown: true, Error: "dial timeout",
	}}}
	enf := &recordingEnforcer{}
	sup := NewSupervisor(prober, enf)
	sup.Clock = &fakeClock{t: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}

	p := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Port: 19001,
		Auth: store.Auth{Username: "u", Password: "p"},
		ExitPolicy: store.ExitPolicy{
			Enabled:    true,
			AnchorMode: store.AnchorModeCountry,
			Anchor:     &store.ExitAnchor{CountryCode: "US"},
		},
		CircuitBreak: &store.CircuitBreakState{
			Active:    true,
			Violation: "country_drift",
			Reason:    "already locked",
		},
	}
	res, err := sup.RunOnce(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if !res.AlreadyLocked {
		t.Fatalf("expected AlreadyLocked, got %+v", res)
	}
	enf.mu.Lock()
	defer enf.mu.Unlock()
	if len(enf.trips) != 0 || enf.clears != 0 {
		t.Fatalf("probe failure must not trip/clear while locked: trips=%d clears=%d", len(enf.trips), enf.clears)
	}
}

func TestSupervisorSuccessfulProbeDoesNotUnlockEither(t *testing.T) {
	prober := &scriptedProber{obs: []Observation{{
		OK: true, EgressIP: "203.0.113.10", Country: "US", LatencyMS: 10,
	}}}
	enf := &recordingEnforcer{}
	sup := NewSupervisor(prober, enf)
	sup.Clock = &fakeClock{t: time.Now().UTC()}

	p := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Port: 19001,
		Auth: store.Auth{Username: "u", Password: "p"},
		ExitPolicy: store.ExitPolicy{
			Enabled:    true,
			AnchorMode: store.AnchorModeCountry,
			Anchor:     &store.ExitAnchor{CountryCode: "US"},
		},
		CircuitBreak: &store.CircuitBreakState{Active: true, Violation: "country_drift"},
	}
	res, err := sup.RunOnce(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if !res.AlreadyLocked || res.Trip {
		t.Fatalf("success while locked must stay locked: %+v", res)
	}
	if len(enf.trips) != 0 {
		t.Fatal("must not re-trip or clear")
	}
}

func TestSupervisorOnSuspendLocksWithoutTrip(t *testing.T) {
	enf := &recordingEnforcer{}
	bridges := &recordingBridges{}
	sup := NewSupervisor(nil, enf)
	sup.Bridges = bridges
	sup.OnSuspend()
	bridges.mu.Lock()
	defer bridges.mu.Unlock()
	enf.mu.Lock()
	defer enf.mu.Unlock()
	if len(bridges.lockAlls) != 1 || bridges.lockAlls[0] != ReasonSystemSuspend {
		t.Fatalf("lockAlls=%v", bridges.lockAlls)
	}
	if len(enf.trips) != 0 || len(bridges.events) != 0 {
		t.Fatalf("suspend must not trip: trips=%d events=%d", len(enf.trips), len(bridges.events))
	}
}

func TestSupervisorOnPowerWakePassUnlocks(t *testing.T) {
	prober := &scriptedProber{obs: []Observation{{
		OK: true, EgressIP: "203.0.113.10", Country: "US", LatencyMS: 10,
	}}}
	enf := &recordingEnforcer{}
	bridges := &recordingBridges{}
	sup := NewSupervisor(prober, enf)
	sup.Bridges = bridges
	sup.WakeDebounce = 5 * time.Millisecond
	sup.Clock = &fakeClock{t: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}

	p := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Port: 19001,
		Auth: store.Auth{Username: "u", Password: "p"},
		ExitPolicy: store.ExitPolicy{
			Enabled:    true,
			AnchorMode: store.AnchorModeCountry,
			Anchor:     &store.ExitAnchor{CountryCode: "US"},
		},
	}
	sup.OnSuspend()
	sup.OnPowerWake(context.Background(), []store.BrowserProfile{p})
	if !sup.WaitWakeFlush(2 * time.Second) {
		t.Fatal("wake flush timeout")
	}
	bridges.mu.Lock()
	defer bridges.mu.Unlock()
	enf.mu.Lock()
	defer enf.mu.Unlock()
	if len(enf.trips) != 0 {
		t.Fatalf("pass must not trip: %+v", enf.trips)
	}
	if len(bridges.unlocks) != 1 || bridges.unlocks[0] != p.ID {
		t.Fatalf("unlocks=%v", bridges.unlocks)
	}
}

func TestSupervisorOnPowerWakeFailTrips(t *testing.T) {
	prober := &scriptedProber{obs: []Observation{{
		OK: false, Unknown: true, Error: "timeout",
	}}}
	enf := &recordingEnforcer{}
	bridges := &recordingBridges{}
	tunnels := &recordingTunnels{}
	sup := NewSupervisor(prober, enf)
	sup.Bridges = bridges
	sup.Tunnels = tunnels
	sup.WakeDebounce = 5 * time.Millisecond
	sup.Clock = &fakeClock{t: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}

	p := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Port: 19001,
		Auth: store.Auth{Username: "u", Password: "p"},
		ExitPolicy: store.ExitPolicy{
			Enabled:    true,
			AnchorMode: store.AnchorModeCountry,
			Anchor:     &store.ExitAnchor{CountryCode: "US"},
		},
	}
	sup.OnPowerWake(context.Background(), []store.BrowserProfile{p})
	if !sup.WaitWakeFlush(2 * time.Second) {
		t.Fatal("wake flush timeout")
	}
	enf.mu.Lock()
	defer enf.mu.Unlock()
	if len(enf.trips) != 1 || enf.trips[0].Violation != ViolationWakeReverifyFailed {
		t.Fatalf("trips=%+v", enf.trips)
	}
	bridges.mu.Lock()
	defer bridges.mu.Unlock()
	if len(bridges.events) != 1 || bridges.events[0].Reason != ViolationWakeReverifyFailed {
		t.Fatalf("events=%+v", bridges.events)
	}
	if len(bridges.unlocks) != 0 {
		t.Fatalf("must not unlock on fail: %v", bridges.unlocks)
	}
}

func TestSupervisorOnPowerWakeAlreadyLockedNeverUnlocks(t *testing.T) {
	prober := &scriptedProber{obs: []Observation{{
		OK: true, EgressIP: "203.0.113.10", Country: "US", LatencyMS: 10,
	}}}
	enf := &recordingEnforcer{}
	bridges := &recordingBridges{}
	sup := NewSupervisor(prober, enf)
	sup.Bridges = bridges
	sup.WakeDebounce = 5 * time.Millisecond
	sup.Clock = &fakeClock{t: time.Now().UTC()}

	p := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Port: 19001,
		Auth: store.Auth{Username: "u", Password: "p"},
		ExitPolicy: store.ExitPolicy{
			Enabled:    true,
			AnchorMode: store.AnchorModeCountry,
			Anchor:     &store.ExitAnchor{CountryCode: "US"},
		},
		CircuitBreak: &store.CircuitBreakState{Active: true, Violation: "country_drift"},
	}
	sup.OnPowerWake(context.Background(), []store.BrowserProfile{p})
	if !sup.WaitWakeFlush(2 * time.Second) {
		t.Fatal("wake flush timeout")
	}
	bridges.mu.Lock()
	defer bridges.mu.Unlock()
	enf.mu.Lock()
	defer enf.mu.Unlock()
	if len(bridges.unlocks) != 0 || len(enf.trips) != 0 {
		t.Fatalf("AlreadyLocked must not unlock/trip: unlocks=%v trips=%d", bridges.unlocks, len(enf.trips))
	}
}

func TestSupervisorOnPowerWakeDebounceMerges(t *testing.T) {
	prober := &scriptedProber{obs: []Observation{
		{OK: true, EgressIP: "203.0.113.10", Country: "US", LatencyMS: 10},
	}}
	enf := &recordingEnforcer{}
	bridges := &recordingBridges{}
	sup := NewSupervisor(prober, enf)
	sup.Bridges = bridges
	sup.WakeDebounce = 40 * time.Millisecond
	sup.Clock = &fakeClock{t: time.Now().UTC()}

	p1 := store.BrowserProfile{
		ID: "prof_0123456789ab", Port: 19001,
		Auth: store.Auth{Username: "u", Password: "p"},
		ExitPolicy: store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeAny},
	}
	p2 := store.BrowserProfile{
		ID: "prof_abcdef012345", Port: 19002,
		Auth: store.Auth{Username: "u", Password: "p"},
		ExitPolicy: store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeAny},
	}
	sup.OnPowerWake(context.Background(), []store.BrowserProfile{p1})
	time.Sleep(10 * time.Millisecond)
	sup.OnPowerWake(context.Background(), []store.BrowserProfile{p2})
	if !sup.WaitWakeFlush(2 * time.Second) {
		t.Fatal("wake flush timeout")
	}
	bridges.mu.Lock()
	defer bridges.mu.Unlock()
	// Latest snapshot only: p2 unlocked once (one probe consumed).
	if len(bridges.unlocks) != 1 || bridges.unlocks[0] != p2.ID {
		t.Fatalf("debounce should keep latest profiles only: unlocks=%v", bridges.unlocks)
	}
	prober.mu.Lock()
	defer prober.mu.Unlock()
	if prober.idx != 1 {
		t.Fatalf("expected single flush probe count idx=%d", prober.idx)
	}
}

type mutableProfileLoader struct {
	mu sync.RWMutex
	m  map[string]store.BrowserProfile
}

func newMutableProfileLoader(p store.BrowserProfile) *mutableProfileLoader {
	return &mutableProfileLoader{m: map[string]store.BrowserProfile{p.ID: p}}
}

func (l *mutableProfileLoader) LoadProfile(_ context.Context, id string) (store.BrowserProfile, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	p, ok := l.m[id]
	if !ok {
		return store.BrowserProfile{}, fmt.Errorf("profile %q missing", id)
	}
	return p, nil
}

func (l *mutableProfileLoader) set(p store.BrowserProfile) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.m[p.ID] = p
}

type loaderSyncEnforcer struct {
	loader *mutableProfileLoader
	rec    *recordingEnforcer
}

func (e *loaderSyncEnforcer) TripCircuitBreak(ctx context.Context, id string, st store.CircuitBreakState) error {
	if err := e.rec.TripCircuitBreak(ctx, id, st); err != nil {
		return err
	}
	e.loader.mu.Lock()
	defer e.loader.mu.Unlock()
	p := e.loader.m[id]
	p.CircuitBreak = &st
	e.loader.m[id] = p
	return nil
}

func (e *loaderSyncEnforcer) SaveAnchor(ctx context.Context, id string, anchor store.ExitAnchor) error {
	if err := e.rec.SaveAnchor(ctx, id, anchor); err != nil {
		return err
	}
	e.loader.mu.Lock()
	defer e.loader.mu.Unlock()
	p := e.loader.m[id]
	a := anchor
	p.ExitPolicy.Anchor = &a
	e.loader.m[id] = p
	return nil
}

func TestSupervisorStartNilClockNoPanic(t *testing.T) {
	p := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Port: 19001,
		Auth: store.Auth{Username: "u", Password: "p"},
		ExitPolicy: store.ExitPolicy{
			Enabled:            true,
			AnchorMode:         store.AnchorModeAny,
			MonitorIntervalSec: -1,
		},
	}
	loader := newMutableProfileLoader(p)
	sup := NewSupervisor(nil, &recordingEnforcer{})
	sup.Clock = nil
	sup.Loader = loader
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sup.Start(ctx, p)
	sup.Stop(p.ID)
}

func TestSupervisorLoopReloadsAnchorThenDriftTrips(t *testing.T) {
	p := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Port: 19001,
		Auth: store.Auth{Username: "u", Password: "p"},
		ExitPolicy: store.ExitPolicy{
			Enabled:            true,
			AnchorMode:         store.AnchorModeCountry,
			MonitorIntervalSec: 30,
		},
	}
	loader := newMutableProfileLoader(p)
	rec := &recordingEnforcer{}
	enf := &loaderSyncEnforcer{loader: loader, rec: rec}
	prober := &scriptedProber{obs: []Observation{
		{OK: true, EgressIP: "203.0.113.10", Country: "US", LatencyMS: 10},
		{OK: true, EgressIP: "203.0.113.11", Country: "JP", LatencyMS: 10},
	}}
	sup := NewSupervisor(prober, enf)
	sup.Loader = loader
	sup.TestInterval = 20 * time.Millisecond
	sup.Clock = &fakeClock{t: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sup.Start(ctx, p)

	waitUntil(t, 5*time.Second, 5*time.Millisecond, "country drift trip", func() bool {
		rec.mu.Lock()
		trips := len(rec.trips)
		rec.mu.Unlock()
		return trips >= 1
	})
	sup.Stop(p.ID)

	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.anchors) < 1 {
		t.Fatalf("expected anchor bind, anchors=%d", len(rec.anchors))
	}
	if len(rec.trips) != 1 || rec.trips[0].Violation != "country_drift" {
		t.Fatalf("trips=%+v", rec.trips)
	}
}

func TestSupervisorFastRestartIsolatesGeneration(t *testing.T) {
	p := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Port: 19001,
		Auth: store.Auth{Username: "u", Password: "p"},
		ExitPolicy: store.ExitPolicy{
			Enabled:            true,
			AnchorMode:         store.AnchorModeCountry,
			Anchor:             &store.ExitAnchor{CountryCode: "US"},
			MonitorIntervalSec: 30,
		},
	}
	loader := newMutableProfileLoader(p)
	gate := make(chan struct{})
	prober := &firstProbeGateProber{
		gate:  gate,
		stale: Observation{OK: true, EgressIP: "203.0.113.99", Country: "JP", LatencyMS: 5},
		ok:    Observation{OK: true, EgressIP: "203.0.113.10", Country: "US", LatencyMS: 5},
	}
	enf1 := &recordingEnforcer{}
	sup := NewSupervisor(prober, enf1)
	sup.Loader = loader
	sup.TestInterval = 5 * time.Millisecond
	sup.Clock = &fakeClock{t: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sup.Start(ctx, p)
	waitUntil(t, 5*time.Second, 5*time.Millisecond, "first generation blocked on gate", func() bool {
		prober.n.Lock()
		n := prober.count
		prober.n.Unlock()
		return n >= 1
	})
	sup.Stop(p.ID)
	close(gate)

	enf2 := &recordingEnforcer{}
	sup.Enforce = enf2
	sup.Start(ctx, p)
	waitUntil(t, 5*time.Second, 5*time.Millisecond, "second generation patrol probe", func() bool {
		prober.n.Lock()
		n := prober.count
		prober.n.Unlock()
		return n >= 2
	})
	sup.Stop(p.ID)

	enf2.mu.Lock()
	defer enf2.mu.Unlock()
	enf1.mu.Lock()
	t1 := len(enf1.trips)
	enf1.mu.Unlock()
	if t1 != 0 || len(enf2.trips) != 0 {
		t.Fatalf("stale generation must not enforce drift: enf1=%d enf2=%+v", t1, enf2.trips)
	}
}

type firstProbeGateProber struct {
	gate  chan struct{}
	n     sync.Mutex
	count int
	stale Observation
	ok    Observation
}

type transientThenOKLoader struct {
	mu             sync.Mutex
	transientLeft  int
	p              store.BrowserProfile
	loadOKAfterErr int
}

func (l *transientThenOKLoader) LoadProfile(_ context.Context, id string) (store.BrowserProfile, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if id != l.p.ID {
		return store.BrowserProfile{}, fmt.Errorf("profile %q missing", id)
	}
	if l.transientLeft > 0 {
		l.transientLeft--
		return store.BrowserProfile{}, fmt.Errorf("transient read failure")
	}
	l.loadOKAfterErr++
	return l.p, nil
}

func TestSupervisorLoopSurvivesTransientLoadThenTicks(t *testing.T) {
	p := store.BrowserProfile{
		ID:   "prof_0123456789ab",
		Port: 19001,
		Auth: store.Auth{Username: "u", Password: "p"},
		ExitPolicy: store.ExitPolicy{
			Enabled:            true,
			AnchorMode:         store.AnchorModeAny,
			MonitorIntervalSec: 30,
		},
	}
	loader := &transientThenOKLoader{transientLeft: 2, p: p}
	prober := &scriptedProber{obs: []Observation{
		{OK: true, EgressIP: "203.0.113.10", Country: "US", LatencyMS: 5},
		{OK: true, EgressIP: "203.0.113.11", Country: "US", LatencyMS: 5},
	}}
	sup := NewSupervisor(prober, &recordingEnforcer{})
	sup.Loader = loader
	sup.TestInterval = 15 * time.Millisecond
	sup.Clock = &fakeClock{t: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sup.Start(ctx, p)

	waitUntil(t, 5*time.Second, 5*time.Millisecond, "successful profile reload after transient errors", func() bool {
		loader.mu.Lock()
		ok := loader.loadOKAfterErr >= 1
		loader.mu.Unlock()
		return ok
	})
	waitUntil(t, 5*time.Second, 5*time.Millisecond, "at least one patrol probe", func() bool {
		prober.mu.Lock()
		n := prober.idx
		prober.mu.Unlock()
		return n >= 1
	})
	sup.Stop(p.ID)

	prober.mu.Lock()
	idx := prober.idx
	prober.mu.Unlock()
	if idx < 1 {
		t.Fatalf("expected at least one patrol probe after transient load errors, idx=%d", idx)
	}
	loader.mu.Lock()
	okLoads := loader.loadOKAfterErr
	loader.mu.Unlock()
	if okLoads < 1 {
		t.Fatalf("expected successful reload after transient errors, okLoads=%d", okLoads)
	}
}

func (p *firstProbeGateProber) Probe(ctx context.Context, _ store.BrowserProfile) Observation {
	p.n.Lock()
	p.count++
	n := p.count
	p.n.Unlock()
	if n == 1 {
		select {
		case <-p.gate:
		case <-ctx.Done():
			return Observation{Unknown: true, Error: "cancelled"}
		}
		return p.stale
	}
	return p.ok
}
