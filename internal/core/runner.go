// Package core launches and supervises the Mihomo binary as a detached child.
//
// GPL boundary: only exec a pinned mihomo binary — never import metacubex.
package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/fssec"
	"github.com/Yang1999222/proxyctl/internal/store"
)

// Paths groups on-disk locations needed to run the core.
type Paths struct {
	Binary     string
	HomeDir    string // mihomo -d
	Config     string // absolute config.yaml
	PidFile    string
	LogFile    string
	Controller string
}

// PidRecord is persisted to core.pid.
type PidRecord struct {
	Created   uint64    `json:"windows_creation_time,omitempty"`
	PID       int       `json:"pid"`
	StartedAt time.Time `json:"started_at"`
	Exe       string    `json:"exe"`
	HomeDir   string    `json:"home_dir"`
}

// CoreSource names the ResolveBinary candidate that selected the core.
type CoreSource string

const (
	SourceExplicit   CoreSource = "--core"
	SourceEnv        CoreSource = "PROXYCTL_CORE"
	SourceInstallDir CoreSource = "install-dir"
	SourceDataDir    CoreSource = "data-dir"
	SourcePATH       CoreSource = "PATH"
)

// ResolvedCore is a resolved core path plus where it was found.
type ResolvedCore struct {
	Path   string
	Source CoreSource
	// DataBin is the per-user data/bin location ResolveCore was given.
	DataBin string
}

// ResolveBinary finds mihomo. Order: explicit, PROXYCTL_CORE, Windows private core, data/bin, PATH.
func ResolveBinary(explicit, dataBinDefault string) (string, error) {
	r, err := ResolveCore(explicit, dataBinDefault)
	return r.Path, err
}

// ResolveCore is ResolveBinary that also reports the candidate source.
func ResolveCore(explicit, dataBinDefault string) (ResolvedCore, error) {
	type candidate struct {
		path   string
		source CoreSource
	}
	candidates := []candidate{}
	if explicit != "" {
		candidates = append(candidates, candidate{explicit, SourceExplicit})
	}
	if p := os.Getenv("PROXYCTL_CORE"); p != "" {
		candidates = append(candidates, candidate{p, SourceEnv})
	}
	if p := installDirCore(); p != "" {
		candidates = append(candidates, candidate{p, SourceInstallDir})
	}
	if dataBinDefault != "" {
		candidates = append(candidates, candidate{dataBinDefault, SourceDataDir})
	}
	for _, c := range candidates {
		if st, err := os.Stat(c.path); err == nil && !st.IsDir() {
			return ResolvedCore{Path: c.path, Source: c.source, DataBin: dataBinDefault}, nil
		}
	}
	if p, err := exec.LookPath("mihomo"); err == nil {
		return ResolvedCore{Path: p, Source: SourcePATH, DataBin: dataBinDefault}, nil
	}
	if p, err := exec.LookPath("clash-meta"); err == nil {
		return ResolvedCore{Path: p, Source: SourcePATH, DataBin: dataBinDefault}, nil
	}
	if runtime.GOOS == "windows" {
		return ResolvedCore{}, errors.New("未找到 Mihomo，请重新运行安装向导并勾选下载核心")
	}
	return ResolvedCore{}, errors.New("未找到 mihomo：请设置 PROXYCTL_CORE，或放到 ~/.local/share/proxyctl/bin/mihomo")
}

// installDirCore is the bundled Windows core next to proxyctl.exe ("" elsewhere).
func installDirCore() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(exe), "core", "mihomo.exe")
}

// TestConfig re-checks the core.lock SHA-256, then runs mihomo -t.
// Apply and hot reload go through this gate so a replaced binary is never executed.
func TestConfig(bin, home, config string) error {
	if err := verifyCoreSHA256(bin); err != nil {
		return err
	}
	cmd := exec.Command(bin, "-t", "-d", home, "-f", config)
	cmd.SysProcAttr = probeProcessAttributes()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("mihomo 配置预检失败：%w\n%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// verifyCoreSHA256 never executes the selected core. A missing lock or hash
// mismatch fails closed. PATH lookup in ResolveCore is unchanged.
func verifyCoreSHA256(bin string) error {
	lockPath, err := FindLockPath()
	if err != nil {
		return err
	}
	lock, err := LoadLock(lockPath)
	if err != nil {
		return err
	}
	err = VerifyDigest(bin, lock)
	if err == nil {
		return nil
	}
	if !errors.Is(err, ErrCoreMismatch) {
		return err
	}
	if r, rerr := ResolveCore("", ""); rerr == nil && sameCorePath(r.Path, bin) {
		return explainMismatch(r, lock, err)
	}
	return err
}

func sameCorePath(a, b string) bool {
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA != nil {
		aa = a
	}
	if errB != nil {
		bb = b
	}
	aa, bb = filepath.Clean(aa), filepath.Clean(bb)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(aa, bb)
	}
	return aa == bb
}

// Start detaches mihomo and writes a pidfile.
func Start(p Paths) error {
	if p.Binary == "" || p.Config == "" || p.PidFile == "" || p.HomeDir == "" {
		return errors.New("Start: incomplete paths")
	}
	if _, err := os.Stat(p.Config); err != nil {
		return fmt.Errorf("缺少运行时配置：%w（请先 apply）", err)
	}
	unlock, err := lockLifecycle(p.PidFile)
	if err != nil {
		return err
	}
	defer unlock()
	if err := checkStart(p.PidFile); err != nil {
		return err
	}
	if !isPipeControllerPath(p.Controller) {
		_ = os.Remove(p.Controller)
	}

	if err := fssec.EnsurePrivateDir(filepath.Dir(p.LogFile)); err != nil {
		return err
	}
	logF, err := os.OpenFile(p.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_ = fssec.EnsurePrivateFile(p.LogFile)
	defer logF.Close()

	cmd := exec.Command(p.Binary, "-d", p.HomeDir, "-f", p.Config)
	cmd.Stdout = logF
	cmd.Stderr = logF
	cmd.SysProcAttr = coreProcessAttributes()
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 mihomo 失败：%w", err)
	}
	exe, _ := filepath.EvalSymlinks(p.Binary)
	rec := PidRecord{
		PID:       cmd.Process.Pid,
		StartedAt: time.Now().UTC(),
		Exe:       exe,
		HomeDir:   p.HomeDir,
	}
	defer cmd.Process.Release()
	if err := recordChild(&rec); err != nil {
		_ = cmd.Process.Kill()
		return err
	}
	if err := WritePID(p.PidFile, rec); err != nil {
		_ = cmd.Process.Kill()
		return err
	}

	ctrl := childController(p.Controller, rec.PID)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		ok := Alive(ctx, ctrl)
		cancel()
		if ok && childReady(rec.PID) {
			if !isPipeControllerPath(p.Controller) {
				_ = os.Chmod(p.Controller, 0o600)
			}
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err := startupTimeout(p, cmd.Process); err != nil {
		return fmt.Errorf("mihomo 控制接口超时，清理失败：%w", err)
	}
	return errors.New("mihomo 控制接口 5s 内未就绪")
}

// Status describes controller health without requiring a trusted pidfile.
type Status struct {
	ControllerAlive bool   `json:"controller_alive"`
	Version         string `json:"version,omitempty"`
	PID             int    `json:"pid,omitempty"`
	Message         string `json:"message"`
}

// Inspect prefers the controller socket.
func Inspect(pidFile string, c Controller) Status {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if Alive(ctx, c) {
		ver, _ := Version(ctx, c)
		st := Status{ControllerAlive: true, Version: ver, Message: "mihomo 控制接口就绪"}
		if rec, err := ReadPID(pidFile); err == nil && recordAlive(rec) {
			st.PID = rec.PID
		}
		return st
	}
	if rec, err := ReadPID(pidFile); err == nil && recordAlive(rec) {
		return Status{PID: rec.PID, Message: "pidfile 显示进程在跑，但控制接口未就绪"}
	}
	return Status{Message: "mihomo 未运行"}
}

func WritePID(path string, rec PidRecord) error {
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteBytes(path, append(b, '\n'))
}

func ReadPID(path string) (PidRecord, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return PidRecord{}, err
	}
	var rec PidRecord
	if err := json.Unmarshal(b, &rec); err != nil {
		return PidRecord{}, fmt.Errorf("pidfile 无效：%w", err)
	}
	if rec.PID <= 0 {
		return PidRecord{}, errors.New("pidfile 无效")
	}
	return rec, nil
}
