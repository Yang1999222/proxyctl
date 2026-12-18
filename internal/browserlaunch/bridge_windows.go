//go:build windows

package browserlaunch

import (
	"fmt"
	"net"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	afInet                = 2
	tcpTableOwnerPIDAll   = 5
	errInsufficientBuffer = 122
	processSetQuota       = 0x0100
)

var (
	modKernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procIsProcessInJob      = modKernel32.NewProc("IsProcessInJob")
	modIPHlpAPI             = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetExtendedTcpTable = modIPHlpAPI.NewProc("GetExtendedTcpTable")
)

type processGuard struct {
	mu      sync.Mutex
	job     windows.Handle
	rootPID uint32
	closed  bool
}

func newProcessGuard() (*processGuard, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("创建 Windows Job Object 失败：%w", err)
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(job)
		return nil, fmt.Errorf("配置 Windows Job Object 失败：%w", err)
	}
	return &processGuard{job: job}, nil
}

func (g *processGuard) Attach(pid int) error {
	if pid <= 0 || int(uint32(pid)) != pid {
		return fmt.Errorf("无效的浏览器 PID：%d", pid)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed || g.job == 0 {
		return fmt.Errorf("Job Object 已关闭")
	}
	h, err := windows.OpenProcess(processSetQuota|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("打开浏览器进程句柄失败：%w", err)
	}
	defer windows.CloseHandle(h)

	if err := windows.AssignProcessToJobObject(g.job, h); err != nil {
		return fmt.Errorf("绑定浏览器进程到 Job Object 失败：%w", err)
	}
	g.rootPID = uint32(pid)
	return nil
}

func (g *processGuard) VerifyConn(conn net.Conn) bool {
	clientPort, serverPort, ok := isIPv4LoopbackConn(conn)
	if !ok {
		return false
	}
	pid, found := lookupTCPv4OwnerPID(clientPort, serverPort)
	if !found || pid == 0 {
		return false
	}

	g.mu.Lock()
	closed := g.closed
	rootPID := g.rootPID
	job := g.job
	g.mu.Unlock()

	if closed || rootPID == 0 {
		return false
	}
	if pid == rootPID {
		return true
	}
	if job == 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)

	inJob, err := isProcessInJob(h, job)
	return err == nil && inJob
}

func (g *processGuard) Close() error {
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		return nil
	}
	g.closed = true
	job := g.job
	g.job = 0
	g.mu.Unlock()
	if job != 0 {
		return windows.CloseHandle(job)
	}
	return nil
}

func isProcessInJob(proc, job windows.Handle) (bool, error) {
	var result int32
	r1, _, e1 := procIsProcessInJob.Call(
		uintptr(proc),
		uintptr(job),
		uintptr(unsafe.Pointer(&result)),
	)
	if r1 == 0 {
		return false, e1
	}
	return result != 0, nil
}

func lookupTCPv4OwnerPID(clientPort, serverPort uint16) (uint32, bool) {
	var size uint32
	r1, _, _ := procGetExtendedTcpTable.Call(
		0,
		uintptr(unsafe.Pointer(&size)),
		0,
		afInet,
		tcpTableOwnerPIDAll,
		0,
	)
	if r1 != errInsufficientBuffer && r1 != 0 {
		return 0, false
	}
	if size == 0 {
		size = 4096
	}

	for attempt := 0; attempt < 4; attempt++ {
		allocSize := int(size) + 4096
		buf := make([]byte, allocSize)
		reqSize := uint32(len(buf))
		r1, _, _ = procGetExtendedTcpTable.Call(
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(unsafe.Pointer(&reqSize)),
			0,
			afInet,
			tcpTableOwnerPIDAll,
			0,
		)
		if r1 == 0 {
			limit := len(buf)
			if int(reqSize) > 0 && int(reqSize) < limit {
				limit = int(reqSize)
			}
			return parseTCPv4OwnerPID(buf[:limit], clientPort, serverPort)
		}
		if r1 == errInsufficientBuffer {
			if reqSize > size {
				size = reqSize
			} else {
				size += 4096
			}
			continue
		}
		return 0, false
	}
	return 0, false
}
