//go:build windows

package winshortcut

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32                  = windows.NewLazySystemDLL("shell32.dll")
	procSHGetKnownFolderPath = shell32.NewProc("SHGetKnownFolderPath")
)

func userProgramsDir() (string, error) {
	var path *uint16
	hr, _, _ := procSHGetKnownFolderPath.Call(
		uintptr(unsafe.Pointer(windows.FOLDERID_Programs)),
		0,
		0,
		uintptr(unsafe.Pointer(&path)),
	)
	if hr == 0 && path != nil {
		defer windows.CoTaskMemFree(unsafe.Pointer(path))
		return windows.UTF16PtrToString(path), nil
	}
	base := os.Getenv("APPDATA")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", syscall.Errno(hr)
		}
		base = filepath.Join(home, "AppData", "Roaming")
	}
	return filepath.Join(base, "Microsoft", "Windows", "Start Menu", "Programs"), nil
}
