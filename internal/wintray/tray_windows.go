// Package wintray hosts the Windows notification icon on its own UI thread.
package wintray

import (
	"runtime"
	"sync/atomic"
	"time"
)

type Actions struct {
	Show      func()
	Quit      func()
	Unhealthy func() bool
	Restore   func(*bool) (bool, error)
	// OnSuspend / OnWake are optional P8.2c power hooks (nil-safe).
	OnSuspend func()
	OnWake    func()
}

type Tray struct {
	ready    atomic.Bool
	quitting atomic.Bool
	hwnd     atomic.Uintptr
	done     chan struct{}
	actions  Actions
	notify   func(uintptr, *iconData) bool
}

func (t *Tray) Start(actions Actions) {
	t.start(actions, shellNotify)
}

func (t *Tray) start(actions Actions, notify func(uintptr, *iconData) bool) {
	t.actions, t.notify = actions, notify
	t.done = make(chan struct{})
	started := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(t.done)
		t.loop(started)
	}()
	<-started
}

// Never strand a hidden window when Explorer is unavailable or shutting down.
func (t *Tray) HideOnClose(hide func()) bool {
	if !t.ready.Load() || t.quitting.Load() {
		return false
	}
	hide()
	if !t.ready.Load() && !t.quitting.Load() {
		go t.actions.Show()
	}
	return true
}

func (t *Tray) Close() {
	t.quitting.Store(true)
	if h := t.hwnd.Load(); h != 0 {
		postMessage.Call(h, stopTray, 0, 0)
	}
	if t.done != nil {
		select {
		case <-t.done:
		case <-time.After(2 * time.Second):
		}
	}
}

func (t *Tray) choose(id uintptr, auto, restore bool) {
	switch id {
	case showWindow:
		go t.actions.Show()
	case quitApp:
		if t.quitting.CompareAndSwap(false, true) {
			go t.actions.Quit()
		}
	case loginToggle, restoreToggle:
		change, next := login, !auto
		if id == restoreToggle {
			change, next = t.actions.Restore, !restore
		}
		if _, err := change(&next); err != nil {
			t.balloon("无法保存设置，请检查当前用户的写入权限。")
		}
	}
}

type exitWatch struct {
	misses int
}

func (w *exitWatch) alert(exited bool) bool {
	if !exited {
		w.misses = 0
		return false
	}
	if w.misses < 3 {
		w.misses++
	}
	return w.misses == 2
}
