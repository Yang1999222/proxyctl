//go:build wails

package main

import (
	"context"

	"github.com/Yang1999222/proxyctl/desktop"
	desk "github.com/Yang1999222/proxyctl/internal/desktop"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
)

func main() {
	ctx := context.Background()
	ui, err := desktop.FrontendRootFS()
	if err != nil {
		panic(err)
	}
	srv := desk.NewAPIServer(ctx)
	app := desktop.NewWailsApp(srv)
	opts := &options.App{
		Title:       "proxyctl",
		Width:       1280,
		Height:      800,
		MinWidth:    960,
		MinHeight:   600,
		OnStartup:   app.Startup,
		OnShutdown:  app.Shutdown,
		AssetServer: desk.AssetServerOptionsFor(srv, ui),
		Bind:        []interface{}{app.Saver},
	}
	configureDesktop(opts)
	err = wails.Run(opts)
	if err != nil {
		panic(err)
	}
}
