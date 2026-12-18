//go:build wails

package desktop

import (
	"context"
	"reflect"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/api"
)

func TestWailsAppShutdownStopsProfilesBeforeCore(t *testing.T) {
	t.Setenv("PROXYCTL_HOME", t.TempDir())
	t.Setenv("PROXYCTL_STATE", t.TempDir())
	t.Setenv("PROXYCTL_DATA", t.TempDir())

	srv := api.NewInProcessServer()
	app := NewWailsApp(srv)

	var order []string
	app.shutdownSrv = func() {
		order = append(order, "srv.Shutdown")
		srv.Shutdown()
	}
	app.snapshotCore = func() {
		order = append(order, "snapshot")
	}
	app.stopCore = func() {
		order = append(order, "stopCore")
	}

	app.Shutdown(context.Background())

	want := []string{"srv.Shutdown", "snapshot", "stopCore"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("shutdown order = %v, want %v", order, want)
	}
}

func TestWailsAppShutdownNilServerSafe(t *testing.T) {
	var nilApp *WailsApp
	nilApp.Shutdown(context.Background())

	app := NewWailsApp(nil)
	app.snapshotCore = func() {}
	app.stopCore = func() {}
	app.Shutdown(context.Background())
}
