//go:build wails && windows

package main

import (
	"context"
	"sync"

	"github.com/Yang1999222/proxyctl/internal/api"
	"github.com/Yang1999222/proxyctl/internal/wintray"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func configureDesktop(opts *options.App) {
	startup, shutdown := opts.OnStartup, opts.OnShutdown
	var tray wintray.Tray
	var mu, lifecycle sync.Mutex
	var stopped bool
	var show func()
	opts.SingleInstanceLock = &options.SingleInstanceLock{
		UniqueId: "d75b3967-f702-49df-8ff8-df876d14ef38",
		OnSecondInstanceLaunch: func(options.SecondInstanceData) {
			mu.Lock()
			restore := show
			mu.Unlock()
			if restore != nil {
				restore()
			}
		},
	}
	opts.OnStartup = func(ctx context.Context) {
		// Startup may still be restoring the core when the user quits.
		lifecycle.Lock()
		defer lifecycle.Unlock()
		if stopped {
			return
		}
		restore := func() {
			runtime.WindowShow(ctx)
			runtime.WindowUnminimise(ctx)
		}
		mu.Lock()
		show = restore
		mu.Unlock()
		tray.Start(wintray.Actions{
			Show:      restore,
			Quit:      func() { runtime.Quit(ctx) },
			Unhealthy: api.DesktopCoreExited,
			Restore:   api.DesktopRestorePreference,
			OnSuspend: api.DesktopPowerSuspend,
			OnWake:    api.DesktopPowerWake,
		})
		startup(ctx)
	}
	opts.OnBeforeClose = func(ctx context.Context) bool {
		return tray.HideOnClose(func() { runtime.WindowHide(ctx) })
	}
	opts.OnShutdown = func(ctx context.Context) {
		lifecycle.Lock()
		defer lifecycle.Unlock()
		stopped = true
		mu.Lock()
		show = nil
		mu.Unlock()
		tray.Close()
		shutdown(ctx)
	}
}
