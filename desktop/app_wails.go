//go:build wails

package desktop

import (
	"context"

	"github.com/Yang1999222/proxyctl/internal/api"
)

// WailsApp handles desktop lifecycle hooks. It must not be passed to options.App.Bind;
// bind Saver instead.
type WailsApp struct {
	srv          *api.Server
	Saver        *FileSaver
	shutdownSrv  func()
	snapshotCore func()
	stopCore     func()
}

func NewWailsApp(srv *api.Server) *WailsApp {
	return &WailsApp{
		srv:          srv,
		Saver:        NewFileSaver(),
		snapshotCore: api.SnapshotDesktopCoreBeforeQuit,
		stopCore:     api.StopCoreBestEffort,
	}
}

func (a *WailsApp) Startup(ctx context.Context) {
	if a != nil && a.Saver != nil {
		a.Saver.setContext(ctx)
	}
	api.RestoreCoreOnDesktopLaunch()
}

func (a *WailsApp) Shutdown(_ context.Context) {
	if a != nil {
		if a.shutdownSrv != nil {
			a.shutdownSrv()
		} else if a.srv != nil {
			a.srv.Shutdown()
		}
	}
	snapshot := api.SnapshotDesktopCoreBeforeQuit
	if a != nil && a.snapshotCore != nil {
		snapshot = a.snapshotCore
	}
	snapshot()

	stopCore := api.StopCoreBestEffort
	if a != nil && a.stopCore != nil {
		stopCore = a.stopCore
	}
	stopCore()
}
