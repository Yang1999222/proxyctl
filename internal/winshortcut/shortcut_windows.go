//go:build windows

package winshortcut

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	clsctxInprocServer      = 0x1
	coinitApartmentThreaded = 0x2
	sFalse                  = 1
	rpcEChangedMode         = 0x80010106
	slgpRawPath             = 0x4
	stgmRead                = 0
)

var (
	clsidShellLink  = windows.GUID{Data1: 0x00021401, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIShellLinkW  = windows.GUID{Data1: 0x000214F9, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIPersistFile = windows.GUID{Data1: 0x0000010B, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}

	ole32                = windows.NewLazySystemDLL("ole32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
)

type iUnknownVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
}

type shellLinkVtbl struct {
	QueryInterface      uintptr
	AddRef              uintptr
	Release             uintptr
	GetPath             uintptr
	GetIDList           uintptr
	SetIDList           uintptr
	GetDescription      uintptr
	SetDescription      uintptr
	GetWorkingDirectory uintptr
	SetWorkingDirectory uintptr
	GetArguments        uintptr
	SetArguments        uintptr
	GetHotkey           uintptr
	SetHotkey           uintptr
	GetShowCmd          uintptr
	SetShowCmd          uintptr
	GetIconLocation     uintptr
	SetIconLocation     uintptr
	SetRelativePath     uintptr
	Resolve             uintptr
	SetPath             uintptr
}

type persistFileVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
	GetClassID     uintptr
	IsDirty        uintptr
	Load           uintptr
	Save           uintptr
	SaveCompleted  uintptr
	GetCurFile     uintptr
}

type comObj struct {
	vtbl unsafe.Pointer
}

func hrFailed(hr uintptr) bool { return int32(hr) < 0 }

func withCOM(fn func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	switch hr {
	case 0, sFalse:
		defer procCoUninitialize.Call()
	case rpcEChangedMode:
		// Thread already initialized with a different model; still usable.
	default:
		if hrFailed(hr) {
			return fmt.Errorf("无法初始化 COM: 0x%x", hr)
		}
	}
	return fn()
}

func release(obj *comObj) {
	if obj == nil {
		return
	}
	vtbl := (*iUnknownVtbl)(obj.vtbl)
	syscall.SyscallN(vtbl.Release, uintptr(unsafe.Pointer(obj)))
}

func queryInterface(obj *comObj, iid *windows.GUID) (*comObj, error) {
	vtbl := (*iUnknownVtbl)(obj.vtbl)
	var out *comObj
	hr, _, _ := syscall.SyscallN(vtbl.QueryInterface, uintptr(unsafe.Pointer(obj)), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if hrFailed(hr) || out == nil {
		return nil, fmt.Errorf("COM QueryInterface 失败: 0x%x", hr)
	}
	return out, nil
}

func createShellLink() (*comObj, error) {
	var unk *comObj
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIShellLinkW)),
		uintptr(unsafe.Pointer(&unk)),
	)
	if hrFailed(hr) || unk == nil {
		return nil, fmt.Errorf("无法创建快捷方式对象: 0x%x", hr)
	}
	return unk, nil
}

func utf16Ptr(s string) (*uint16, error) {
	return windows.UTF16PtrFromString(s)
}

func writeLink(path, target, workDir string) error {
	return withCOM(func() error {
		link, err := createShellLink()
		if err != nil {
			return err
		}
		defer release(link)
		vtbl := (*shellLinkVtbl)(link.vtbl)
		targetPtr, err := utf16Ptr(target)
		if err != nil {
			return err
		}
		hr, _, _ := syscall.SyscallN(vtbl.SetPath, uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(targetPtr)))
		if hrFailed(hr) {
			return fmt.Errorf("无法设置快捷方式目标: 0x%x", hr)
		}
		workPtr, err := utf16Ptr(workDir)
		if err != nil {
			return err
		}
		hr, _, _ = syscall.SyscallN(vtbl.SetWorkingDirectory, uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(workPtr)))
		if hrFailed(hr) {
			return fmt.Errorf("无法设置快捷方式工作目录: 0x%x", hr)
		}
		desc, err := utf16Ptr("proxyctl")
		if err != nil {
			return err
		}
		_, _, _ = syscall.SyscallN(vtbl.SetDescription, uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(desc)))
		persist, err := queryInterface(link, &iidIPersistFile)
		if err != nil {
			return err
		}
		defer release(persist)
		pvtbl := (*persistFileVtbl)(persist.vtbl)
		pathPtr, err := utf16Ptr(path)
		if err != nil {
			return err
		}
		hr, _, _ = syscall.SyscallN(pvtbl.Save, uintptr(unsafe.Pointer(persist)), uintptr(unsafe.Pointer(pathPtr)), 1)
		if hrFailed(hr) {
			return fmt.Errorf("无法保存快捷方式: 0x%x", hr)
		}
		return nil
	})
}

func readLinkTarget(path string) (string, error) {
	var target string
	err := withCOM(func() error {
		link, err := createShellLink()
		if err != nil {
			return err
		}
		defer release(link)
		persist, err := queryInterface(link, &iidIPersistFile)
		if err != nil {
			return err
		}
		defer release(persist)
		pvtbl := (*persistFileVtbl)(persist.vtbl)
		pathPtr, err := utf16Ptr(path)
		if err != nil {
			return err
		}
		hr, _, _ := syscall.SyscallN(pvtbl.Load, uintptr(unsafe.Pointer(persist)), uintptr(unsafe.Pointer(pathPtr)), stgmRead)
		if hrFailed(hr) {
			return fmt.Errorf("无法读取快捷方式: 0x%x", hr)
		}
		vtbl := (*shellLinkVtbl)(link.vtbl)
		buf := make([]uint16, windows.MAX_LONG_PATH)
		hr, _, _ = syscall.SyscallN(
			vtbl.GetPath,
			uintptr(unsafe.Pointer(link)),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
			0,
			slgpRawPath,
		)
		if hrFailed(hr) {
			return fmt.Errorf("无法解析快捷方式目标: 0x%x", hr)
		}
		target = windows.UTF16ToString(buf)
		if target == "" {
			_, _, _ = syscall.SyscallN(vtbl.Resolve, uintptr(unsafe.Pointer(link)), 0, 1)
			hr, _, _ = syscall.SyscallN(
				vtbl.GetPath,
				uintptr(unsafe.Pointer(link)),
				uintptr(unsafe.Pointer(&buf[0])),
				uintptr(len(buf)),
				0,
				0,
			)
			if !hrFailed(hr) {
				target = windows.UTF16ToString(buf)
			}
		}
		if target != "" {
			target = canonPath(target)
		}
		return nil
	})
	return target, err
}

func expandLongPath(p string) string {
	ptr, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return ""
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetLongPathName(ptr, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || int(n) >= len(buf) {
		return ""
	}
	return filepath.Clean(windows.UTF16ToString(buf[:n]))
}

func inspectAt(link, exe string) (Status, error) {
	st := Status{Windows: true}
	_, err := os.Lstat(link)
	if os.IsNotExist(err) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	st.Present = true
	target, err := readLinkTarget(link)
	if err != nil || target == "" {
		st.Conflict = true
		return st, nil
	}
	if samePath(target, exe) {
		st.Owned = true
		return st, nil
	}
	st.Conflict = true
	return st, nil
}

func Inspect() (Status, error) {
	exe, err := currentExe()
	if err != nil {
		return Status{Windows: true}, err
	}
	link, err := linkPath()
	if err != nil {
		return Status{Windows: true}, err
	}
	return inspectAt(link, exe)
}

func Ensure() (Status, error) {
	exe, err := currentExe()
	if err != nil {
		return Status{Windows: true}, err
	}
	link, err := linkPath()
	if err != nil {
		return Status{Windows: true}, err
	}
	st, err := inspectAt(link, exe)
	if err != nil {
		return st, err
	}
	if st.Conflict {
		return st, ErrConflict
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return st, err
	}
	if err := writeLink(link, exe, filepath.Dir(exe)); err != nil {
		return st, err
	}
	got, err := readLinkTarget(link)
	if err != nil || !samePath(got, exe) {
		_ = os.Remove(link)
		return Status{Windows: true}, fmt.Errorf("快捷方式校验失败，已取消写入")
	}
	return inspectAt(link, exe)
}

func RemoveOwned() (Status, error) {
	exe, err := currentExe()
	if err != nil {
		return Status{Windows: true}, err
	}
	link, err := linkPath()
	if err != nil {
		return Status{Windows: true}, err
	}
	st, err := inspectAt(link, exe)
	if err != nil {
		return st, err
	}
	if !st.Present {
		return st, nil
	}
	if !st.Owned {
		return st, ErrNotOwned
	}
	if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
		return st, err
	}
	dir := filepath.Dir(link)
	if entries, err := os.ReadDir(dir); err == nil && len(entries) == 0 {
		_ = os.Remove(dir)
	}
	return inspectAt(link, exe)
}
