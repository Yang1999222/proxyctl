package wintray

import (
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func waitSignal(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for tray event")
	}
}

func TestTrayWindow(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) == 8 && unsafe.Sizeof(iconData{}) != 976 {
		t.Fatalf("unexpected NOTIFYICONDATAW size: %d", unsafe.Sizeof(iconData{}))
	}
	shown, quit, deleted := make(chan struct{}, 2), make(chan struct{}, 2), make(chan struct{}, 1)
	a := Actions{
		Show:      func() { shown <- struct{}{} },
		Quit:      func() { quit <- struct{}{} },
		Unhealthy: func() bool { return false },
	}
	// Exercise a real hidden Win32 window and message pump, even on a
	// hosted CI runner without Explorer. Only Shell_NotifyIcon is stubbed.
	var tray Tray
	tray.start(a, func(op uintptr, d *iconData) bool {
		if op == nimDelete {
			deleted <- struct{}{}
		}
		return d.window != 0 && d.id == 1
	})
	defer tray.Close()
	hidden := false
	if !tray.HideOnClose(func() { hidden = true }) || !hidden {
		t.Fatal("working tray should intercept close")
	}
	postMessage.Call(tray.hwnd.Load(), trayEvent, 1, leftUp)
	waitSignal(t, shown)
	tray.choose(quitApp, false, false)
	waitSignal(t, quit)
	if tray.HideOnClose(func() { t.Fatal("hid during quit") }) {
		t.Fatal("quit intercepted")
	}
	tray.Close()
	waitSignal(t, deleted)
	waitSignal(t, tray.done)
}

func TestTrayUnavailable(t *testing.T) {
	var tray Tray
	tray.start(Actions{}, func(uintptr, *iconData) bool { return false })
	defer tray.Close()
	if tray.HideOnClose(func() { t.Fatal("hidden without an icon") }) {
		t.Fatal("closing should quit")
	}
}

func TestExitReminder(t *testing.T) {
	var watch exitWatch
	for i, exited := range []bool{true, false, true, true, true, true, false, true, true} {
		if watch.alert(exited) != (i == 3 || i == 8) {
			t.Fatalf("unexpected notification at %d", i)
		}
	}
}

func TestLoginOwnership(t *testing.T) {
	exe := `C:\Program Files\proxyctl\proxyctl.exe`
	if active, err := loginState("", exe); active || err != nil {
		t.Fatal("default must be disabled")
	}
	if active, err := loginState(`"C:\Program Files\proxyctl\proxyctl.exe"`, exe); !active || err != nil {
		t.Fatal("missing current install")
	}
	for _, other := range []string{exe, loginCommand(exe) + " extra", `"C:\other.exe"`} {
		if _, err := loginState(other, exe); err == nil {
			t.Fatal("must not modify foreign value")
		}
	}
}

func TestTrayExplorerRestartFallback(t *testing.T) {
	shown := make(chan struct{}, 1)
	var tray Tray
	adds := 0
	tray.start(Actions{
		Show:      func() { shown <- struct{}{} },
		Unhealthy: func() bool { return false },
	}, func(op uintptr, d *iconData) bool {
		if op == nimAdd {
			adds++
		}
		return adds == 1
	})
	defer tray.Close()
	restart, _, _ := user32.NewProc("RegisterWindowMessageW").Call(
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("TaskbarCreated"))))
	postMessage.Call(tray.hwnd.Load(), restart, 0, 0)
	waitSignal(t, shown)
	waitSignal(t, tray.done)
	if adds != 2 || tray.HideOnClose(func() { t.Fatal("hidden after tray loss") }) {
		t.Fatal("missing fallback after Explorer restart")
	}
}
