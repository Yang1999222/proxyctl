package desktop

import (
	"context"
	"io/fs"

	"github.com/Yang1999222/proxyctl/internal/api"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

// NewAPIServer builds the shared API stack for the Wails desktop app.
func NewAPIServer(ctx context.Context) *api.Server {
	srv := api.NewInProcessServer()
	srv.StartSubscriptionRefresh(ctx)
	srv.StartExitSupervisor(ctx)
	return srv
}

// AssetServerOptions wires static UI assets and in-process /api (no TCP listener).
func AssetServerOptions(ctx context.Context, assets fs.FS) *assetserver.Options {
	return AssetServerOptionsFor(NewAPIServer(ctx), assets)
}

// AssetServerOptionsFor wires static UI assets and an existing caller-retained *api.Server.
func AssetServerOptionsFor(srv *api.Server, assets fs.FS) *assetserver.Options {
	if srv == nil {
		panic("desktop: nil api.Server")
	}
	return &assetserver.Options{
		Handler: CombinedHandler(srv.Handler(), assets),
	}
}