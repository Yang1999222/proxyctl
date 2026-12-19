package exitgate

import (
	"context"
	"math/rand"
	"sync"
	"testing"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

type countingProber struct {
	mu  sync.Mutex
	n   int
	obs Observation
}

func (p *countingProber) Probe(context.Context, store.BrowserProfile) Observation {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.n++
	return p.obs
}

func (p *countingProber) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.n
}

func TestMonitorIntervalClampAndDefaults(t *testing.T) {
	cases := []struct {
		sec  int
		want time.Duration
	}{
		{-1, 0},
		{0, 60 * time.Second},
		{1, 30 * time.Second},
		{29, 30 * time.Second},
		{30, 30 * time.Second},
		{120, 120 * time.Second},
		{600, 600 * time.Second},
		{601, 600 * time.Second},
		{86400, 600 * time.Second},
	}
	for _, c := range cases {
		got := MonitorInterval(store.ExitPolicy{Enabled: true, MonitorIntervalSec: c.sec})
		if got != c.want {
			t.Errorf("MonitorInterval(%d)=%v want %v", c.sec, got, c.want)
		}
	}
}

func TestSupervisorJitterWithinTenPercent(t *testing.T) {
	sup := NewSupervisor(nil, nil)
	sup.Rand = rand.New(rand.NewSource(42))
	base := 60 * time.Second
	lo, hi := time.Duration(float64(base)*0.9), time.Duration(float64(base)*1.1)
	minSeen, maxSeen := hi, lo
	for i := 0; i < 2000; i++ {
		d := sup.jitter(base)
		if d < lo || d > hi {
			t.Fatalf("jitter %v outside [%v, %v]", d, lo, hi)
		}
		if d < minSeen {
			minSeen = d
		}
		if d > maxSeen {
			maxSeen = d
		}
	}
	// Must actually spread across the band, not collapse to a fixed beat.
	if minSeen > time.Duration(float64(base)*0.92) || maxSeen < time.Duration(float64(base)*1.08) {
		t.Fatalf("jitter not spread: min=%v max=%v", minSeen, maxSeen)
	}
}

func TestSupervisorIntervalOffNeverProbesEvenWithTestInterval(t *testing.T) {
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
	prober := &countingProber{obs: Observation{OK: false, Unknown: true}}
	enf := &recordingEnforcer{}
	sup := NewSupervisor(prober, enf)
	sup.Loader = newMutableProfileLoader(p)
	sup.TestInterval = 2 * time.Millisecond
	sup.Start(context.Background(), p)
	time.Sleep(80 * time.Millisecond)
	if !sup.StopAll(2 * time.Second) {
		t.Fatal("StopAll timed out")
	}
	if n := prober.count(); n != 0 {
		t.Fatalf("monitor_interval_sec=-1 must never probe, probes=%d", n)
	}
	if len(enf.trips) != 0 {
		t.Fatalf("interval off must never trip: %+v", enf.trips)
	}
}

func TestSupervisorStopAllHaltsLoopsWithinDeadline(t *testing.T) {
	prober := &countingProber{obs: Observation{OK: true, EgressIP: "203.0.113.10", Country: "US"}}
	sup := NewSupervisor(prober, &recordingEnforcer{})
	sup.TestInterval = 2 * time.Millisecond
	loader := &mutableProfileLoader{m: map[string]store.BrowserProfile{}}
	sup.Loader = loader
	ids := []string{"prof_0123456789ab", "prof_abcdef012345", "prof_00000000aaaa"}
	for _, id := range ids {
		p := store.BrowserProfile{
			ID:         id,
			Port:       19001,
			Auth:       store.Auth{Username: "u", Password: "p"},
			ExitPolicy: store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeAny},
		}
		loader.set(p)
		sup.Start(context.Background(), p)
	}
	waitUntil(t, 5*time.Second, 2*time.Millisecond, "loops probing", func() bool { return prober.count() >= 3 })

	if !sup.StopAll(2 * time.Second) {
		t.Fatal("StopAll did not finish within deadline (goroutine leak)")
	}
	for _, id := range ids {
		if sup.Watching(id) {
			t.Fatalf("%s still watched after StopAll", id)
		}
	}
	after := prober.count()
	time.Sleep(50 * time.Millisecond)
	if n := prober.count(); n != after {
		t.Fatalf("probes continued after StopAll: %d -> %d", after, n)
	}
}

func TestSupervisorStopAllCancelsPendingWake(t *testing.T) {
	prober := &countingProber{obs: Observation{OK: false, Unknown: true}}
	enf := &recordingEnforcer{}
	sup := NewSupervisor(prober, enf)
	sup.WakeDebounce = 50 * time.Millisecond
	p := store.BrowserProfile{
		ID:         "prof_0123456789ab",
		Port:       19001,
		Auth:       store.Auth{Username: "u", Password: "p"},
		ExitPolicy: store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeAny},
	}
	sup.OnPowerWake(context.Background(), []store.BrowserProfile{p})
	if !sup.StopAll(time.Second) {
		t.Fatal("StopAll timed out")
	}
	if !sup.WaitWakeFlush(time.Second) {
		t.Fatal("WaitWakeFlush must not hang after StopAll")
	}
	time.Sleep(100 * time.Millisecond)
	if prober.count() != 0 || len(enf.trips) != 0 {
		t.Fatalf("cancelled wake must not probe/trip: probes=%d trips=%d", prober.count(), len(enf.trips))
	}
}

type blockingProber struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (p *blockingProber) Probe(context.Context, store.BrowserProfile) Observation {
	p.once.Do(func() { close(p.started) })
	<-p.release
	return Observation{OK: false, Unknown: true}
}

func TestSupervisorStopAllWaitsForRunningWakeFlush(t *testing.T) {
	prober := &blockingProber{started: make(chan struct{}), release: make(chan struct{})}
	enf := &recordingEnforcer{}
	sup := NewSupervisor(prober, enf)
	sup.WakeDebounce = time.Millisecond
	p := store.BrowserProfile{
		ID:         "prof_0123456789ab",
		Port:       19001,
		Auth:       store.Auth{Username: "u", Password: "p"},
		ExitPolicy: store.ExitPolicy{Enabled: true, AnchorMode: store.AnchorModeAny},
	}
	sup.OnPowerWake(context.Background(), []store.BrowserProfile{p})
	select {
	case <-prober.started:
	case <-time.After(5 * time.Second):
		t.Fatal("wake flush never probed")
	}

	if sup.StopAll(50 * time.Millisecond) {
		t.Fatal("StopAll must not report success while a wake flush is still running")
	}

	stopped := make(chan bool, 1)
	go func() { stopped <- sup.StopAll(5 * time.Second) }()
	select {
	case <-stopped:
		t.Fatal("StopAll returned before the running wake flush finished")
	case <-time.After(50 * time.Millisecond):
	}
	close(prober.release)
	if !<-stopped {
		t.Fatal("StopAll timed out after wake flush finished")
	}
	enf.mu.Lock()
	defer enf.mu.Unlock()
	if len(enf.trips) != 1 {
		t.Fatalf("wake flush must finish persisting its break before StopAll returns, trips=%d", len(enf.trips))
	}
}
