package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"time"
	"unsafe"

	"github.com/Yang1999222/proxyctl/internal/store"
	"golang.org/x/sys/windows"
)

func lockLifecycle(path string) (func(), error) {
	lock, err := store.AcquireLock(path + ".lock")
	if err != nil {
		return nil, err
	}
	return func() { _ = lock.Release() }, nil
}

func openCore(pid int, access uint32) (windows.Handle, error) {
	if pid <= 0 || int(uint32(pid)) != pid {
		return 0, fmt.Errorf("无效 PID %d", pid)
	}
	return windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE|access, false, uint32(pid))
}

func creation(h windows.Handle) (uint64, error) {
	var start, exit, kernel, user windows.Filetime
	err := windows.GetProcessTimes(h, &start, &exit, &kernel, &user)
	return uint64(start.HighDateTime)<<32 | uint64(start.LowDateTime), err
}

func running(h windows.Handle) (bool, error) {
	state, err := windows.WaitForSingleObject(h, 0)
	return state == uint32(windows.WAIT_TIMEOUT), err
}

func recordChild(rec *PidRecord) error {
	h, err := openCore(rec.PID, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	rec.Created, err = creation(h)
	return err
}

// A legacy live PID blocks a new launch but never authorizes termination.
func matchesLive(rec PidRecord) (bool, error) {
	h, err := openCore(rec.PID, 0)
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(h)
	if ok, err := running(h); !ok || err != nil || rec.Created == 0 {
		return ok, err
	}
	start, err := creation(h)
	return start == rec.Created, err
}

func recordAlive(rec PidRecord) bool {
	ok, err := matchesLive(rec)
	return err == nil && ok
}

func processAlive(pid int) bool { return recordAlive(PidRecord{PID: pid}) }
func childReady(pid int) bool   { return processAlive(pid) }

func checkStart(path string) error {
	rec, err := ReadPID(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	ok, err := matchesLive(rec)
	if err != nil {
		return err
	}
	if ok {
		return fmt.Errorf("mihomo 已在运行或旧记录仍被占用（pid %d）", rec.PID)
	}
	return os.Remove(path)
}

// Only clean up the child we launched, using its original handle.
func startupTimeout(p Paths, child *os.Process) error {
	if err := child.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	if _, err := child.Wait(); err != nil {
		return err
	}
	return os.Remove(p.PidFile)
}

type ownedPipe struct {
	Controller
	pid int
}

func childController(path string, pid int) Controller {
	return ownedPipe{NewController(path), pid}
}

var pipeServerPID = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetNamedPipeServerProcessId")

// Check the actual pipe on which the HTTP health request will be sent.
func (c ownedPipe) Dial(ctx context.Context) (net.Conn, error) {
	conn, err := c.Controller.Dial(ctx)
	if err != nil {
		return nil, err
	}
	file, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		conn.Close()
		return nil, errors.New("无法获取管道句柄")
	}
	var owner uint32
	res, _, callErr := pipeServerPID.Call(file.Fd(), uintptr(unsafe.Pointer(&owner)))
	if res == 0 || int(owner) != c.pid {
		conn.Close()
		if res == 0 {
			return nil, callErr
		}
		return nil, fmt.Errorf("控制管道属于其他进程 %d", owner)
	}
	return conn, nil
}

func samePath(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// Stop holds one handle from validation through termination, even on PID reuse.
func Stop(pidFile, controller, homeDir, binary string) error {
	unlock, err := lockLifecycle(pidFile)
	if err != nil {
		return err
	}
	defer unlock()
	rec, err := ReadPID(pidFile)
	if err != nil {
		return fmt.Errorf("拒绝 stop：%w", err)
	}
	h, err := openCore(rec.PID, windows.PROCESS_TERMINATE)
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			err = errors.Join(err, os.Remove(pidFile))
		}
		return fmt.Errorf("拒绝 stop：%w", err)
	}
	defer windows.CloseHandle(h)
	start, err := creation(h)
	if err != nil || rec.Created == 0 || start != rec.Created {
		return errors.New("拒绝 stop：进程创建时间不匹配或记录过旧")
	}
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return fmt.Errorf("拒绝 stop：%w", err)
	}
	image := windows.UTF16ToString(buf[:n])
	if !samePath(rec.HomeDir, homeDir) || !samePath(image, rec.Exe) || !samePath(image, binary) {
		return errors.New("拒绝 stop：核心路径或运行目录不匹配")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if !Alive(ctx, childController(controller, rec.PID)) {
		return errors.New("拒绝 stop：控制管道无响应或所属进程不匹配")
	}
	if err := windows.TerminateProcess(h, 1); err != nil {
		return err
	}
	state, err := windows.WaitForSingleObject(h, 5000)
	if err != nil {
		return err
	}
	if state != windows.WAIT_OBJECT_0 {
		return errors.New("等待 mihomo 退出超时")
	}
	return os.Remove(pidFile)
}
