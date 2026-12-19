package browserlaunch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

var (
	// ErrProfileRunning is returned when an operation requires the profile browser to be stopped.
	ErrProfileRunning = errors.New("隔离浏览器正在运行，请先停止")
	// ErrAlreadyRunning is returned when launching a profile whose browser is already active.
	ErrAlreadyRunning = errors.New("该隔离浏览器已在运行中")

	// stopWaitTimeout bounds how long Stop/StopAll waits for a child process to exit after Kill/Close.
	stopWaitTimeout = 5 * time.Second
)

// AcceptanceRemoteDebugFlag lets the real-node acceptance harness drive the launched browser
// over CDP. Chromium binds it to 127.0.0.1 on a random port and records the port in
// <user-data-dir>\DevToolsActivePort. Production launches must never carry it.
const AcceptanceRemoteDebugFlag = "--remote-debugging-port=0"

// RuntimeStatus describes the live runtime state of one isolated browser profile.
type RuntimeStatus struct {
	ProfileID  string     `json:"profile_id"`
	Running    bool       `json:"running"`
	PID        int        `json:"pid,omitempty"`
	Browser    string     `json:"browser,omitempty"`
	BridgeAddr string     `json:"bridge_addr,omitempty"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	LastError  string     `json:"last_error,omitempty"`
}

type runningBrowser struct {
	profileID   string
	browserKind string
	cmd         *exec.Cmd
	pid         int
	bridge      *Bridge
	guard       *processGuard
	startedAt   time.Time
	exited      chan struct{}
	stopping    atomic.Bool
}

// Manager tracks running isolated browser processes and their ephemeral auth bridges.
type Manager struct {
	mu         sync.Mutex
	instances  map[string]*runningBrowser
	launching  map[string]bool
	lastErrors map[string]string

	remoteDebug atomic.Bool
}

// EnableAcceptanceRemoteDebugging makes later launches add AcceptanceRemoteDebugFlag.
// Only the dev-only `serve` command calls it, and only under the acceptance env switch.
func (m *Manager) EnableAcceptanceRemoteDebugging() {
	m.remoteDebug.Store(true)
}

// AcceptanceRemoteDebugging reports whether EnableAcceptanceRemoteDebugging was called.
func (m *Manager) AcceptanceRemoteDebugging() bool {
	return m.remoteDebug.Load()
}

func (m *Manager) launchArgs(profile store.BrowserProfile, browserDir, bridgeAddr string) []string {
	args := BuildLaunchArgs(profile, browserDir, bridgeAddr)
	if m.remoteDebug.Load() {
		args = append(args, AcceptanceRemoteDebugFlag)
	}
	return args
}

// NewManager creates an empty browser process manager.
func NewManager() *Manager {
	return &Manager{
		instances:  make(map[string]*runningBrowser),
		launching:  make(map[string]bool),
		lastErrors: make(map[string]string),
	}
}

// Launch starts an isolated Chromium/Edge instance bound to profile's local proxy
// via an ephemeral PID-verified loopback bridge.
func (m *Manager) Launch(profile store.BrowserProfile, browserDir string) (RuntimeStatus, error) {
	if !store.ValidProfileID(profile.ID) {
		return RuntimeStatus{}, fmt.Errorf("无效的环境 ID：%q", profile.ID)
	}
	if profile.Port < store.MinProfilePort || profile.Port > store.MaxProfilePort {
		return RuntimeStatus{}, fmt.Errorf("无效的环境端口：%d", profile.Port)
	}
	if strings.TrimSpace(profile.Auth.Username) == "" || strings.TrimSpace(profile.Auth.Password) == "" {
		return RuntimeStatus{}, errors.New("环境缺少有效的代理认证凭据")
	}

	m.mu.Lock()
	if _, exists := m.instances[profile.ID]; exists || m.launching[profile.ID] {
		m.mu.Unlock()
		return RuntimeStatus{}, ErrAlreadyRunning
	}
	m.launching[profile.ID] = true
	delete(m.lastErrors, profile.ID)
	m.mu.Unlock()

	committed := false
	defer func() {
		if !committed {
			m.mu.Lock()
			delete(m.launching, profile.ID)
			m.mu.Unlock()
		}
	}()

	bin, err := ResolveBrowser(profile.Browser)
	if err != nil {
		m.setLastError(profile.ID, err.Error())
		return RuntimeStatus{}, err
	}
	if err := PrepareBrowserDir(browserDir, profile.Fingerprint); err != nil {
		m.setLastError(profile.ID, err.Error())
		return RuntimeStatus{}, err
	}

	upstream := fmt.Sprintf("127.0.0.1:%d", profile.Port)
	bridge, err := NewBridge(upstream, profile.Auth.Username, profile.Auth.Password)
	if err != nil {
		m.setLastError(profile.ID, err.Error())
		return RuntimeStatus{}, err
	}

	guard, err := newProcessGuard()
	if err != nil {
		_ = bridge.Close()
		m.setLastError(profile.ID, err.Error())
		return RuntimeStatus{}, err
	}

	args := m.launchArgs(profile, browserDir, bridge.Addr())
	// The self-check page is diagnostic only; launch proceeds without it if minting fails.
	if token, err := bridge.IssueSelfCheckToken(profile.ID, 0); err == nil {
		args = append(args, SelfCheckURL(token))
	}
	cmd := exec.Command(bin.Path, args...)
	if tz := strings.TrimSpace(profile.Fingerprint.Timezone); tz != "" {
		cmd.Env = withEnvVar(os.Environ(), "TZ", tz)
	}

	if err := cmd.Start(); err != nil {
		_ = guard.Close()
		_ = bridge.Close()
		msg := fmt.Sprintf("启动浏览器失败：%v", err)
		m.setLastError(profile.ID, msg)
		return RuntimeStatus{}, errors.New(msg)
	}

	pid := cmd.Process.Pid
	if err := guard.Attach(pid); err != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		_ = guard.Close()
		_ = bridge.Close()
		m.setLastError(profile.ID, err.Error())
		return RuntimeStatus{}, err
	}

	bridge.SetVerifier(guard.VerifyConn)

	now := time.Now().UTC()
	inst := &runningBrowser{
		profileID:   profile.ID,
		browserKind: bin.Kind,
		cmd:         cmd,
		pid:         pid,
		bridge:      bridge,
		guard:       guard,
		startedAt:   now,
		exited:      make(chan struct{}),
	}

	m.mu.Lock()
	delete(m.launching, profile.ID)
	m.instances[profile.ID] = inst
	committed = true
	m.mu.Unlock()

	go m.reap(inst)

	startedCopy := now
	return RuntimeStatus{
		ProfileID:  profile.ID,
		Running:    true,
		PID:        pid,
		Browser:    bin.Kind,
		BridgeAddr: bridge.Addr(),
		StartedAt:  &startedCopy,
	}, nil
}

func (m *Manager) reap(inst *runningBrowser) {
	waitErr := inst.cmd.Wait()
	_ = inst.bridge.Close()
	_ = inst.guard.Close()

	m.mu.Lock()
	if cur, ok := m.instances[inst.profileID]; ok && cur == inst {
		delete(m.instances, inst.profileID)
		if waitErr != nil && !inst.stopping.Load() {
			m.lastErrors[inst.profileID] = waitErr.Error()
		}
	}
	m.mu.Unlock()

	close(inst.exited)
}

// Stop terminates a running browser instance and closes its ephemeral bridge and guard.
// Calling Stop on a profile that is not running is a safe no-op.
func (m *Manager) Stop(profileID string) (RuntimeStatus, error) {
	if !store.ValidProfileID(profileID) {
		return RuntimeStatus{}, fmt.Errorf("无效的环境 ID：%q", profileID)
	}

	m.mu.Lock()
	inst, ok := m.instances[profileID]
	m.mu.Unlock()
	if !ok {
		return RuntimeStatus{
			ProfileID: profileID,
			Running:   false,
		}, nil
	}

	inst.stopping.Store(true)
	if inst.bridge != nil {
		_ = inst.bridge.Close()
	}
	if inst.guard != nil {
		_ = inst.guard.Close()
	}
	if inst.cmd != nil && inst.cmd.Process != nil {
		_ = inst.cmd.Process.Kill()
	}

	select {
	case <-inst.exited:
	case <-time.After(stopWaitTimeout):
	}

	return RuntimeStatus{
		ProfileID: profileID,
		Running:   false,
		Browser:   inst.browserKind,
	}, nil
}

// Lock fail-closes the profile bridge (503 + drop tunnels) without killing the browser.
// Returns false when no running instance exists for profileID.
func (m *Manager) Lock(profileID, reason string) bool {
	m.mu.Lock()
	inst, ok := m.instances[profileID]
	m.mu.Unlock()
	if !ok || inst == nil || inst.bridge == nil {
		return false
	}
	inst.bridge.Lock(reason)
	return true
}

// Unlock reopens a previously locked bridge. No-op if not running.
func (m *Manager) Unlock(profileID string) bool {
	m.mu.Lock()
	inst, ok := m.instances[profileID]
	m.mu.Unlock()
	if !ok || inst == nil || inst.bridge == nil {
		return false
	}
	inst.bridge.Unlock()
	return true
}

// Locked reports whether profileID has a running bridge that is currently locked.
func (m *Manager) Locked(profileID string) bool {
	m.mu.Lock()
	inst, ok := m.instances[profileID]
	m.mu.Unlock()
	return ok && inst != nil && inst.bridge.Locked()
}

// LockAll locks every running bridge (e.g. system suspend). Browsers stay alive.
func (m *Manager) LockAll(reason string) {
	m.mu.Lock()
	bridges := make([]*Bridge, 0, len(m.instances))
	for _, inst := range m.instances {
		if inst != nil && inst.bridge != nil {
			bridges = append(bridges, inst.bridge)
		}
	}
	m.mu.Unlock()
	for _, b := range bridges {
		b.Lock(reason)
	}
}

// OnCircuitBreak locks the bridge; when closeBrowser is true it also Stop()s the process.
func (m *Manager) OnCircuitBreak(profileID, reason string, closeBrowser bool) {
	_ = m.Lock(profileID, reason)
	if closeBrowser {
		_, _ = m.Stop(profileID)
	}
}

// StopAll stops every active browser instance managed by m concurrently within stopWaitTimeout.
func (m *Manager) StopAll() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.instances))
	for id := range m.instances {
		ids = append(ids, id)
	}
	m.mu.Unlock()

	var wg sync.WaitGroup
	wg.Add(len(ids))
	for _, id := range ids {
		id := id
		go func() {
			defer wg.Done()
			_, _ = m.Stop(id)
		}()
	}
	wg.Wait()
}

// IsRunning reports whether profileID currently has a running or launching browser.
func (m *Manager) IsRunning(profileID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.instances[profileID]
	return ok || m.launching[profileID]
}

// Status returns the current RuntimeStatus snapshot for profileID.
func (m *Manager) Status(profileID string) RuntimeStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	if inst, ok := m.instances[profileID]; ok {
		started := inst.startedAt
		return RuntimeStatus{
			ProfileID:  profileID,
			Running:    true,
			PID:        inst.pid,
			Browser:    inst.browserKind,
			BridgeAddr: inst.bridge.Addr(),
			StartedAt:  &started,
		}
	}
	return RuntimeStatus{
		ProfileID: profileID,
		Running:   false,
		LastError: m.lastErrors[profileID],
	}
}

// LastSelfCheck returns the page self-check reported by the current browser run of
// profileID, or nil when the profile is not running, is stopping, or has not reported.
func (m *Manager) LastSelfCheck(profileID string) *SelfCheckReport {
	m.mu.Lock()
	inst, ok := m.instances[profileID]
	m.mu.Unlock()
	if !ok || inst == nil || inst.bridge == nil || inst.stopping.Load() {
		return nil
	}
	rep := inst.bridge.LastSelfCheckReport()
	if rep == nil || rep.ProfileID != profileID {
		return nil
	}
	return rep
}

// Statuses returns a snapshot map of all active or errored profiles.
func (m *Manager) Statuses() map[string]RuntimeStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]RuntimeStatus, len(m.instances)+len(m.lastErrors))
	for id, msg := range m.lastErrors {
		out[id] = RuntimeStatus{
			ProfileID: id,
			Running:   false,
			LastError: msg,
		}
	}
	for id, inst := range m.instances {
		started := inst.startedAt
		out[id] = RuntimeStatus{
			ProfileID:  id,
			Running:    true,
			PID:        inst.pid,
			Browser:    inst.browserKind,
			BridgeAddr: inst.bridge.Addr(),
			StartedAt:  &started,
		}
	}
	return out
}

// ResetProfileData deletes the isolated browser user-data directory under profileDir.
// It refuses invalid profile IDs (path traversal guard) and running profiles.
func (m *Manager) ResetProfileData(profileID, profileDir string) error {
	if !store.ValidProfileID(profileID) {
		return fmt.Errorf("无效的环境 ID：%q", profileID)
	}
	cleanProfileDir := filepath.Clean(strings.TrimSpace(profileDir))
	if cleanProfileDir == "" || cleanProfileDir == "." || filepath.Base(cleanProfileDir) != profileID {
		return fmt.Errorf("环境目录路径校验失败：%q", profileDir)
	}

	m.mu.Lock()
	if _, running := m.instances[profileID]; running || m.launching[profileID] {
		m.mu.Unlock()
		return ErrProfileRunning
	}
	delete(m.lastErrors, profileID)
	m.mu.Unlock()

	browserDir := filepath.Join(cleanProfileDir, "browser")
	if err := os.RemoveAll(browserDir); err != nil {
		return fmt.Errorf("清理浏览器数据目录失败：%w", err)
	}
	return nil
}

func (m *Manager) setLastError(profileID, msg string) {
	m.mu.Lock()
	m.lastErrors[profileID] = msg
	m.mu.Unlock()
}

func withEnvVar(base []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(base)+1)
	for _, kv := range base {
		if runtime.GOOS == "windows" {
			if len(kv) >= len(prefix) && strings.EqualFold(kv[:len(prefix)], prefix) {
				continue
			}
		} else {
			if strings.HasPrefix(kv, prefix) {
				continue
			}
		}
		out = append(out, kv)
	}
	return append(out, prefix+value)
}
