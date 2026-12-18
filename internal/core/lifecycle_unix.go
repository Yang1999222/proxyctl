//go:build !windows

package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func lockLifecycle(string) (func(), error) { return func() {}, nil }

func checkStart(path string) error {
	if rec, err := ReadPID(path); err == nil && processAlive(rec.PID) {
		return fmt.Errorf("mihomo 已在运行（pid %d）", rec.PID)
	}
	return nil
}

func recordChild(*PidRecord) error { return nil }

func childController(path string, _ int) Controller { return NewController(path) }

func childReady(int) bool { return true }

func startupTimeout(p Paths, _ *os.Process) error {
	return Stop(p.PidFile, p.Controller, p.HomeDir, p.Binary)
}

// Stop verifies identity before signaling.
func Stop(pidFile, controller, homeDir, binary string) error {
	rec, err := ReadPID(pidFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return errors.New("mihomo 未运行（无 pidfile）")
		}
		return err
	}
	if err := verifyProcess(rec, homeDir, binary); err != nil {
		return fmt.Errorf("拒绝 stop：%w（可能是残留 pidfile）", err)
	}
	ctrl := NewController(controller)
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	alive := Alive(ctx, ctrl)
	cancel()
	if !alive {
		return fmt.Errorf("拒绝 stop：pid %d 核对通过但控制接口无响应（可能是残留文件）", rec.PID)
	}

	proc, err := os.FindProcess(rec.PID)
	if err != nil {
		return err
	}
	_ = proc.Signal(syscall.SIGTERM)
	deadline := time.Now().Add(5 * time.Second)
	for processAlive(rec.PID) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if processAlive(rec.PID) {
		_ = proc.Kill()
	}
	_ = os.Remove(pidFile)
	if !isPipeControllerPath(controller) {
		_ = os.Remove(controller)
	}
	return nil
}

func verifyProcess(rec PidRecord, homeDir, binary string) error {
	if !processAlive(rec.PID) {
		return fmt.Errorf("pid %d 不存在", rec.PID)
	}
	cmdline, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", rec.PID))
	if err != nil {
		return err
	}
	args := strings.Split(string(cmdline), "\x00")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-d") || !strings.Contains(joined, homeDir) {
		return fmt.Errorf("pid %d cmdline 不含预期的 -d %s", rec.PID, homeDir)
	}
	exeLink, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", rec.PID))
	if err != nil {
		return err
	}
	want, _ := filepath.EvalSymlinks(binary)
	got := strings.TrimSuffix(exeLink, " (deleted)")
	if want != "" && got != want && filepath.Base(got) != "mihomo" && filepath.Base(got) != "clash-meta" {
		return fmt.Errorf("pid %d exe=%s 与预期 %s 不符", rec.PID, got, want)
	}
	return nil
}

func processAlive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return proc.Signal(syscall.Signal(0)) == nil
}

func recordAlive(rec PidRecord) bool { return processAlive(rec.PID) }
