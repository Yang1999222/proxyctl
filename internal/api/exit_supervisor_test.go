package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/Yang1999222/proxyctl/internal/exitgate"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

type seqProber struct {
	mu    sync.Mutex
	seq   []exitgate.Observation
	cycle bool
	n     int
}

func (p *seqProber) Probe(context.Context, store.BrowserProfile) exitgate.Observation {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := p.n
	p.n++
	if len(p.seq) == 0 {
		return exitgate.Observation{OK: false, Unknown: true, Error: "no script"}
	}
	if p.cycle {
		i %= len(p.seq)
	} else if i >= len(p.seq) {
		i = len(p.seq) - 1
	}
	return p.seq[i]
}

func (p *seqProber) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.n
}

func (p *seqProber) set(cycle bool, seq ...exitgate.Observation) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.seq, p.cycle = seq, cycle
}

var (
	obsUS      = exitgate.Observation{OK: true, EgressIP: "203.0.113.10", Country: "US", LatencyMS: 10}
	obsJP      = exitgate.Observation{OK: true, EgressIP: "203.0.113.20", Country: "JP", LatencyMS: 10}
	obsUnknown = exitgate.Observation{OK: false, Unknown: true, Error: "timeout"}
)

type supervisedEnv struct {
	srv       *Server
	stateRoot string
	chainID   string
	prober    *seqProber
}

// newSupervisedEnv builds an in-process server with fast supervisor timing and an
// injected prober. Must be called before any srv.Shutdown cleanup is registered.
func newSupervisedEnv(t *testing.T) *supervisedEnv {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROXYCTL_TEST_FAKE_BROWSER", "1")
	t.Setenv("PROXYCTL_BROWSER_PATH", exe)
	_, stateRoot, chainID := setupProfilesTestEnv(t)

	oldReconcile := supervisorReconcileEvery
	supervisorReconcileEvery = 20 * time.Millisecond
	t.Cleanup(func() { supervisorReconcileEvery = oldReconcile })

	srv := NewInProcessServer()
	t.Cleanup(srv.Shutdown)
	srv.profiles.coreAliveCheck = func(env) bool { return true }
	srv.profiles.ensureSupervisor()
	prober := &seqProber{}
	sup := srv.profiles.supervisor
	sup.Prober = prober
	sup.TestInterval = 15 * time.Millisecond
	sup.WakeDebounce = 5 * time.Millisecond
	return &supervisedEnv{srv: srv, stateRoot: stateRoot, chainID: chainID, prober: prober}
}

func (e *supervisedEnv) createProfile(t *testing.T, name string, policy map[string]any) string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"name":        name,
		"chain_id":    e.chainID,
		"browser":     "auto",
		"exit_policy": policy,
		"apply":       false,
	})
	rec := httptest.NewRecorder()
	e.srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/profiles", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("create %s: %d %s", name, rec.Code, rec.Body.String())
	}
	var out struct {
		Profile struct {
			ID string `json:"id"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Profile.ID
}

func (e *supervisedEnv) launch(t *testing.T, id string) {
	t.Helper()
	ev, err := openEnv()
	if err != nil {
		t.Fatal(err)
	}
	st, err := ev.loadStore()
	if err != nil {
		t.Fatal(err)
	}
	p, _, ok := st.FindProfile(id)
	if !ok {
		t.Fatalf("profile %s missing", id)
	}
	if _, err := e.srv.profiles.mgr.Launch(p, paths.ProfileBrowserDir(e.stateRoot, id)); err != nil {
		t.Fatalf("launch fake browser: %v", err)
	}
}

func countryPolicy(interval int) map[string]any {
	return map[string]any{
		"enabled":              true,
		"anchor_mode":          "country",
		"anchor":               map[string]any{"country_code": "US"},
		"monitor_interval_sec": interval,
		"timeout_sec":          5,
	}
}

func activeBreak(t *testing.T, stateRoot, id string) *store.CircuitBreakState {
	t.Helper()
	cb, err := store.LoadCircuitBreak(stateRoot, id)
	if err != nil {
		t.Fatalf("load circuit break: %v", err)
	}
	return cb
}

func compiledListenerProxy(stateRoot, id string) string {
	b, err := os.ReadFile(paths.ConfigYAML(stateRoot))
	if err != nil {
		return ""
	}
	var cfg struct {
		Listeners []map[string]any `yaml:"listeners"`
	}
	if yaml.Unmarshal(b, &cfg) != nil {
		return ""
	}
	for _, l := range cfg.Listeners {
		if l["name"] == store.ProfileListenerName(id) {
			s, _ := l["proxy"].(string)
			return s
		}
	}
	return ""
}

func TestExitSupervisorStartsWithServerAndDriftBreaks(t *testing.T) {
	e := newSupervisedEnv(t)
	id := e.createProfile(t, "drift", countryPolicy(30))
	e.launch(t, id)
	e.prober.set(false, obsJP)

	e.srv.StartExitSupervisor(context.Background())

	waitUntilAPI(t, 5*time.Second, "drift break persisted", func() bool {
		cb := activeBreak(t, e.stateRoot, id)
		return cb != nil && cb.Violation == "country_drift"
	})
	waitUntilAPI(t, 5*time.Second, "bridge locked", func() bool { return e.srv.profiles.mgr.Locked(id) })
	waitUntilAPI(t, 5*time.Second, "listener compiled to REJECT", func() bool {
		return compiledListenerProxy(e.stateRoot, id) == "REJECT"
	})
	if !e.srv.profiles.mgr.IsRunning(id) {
		t.Fatal("close_browser_on_break defaults false: browser must stay alive")
	}
	waitUntilAPI(t, 5*time.Second, "broken profile dropped from periodic watch", func() bool {
		return !e.srv.profiles.supervisor.Watching(id)
	})
}

func TestExitSupervisorThreeUnknownsBreakViaCoreDown(t *testing.T) {
	e := newSupervisedEnv(t)
	id := e.createProfile(t, "core-down", countryPolicy(30))
	e.launch(t, id)
	// Real prober: core reported down must short-circuit to chain_dropped unknown (no network).
	e.srv.profiles.supervisor.Prober = profileProber{ps: e.srv.profiles}
	e.srv.profiles.coreAliveCheck = func(env) bool { return false }

	e.srv.StartExitSupervisor(context.Background())

	waitUntilAPI(t, 5*time.Second, "probe_unknown break", func() bool {
		cb := activeBreak(t, e.stateRoot, id)
		return cb != nil && cb.Violation == "probe_unknown"
	})
	cb := activeBreak(t, e.stateRoot, id)
	if !bytes.Contains([]byte(cb.Reason), []byte("chain_dropped")) {
		t.Fatalf("reason should carry chain_dropped, got %q", cb.Reason)
	}
	if !e.srv.profiles.mgr.Locked(id) {
		t.Fatal("bridge must be locked no later than the break is persisted")
	}
	waitUntilAPI(t, 5*time.Second, "listener compiled to REJECT", func() bool {
		return compiledListenerProxy(e.stateRoot, id) == "REJECT"
	})
}

func TestExitSupervisorTwoUnknownsNeverBreak(t *testing.T) {
	e := newSupervisedEnv(t)
	id := e.createProfile(t, "two-unknown", countryPolicy(30))
	e.launch(t, id)
	e.prober.set(true, obsUnknown, obsUnknown, obsUS)

	e.srv.StartExitSupervisor(context.Background())

	waitUntilAPI(t, 5*time.Second, "several unknown/ok cycles", func() bool { return e.prober.count() >= 9 })
	if cb := activeBreak(t, e.stateRoot, id); cb != nil {
		t.Fatalf("two consecutive unknowns must not break: %+v", cb)
	}
	if e.srv.profiles.mgr.Locked(id) {
		t.Fatal("bridge must stay unlocked")
	}
}

func TestExitSupervisorSuccessNeverClearsExistingBreak(t *testing.T) {
	e := newSupervisedEnv(t)
	id := e.createProfile(t, "pre-broken", countryPolicy(30))
	if err := store.SaveCircuitBreak(e.stateRoot, id, store.CircuitBreakState{
		Active: true, Violation: "country_drift", Reason: "pre-existing",
	}); err != nil {
		t.Fatal(err)
	}
	e.launch(t, id)
	e.srv.profiles.mgr.Lock(id, "country_drift")
	e.prober.set(false, obsUS)

	e.srv.StartExitSupervisor(context.Background())
	time.Sleep(150 * time.Millisecond)

	ev, _ := openEnv()
	st, err := ev.loadStore()
	if err != nil {
		t.Fatal(err)
	}
	p, _, _ := st.FindProfile(id)
	if _, err := e.srv.profiles.supervisor.RunOnce(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if cb := activeBreak(t, e.stateRoot, id); cb == nil || cb.Reason != "pre-existing" {
		t.Fatalf("successful probe must not clear/overwrite break: %+v", cb)
	}
	if !e.srv.profiles.mgr.Locked(id) {
		t.Fatal("successful probe must not unlock bridge")
	}
	if e.srv.profiles.supervisor.Watching(id) {
		t.Fatal("broken profile must not be periodically watched")
	}
}

func TestExitSupervisorIntervalOffAndStoppedBrowserNeverProbe(t *testing.T) {
	e := newSupervisedEnv(t)
	off := e.createProfile(t, "off", countryPolicy(-1))
	idle := e.createProfile(t, "idle", countryPolicy(30))
	e.launch(t, off)
	e.prober.set(false, obsUnknown)

	e.srv.StartExitSupervisor(context.Background())
	time.Sleep(200 * time.Millisecond)

	if n := e.prober.count(); n != 0 {
		t.Fatalf("interval -1 / not-running profiles must never probe, probes=%d", n)
	}
	for _, id := range []string{off, idle} {
		if e.srv.profiles.supervisor.Watching(id) {
			t.Fatalf("%s must not be watched", id)
		}
		if cb := activeBreak(t, e.stateRoot, id); cb != nil {
			t.Fatalf("%s must not break: %+v", id, cb)
		}
	}
}

func TestExitSupervisorShutdownStopsTicking(t *testing.T) {
	e := newSupervisedEnv(t)
	id := e.createProfile(t, "shutdown", countryPolicy(30))
	e.launch(t, id)
	e.prober.set(false, obsUS)

	e.srv.StartExitSupervisor(context.Background())
	waitUntilAPI(t, 5*time.Second, "ticking", func() bool { return e.prober.count() >= 2 })

	done := make(chan struct{})
	go func() {
		e.srv.Shutdown()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(supervisorStopTimeout + 5*time.Second):
		t.Fatal("Shutdown did not return within deadline")
	}
	if e.srv.profiles.supervisor.Watching(id) {
		t.Fatal("still watching after Shutdown")
	}
	after := e.prober.count()
	time.Sleep(100 * time.Millisecond)
	if n := e.prober.count(); n != after {
		t.Fatalf("probes continued after Shutdown: %d -> %d", after, n)
	}
	// Restart after Shutdown is a no-op (no resurrected loops).
	e.srv.StartExitSupervisor(context.Background())
	time.Sleep(60 * time.Millisecond)
	if n := e.prober.count(); n != after {
		t.Fatalf("StartExitSupervisor after Shutdown must not tick: %d -> %d", after, n)
	}
}

func TestExitSupervisorConfirmAnchorClearsAndResumes(t *testing.T) {
	e := newSupervisedEnv(t)
	id := e.createProfile(t, "confirm", countryPolicy(30))
	e.launch(t, id)
	e.prober.set(false, obsJP)

	e.srv.StartExitSupervisor(context.Background())
	waitUntilAPI(t, 5*time.Second, "drift break", func() bool { return activeBreak(t, e.stateRoot, id) != nil })
	waitUntilAPI(t, 5*time.Second, "listener compiled to REJECT", func() bool {
		return compiledListenerProxy(e.stateRoot, id) == "REJECT"
	})
	waitUntilAPI(t, 5*time.Second, "watch dropped", func() bool { return !e.srv.profiles.supervisor.Watching(id) })
	if !e.srv.profiles.mgr.Locked(id) {
		t.Fatal("bridge must be locked while broken")
	}

	e.prober.set(false, obsUS)
	body, _ := json.Marshal(map[string]any{"anchor": map[string]any{"country_code": "US"}})
	rec := httptest.NewRecorder()
	e.srv.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/profiles/"+id+"/confirm-anchor", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("confirm-anchor: %d %s", rec.Code, rec.Body.String())
	}
	if activeBreak(t, e.stateRoot, id) != nil {
		t.Fatal("confirm-anchor must clear break")
	}
	if e.srv.profiles.mgr.Locked(id) {
		t.Fatal("confirm-anchor must unlock bridge")
	}

	waitUntilAPI(t, 5*time.Second, "supervision resumed", func() bool { return e.srv.profiles.supervisor.Watching(id) })
	before := e.prober.count()
	waitUntilAPI(t, 5*time.Second, "probing resumed", func() bool { return e.prober.count() >= before+2 })
	if cb := activeBreak(t, e.stateRoot, id); cb != nil {
		t.Fatalf("matching exit after confirm must not re-break: %+v", cb)
	}
	if !bytes.Contains([]byte(compiledListenerProxy(e.stateRoot, id)), []byte("PROF_")) {
		t.Fatalf("listener should be back on its chain, got %q", compiledListenerProxy(e.stateRoot, id))
	}
}

func TestExitSupervisorWakeUsesSameInstance(t *testing.T) {
	e := newSupervisedEnv(t)
	running := e.createProfile(t, "wake-running", countryPolicy(30))
	idle := e.createProfile(t, "wake-idle", countryPolicy(30))
	e.launch(t, running)
	e.prober.set(false, obsUS)

	e.srv.StartExitSupervisor(context.Background())
	sup := e.srv.profiles.supervisor

	e.srv.HandlePowerSuspend()
	if !e.srv.profiles.mgr.Locked(running) {
		t.Fatal("suspend must lock running bridge")
	}
	if e.srv.profiles.supervisor != sup {
		t.Fatal("suspend must not replace the running Supervisor")
	}
	before := e.prober.count()
	e.srv.HandlePowerWake()
	waitUntilAPI(t, 5*time.Second, "wake reverify unlock", func() bool { return !e.srv.profiles.mgr.Locked(running) })
	if e.srv.profiles.supervisor != sup {
		t.Fatal("wake must reuse the running Supervisor")
	}
	if e.prober.count() <= before {
		t.Fatal("wake reverify should have probed through the shared Supervisor's prober")
	}
	if cb := activeBreak(t, e.stateRoot, idle); cb != nil {
		t.Fatalf("wake must not probe/break profiles without a running browser: %+v", cb)
	}
}

func TestExitSupervisorWakeFailureBreaksAndStaysLocked(t *testing.T) {
	e := newSupervisedEnv(t)
	id := e.createProfile(t, "wake-fail", countryPolicy(-1))
	e.launch(t, id)
	e.prober.set(false, obsUnknown)

	e.srv.StartExitSupervisor(context.Background())
	e.srv.HandlePowerSuspend()
	e.srv.HandlePowerWake()

	waitUntilAPI(t, 5*time.Second, "wake_reverify_failed break", func() bool {
		cb := activeBreak(t, e.stateRoot, id)
		return cb != nil && cb.Violation == exitgate.ViolationWakeReverifyFailed
	})
	time.Sleep(50 * time.Millisecond)
	if !e.srv.profiles.mgr.Locked(id) {
		t.Fatal("failed wake reverify must keep bridge locked")
	}
}

func waitUntilAPI(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
