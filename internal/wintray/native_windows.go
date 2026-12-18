package wintray

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	trayEvent = 0x8001 // WM_APP + 1
	stopTray  = 0x8002
	wmTimer   = 0x0113
	leftUp    = 0x0202
	rightUp   = 0x0205
	infoClick = 0x0405 // NIN_BALLOONUSERCLICK
	nimAdd    = 0
	nimModify = 1
	nimDelete = 2
)

const (
	showWindow = iota + 1
	loginToggle
	restoreToggle
	quitApp
)

var (
	user32      = windows.NewLazySystemDLL("user32.dll")
	postMessage = user32.NewProc("PostMessageW")
	notifyIcon  = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	module      = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")
	wtsapi32    = windows.NewLazySystemDLL("wtsapi32.dll")
)

type point struct{ x, y int32 }

type message struct {
	window  uintptr
	code    uint32
	w, l    uintptr
	time    uint32
	pt      point
	private uint32
}

// Win32 WNDCLASSW and NOTIFYICONDATAW. Keep pointer-sized fields aligned.
type windowClass struct {
	style                              uint32
	proc                               uintptr
	classBytes, windowBytes            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
}

type iconData struct {
	size                uint32
	window              uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, mask         uint32
	info                [256]uint16
	timeout             uint32
	title               [64]uint16
	infoFlags           uint32
	guid                windows.GUID
	balloon             uintptr
}

func shellNotify(op uintptr, d *iconData) bool {
	ok, _, _ := notifyIcon.Call(op, uintptr(unsafe.Pointer(d)))
	return ok != 0
}

func data(h uintptr) iconData {
	return iconData{size: uint32(unsafe.Sizeof(iconData{})), window: h, id: 1}
}

func (t *Tray) add(h uintptr) bool {
	d := data(h)
	d.flags, d.callback = 1|2|4, trayEvent // NIF_MESSAGE | NIF_ICON | NIF_TIP
	load := user32.NewProc("LoadIconW")
	d.icon, _, _ = load.Call(0, 32512) // shared IDI_APPLICATION
	copy(d.tip[:], syscall.StringToUTF16("proxyctl · 右键打开菜单"))
	return t.notify(nimAdd, &d)
}

func (t *Tray) balloon(body string) {
	d := data(t.hwnd.Load())
	d.flags, d.infoFlags = 0x10, 2 // NIF_INFO, NIIF_WARNING
	copy(d.title[:], syscall.StringToUTF16("proxyctl"))
	copy(d.info[:], syscall.StringToUTF16(body))
	t.notify(nimModify, &d)
}

func (t *Tray) loop(started chan struct{}) {
	name := syscall.StringToUTF16Ptr("ProxyctlTrayWindow")
	instance, _, _ := module.Call(0)
	restart, _, _ := user32.NewProc("RegisterWindowMessageW").Call(
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("TaskbarCreated"))))
	var watch exitWatch
	def := user32.NewProc("DefWindowProcW")
	callback := syscall.NewCallback(func(h, msg, w, l uintptr) uintptr {
		switch {
		case msg == stopTray:
			user32.NewProc("PostQuitMessage").Call(0)
		case msg == trayEvent && w == 1:
			switch l {
			case leftUp, infoClick:
				t.choose(showWindow, false, false)
			case rightUp:
				t.menu(h)
			}
		case IsSuspendPowerEvent(msg, w):
			if t.actions.OnSuspend != nil {
				go t.actions.OnSuspend()
			}
		case IsWakePowerEvent(msg, w):
			if t.actions.OnWake != nil {
				go t.actions.OnWake()
			}
		case msg == wmTimer && w == 1 && t.ready.Load():
			if watch.alert(t.actions.Unhealthy()) {
				t.balloon("Mihomo 核心已意外退出。请打开主窗口检查日志并手动启动。")
			}
		case msg == restart && restart != 0 && t.ready.Load():
			if !t.add(h) {
				t.ready.Store(false)
				user32.NewProc("PostQuitMessage").Call(0)
			}
		default:
			r, _, _ := def.Call(h, msg, w, l)
			return r
		}
		return 0
	})
	class := windowClass{proc: callback, instance: instance, name: name}
	atom, _, _ := user32.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&class)))
	if atom == 0 {
		close(started)
		return
	}
	defer user32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(name)), instance)
	// A hidden top-level window receives Explorer's TaskbarCreated broadcast.
	h, _, _ := user32.NewProc("CreateWindowExW").Call(0, atom, 0, 0, 0, 0, 0, 0, 0, 0, instance, 0)
	if h == 0 {
		close(started)
		return
	}
	defer user32.NewProc("DestroyWindow").Call(h)
	if !t.add(h) {
		close(started)
		return
	}
	t.hwnd.Store(h)
	t.ready.Store(true)
	// Session unlock arrives as WM_WTSSESSION_CHANGE when registered.
	_, _, _ = wtsapi32.NewProc("WTSRegisterSessionNotification").Call(h, notifyForThisSession)
	defer wtsapi32.NewProc("WTSUnRegisterSessionNotification").Call(h)
	defer func() {
		t.ready.Store(false)
		t.hwnd.Store(0)
		d := data(h)
		t.notify(nimDelete, &d)
		if !t.quitting.Load() {
			go t.actions.Show()
		}
	}()
	user32.NewProc("SetTimer").Call(h, 1, 3000, 0)
	defer user32.NewProc("KillTimer").Call(h, 1)
	close(started)
	get, dispatch := user32.NewProc("GetMessageW"), user32.NewProc("DispatchMessageW")
	var m message
	for {
		r, _, _ := get.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		dispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (t *Tray) menu(h uintptr) {
	menu, _, _ := user32.NewProc("CreatePopupMenu").Call()
	if menu == 0 {
		go t.actions.Show()
		return
	}
	defer user32.NewProc("DestroyMenu").Call(menu)
	appendItem := user32.NewProc("AppendMenuW")
	item := func(id uintptr, text string, checked bool, err error) {
		var flags uintptr
		if checked {
			flags = 8 // MF_CHECKED
		}
		if err != nil {
			flags |= 1 // MF_GRAYED
			text += "（不可用）"
		}
		appendItem.Call(menu, flags, id, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(text))))
	}
	auto, loginErr := login(nil)
	restore, restoreErr := t.actions.Restore(nil)
	item(showWindow, "打开主窗口", false, nil)
	appendItem.Call(menu, 0x800, 0, 0) // MF_SEPARATOR
	item(loginToggle, "登录 Windows 时启动", auto, loginErr)
	item(restoreToggle, "启动时恢复上次运行的核心", restore, restoreErr)
	appendItem.Call(menu, 0x800, 0, 0)
	item(quitApp, "完全退出", false, nil)
	var pt point
	user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
	user32.NewProc("SetForegroundWindow").Call(h)
	id, _, _ := user32.NewProc("TrackPopupMenu").Call(menu, 0x102, uintptr(pt.x), uintptr(pt.y), 0, h, 0)
	postMessage.Call(h, 0, 0, 0)
	t.choose(id, auto, restore)
}
